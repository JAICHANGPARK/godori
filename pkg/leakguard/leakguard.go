// Package leakguard provides zero-dependency Go testing helpers to detect
// goroutine leaks and unbounded live-heap growth in unit and integration tests.
//
// Typical usage in any Go test:
//
//	func TestWorkerShutdown(t *testing.T) {
//		leakguard.VerifyNoGoroutineLeak(t)
//		// ... run code under test ...
//	}
package leakguard

import (
	"bytes"
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TestingT is the minimal subset of *testing.T / *testing.B / *testing.F
// required by leakguard helpers.
type TestingT interface {
	Helper()
	Cleanup(func())
	Errorf(format string, args ...any)
}

// Option configures VerifyNoGoroutineLeak behavior.
type Option func(*config)

// config is field-aligned (slices/strings before time.Duration) for zero padding waste.
type config struct {
	ignoreTop []string
	ignoreAny []string
	wait      time.Duration
}

func defaultConfig() config {
	return config{
		wait: 500 * time.Millisecond,
		ignoreTop: []string{
			"testing.",
			"os/signal.",
			"runtime.gcBgMarkWorker",
			"runtime.bgsweep",
			"runtime.bgscavenge",
			"runtime.forcegchelper",
			"runtime.runfinq",
			"runtime.sysmon",
			"runtime.timerproc",
			"runtime.ensureSigM",
			"runtime.sigRecv",
		},
	}
}

// WithWait sets the maximum duration VerifyNoGoroutineLeak waits (with
// exponential backoff) for background goroutines to finish before failing.
// Defaults to 500ms.
func WithWait(d time.Duration) Option {
	return func(c *config) {
		if d > 0 {
			c.wait = d
		}
	}
}

// WithIgnoreTopFunction ignores leaked goroutines whose top-most stack frame
// function starts with prefix.
func WithIgnoreTopFunction(prefix string) Option {
	return func(c *config) {
		if prefix != "" {
			c.ignoreTop = append(c.ignoreTop, prefix)
		}
	}
}

// WithIgnoreAnyFunction ignores leaked goroutines whose stack trace contains substr.
func WithIgnoreAnyFunction(substr string) Option {
	return func(c *config) {
		if substr != "" {
			c.ignoreAny = append(c.ignoreAny, substr)
		}
	}
}

type goroutineInfo struct {
	state string
	topFn string
	stack string
	id    int64
}

// VerifyNoGoroutineLeak captures the current set of goroutines and registers a
// t.Cleanup check that fails the test if any newly spawned goroutines remain
// alive after the test finishes (allowing a brief settle window up to WithWait).
func VerifyNoGoroutineLeak(t TestingT, opts ...Option) {
	t.Helper()
	cfg := defaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	baseline := captureGoroutineIDs()

	t.Cleanup(func() {
		t.Helper()
		deadline := time.Now().Add(cfg.wait)
		backoff := 5 * time.Millisecond

		var leaked []goroutineInfo
		for {
			leaked = findLeakedGoroutines(baseline, cfg)
			if len(leaked) == 0 || time.Now().After(deadline) {
				break
			}
			remaining := time.Until(deadline)
			if backoff > remaining {
				backoff = remaining
			}
			if backoff > 0 {
				time.Sleep(backoff)
			}
			if backoff < 50*time.Millisecond {
				backoff *= 2
			}
		}

		if len(leaked) > 0 {
			var b strings.Builder
			fmt.Fprintf(&b, "leakguard: %d leaked goroutine(s) remained after test cleanup:\n", len(leaked))
			for _, g := range leaked {
				fmt.Fprintf(&b, "--- goroutine %d [%s] ---\n%s\n", g.id, g.state, g.stack)
			}
			t.Errorf("%s", b.String())
		}
	})
}

// VerifyHeapBound runs fn between forced GC cycles and fails t if the retained
// live HeapAlloc increases by more than maxDeltaBytes.
func VerifyHeapBound(t TestingT, maxDeltaBytes uint64, fn func()) {
	t.Helper()
	if fn == nil {
		return
	}

	var before, after runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&before)

	fn()

	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)

	var delta uint64
	if after.HeapAlloc > before.HeapAlloc {
		delta = after.HeapAlloc - before.HeapAlloc
	}
	if delta > maxDeltaBytes {
		t.Errorf("leakguard: live HeapAlloc grew by %d bytes (limit %d bytes; before=%d, after=%d)",
			delta, maxDeltaBytes, before.HeapAlloc, after.HeapAlloc)
	}
}

func captureGoroutineIDs() map[int64]struct{} {
	stacks := parseGoroutines(readAllStacks())
	ids := make(map[int64]struct{}, len(stacks))
	for _, g := range stacks {
		ids[g.id] = struct{}{}
	}
	return ids
}

func findLeakedGoroutines(baseline map[int64]struct{}, cfg config) []goroutineInfo {
	stacks := parseGoroutines(readAllStacks())
	var leaked []goroutineInfo
	for _, g := range stacks {
		if _, ok := baseline[g.id]; ok {
			continue
		}
		if shouldIgnoreGoroutine(g, cfg) {
			continue
		}
		leaked = append(leaked, g)
	}
	sort.Slice(leaked, func(i, j int) bool {
		return leaked[i].id < leaked[j].id
	})
	return leaked
}

func shouldIgnoreGoroutine(g goroutineInfo, cfg config) bool {
	for _, prefix := range cfg.ignoreTop {
		if strings.HasPrefix(g.topFn, prefix) {
			return true
		}
	}
	for _, substr := range cfg.ignoreAny {
		if strings.Contains(g.stack, substr) {
			return true
		}
	}
	return false
}

func readAllStacks() string {
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return string(buf[:n])
		}
		buf = make([]byte, len(buf)*2)
	}
}

func parseGoroutines(raw string) []goroutineInfo {
	blocks := bytes.Split(bytes.TrimSpace([]byte(raw)), []byte("\n\n"))
	out := make([]goroutineInfo, 0, len(blocks))
	for _, blk := range blocks {
		s := strings.TrimSpace(string(blk))
		if s == "" {
			continue
		}
		lines := strings.Split(s, "\n")
		if len(lines) == 0 || !strings.HasPrefix(lines[0], "goroutine ") {
			continue
		}
		id, state := parseHeader(lines[0])
		if id <= 0 {
			continue
		}
		topFn := ""
		if len(lines) > 1 {
			topFn = strings.TrimSpace(lines[1])
		}
		out = append(out, goroutineInfo{
			id:    id,
			state: state,
			topFn: topFn,
			stack: s,
		})
	}
	return out
}

func parseHeader(line string) (int64, string) {
	rest := strings.TrimPrefix(line, "goroutine ")
	sp := strings.IndexByte(rest, ' ')
	if sp <= 0 {
		return 0, ""
	}
	id, err := strconv.ParseInt(rest[:sp], 10, 64)
	if err != nil {
		return 0, ""
	}
	state := ""
	if open := strings.IndexByte(rest, '['); open >= 0 {
		if closeIdx := strings.IndexByte(rest[open+1:], ']'); closeIdx >= 0 {
			state = rest[open+1 : open+1+closeIdx]
		}
	}
	return id, state
}
