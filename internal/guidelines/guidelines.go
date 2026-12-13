// Package guidelines provides Go-version-aware OOM, memory leak, and goroutine
// leak prevention guidelines for CLI `list` and `explain` subcommands.
package guidelines

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Guideline describes a single OOM, memory-leak, or goroutine-leak rule.
type Guideline struct {
	ID           string `json:"id"`
	Severity     string `json:"severity"`     // "high", "medium", "low"
	Category     string `json:"category"`     // "oom", "memory", "goroutine", "resource"
	MinGoVersion string `json:"minGoVersion"` // e.g. "1.0", "1.19", "1.20", "1.25", "1.27"
	Summary      string `json:"summary"`
	Why          string `json:"why"`
	Avoid        string `json:"avoid"`
	Prefer       string `json:"prefer"`
	Detection    string `json:"detection"`
}

var catalog = []Guideline{
	{
		ID:           "MEMORY_UNBOUNDED_READALL",
		Severity:     "high",
		Category:     "oom",
		MinGoVersion: "1.16",
		Summary:      "Bound io.ReadAll with io.LimitReader or http.MaxBytesReader to prevent single-request OOM.",
		Why:          "io.ReadAll buffers the entire stream in memory without an upper bound; a single large HTTP body or upstream payload can exhaust container RAM and trigger an OOM kill (exit 137).",
		Avoid:        "data, err := io.ReadAll(r.Body)",
		Prefer:       "limited := io.LimitReader(r.Body, 10<<20) // or http.MaxBytesReader(w, r.Body, 10<<20)\ndata, err := io.ReadAll(limited)",
		Detection:    "Static AST/type check via `godori scan` (flags io.ReadAll on unbounded readers).",
	},
	{
		ID:           "RESOURCE_UNCLOSED_HTTP_BODY",
		Severity:     "high",
		Category:     "resource",
		MinGoVersion: "1.0",
		Summary:      "Always defer resp.Body.Close() after checking the HTTP client error.",
		Why:          "Leaving http.Response.Body unclosed leaks the underlying TCP connection, read buffers, and net/http transport goroutines.",
		Avoid:        "resp, err := http.Get(url)\nif err != nil { return err }\nreturn nil",
		Prefer:       "resp, err := http.Get(url)\nif err != nil { return err }\ndefer resp.Body.Close()",
		Detection:    "Static AST/type check via `godori scan` (tracks *http.Response variables without Body.Close).",
	},
	{
		ID:           "GOROUTINE_UNBOUNDED_LOOP",
		Severity:     "high",
		Category:     "goroutine",
		MinGoVersion: "1.0",
		Summary:      "Bound goroutine spawns inside loops using a semaphore, worker pool, or errgroup.SetLimit.",
		Why:          "Spawning an unbounded goroutine per item/request can allocate thousands of goroutine stacks and heap buffers simultaneously, causing rapid RSS spikes and OOM.",
		Avoid:        "for _, job := range jobs {\n\tgo process(job)\n}",
		Prefer:       "g, ctx := errgroup.WithContext(ctx)\ng.SetLimit(16)\nfor _, job := range jobs {\n\tg.Go(func() error { return process(ctx, job) })\n}",
		Detection:    "Static AST/type check via `godori scan` and live goroutine clustering via `godori pprof`.",
	},
	{
		ID:           "GOROUTINE_NO_CANCEL",
		Severity:     "high",
		Category:     "goroutine",
		MinGoVersion: "1.7",
		Summary:      "Select on <-ctx.Done() (or a done channel) inside long-running or blocking goroutines.",
		Why:          "A goroutine blocked on a channel receive or infinite loop without a cancellation signal never exits, pinning its stack and all referenced heap objects forever.",
		Avoid:        "go func() {\n\tfor v := range ch { handle(v) }\n}()",
		Prefer:       "go func() {\n\tfor {\n\t\tselect {\n\t\tcase <-ctx.Done():\n\t\t\treturn\n\t\tcase v, ok := <-ch:\n\t\t\tif !ok { return }\n\t\t\thandle(v)\n\t\t}\n\t}\n}()",
		Detection:    "Static AST/type check via `godori scan` and Go 1.27 `goroutineleak` profile via `godori pprof`.",
	},
	{
		ID:           "GOROUTINE_MISSING_CANCEL",
		Severity:     "high",
		Category:     "goroutine",
		MinGoVersion: "1.7",
		Summary:      "Always call defer cancel() immediately after context.WithCancel, WithTimeout, or WithDeadline.",
		Why:          "Discarding or failing to call cancel retains internal context timers and child cancellation state until the parent context expires.",
		Avoid:        "ctx, _ := context.WithTimeout(parent, 5*time.Second)",
		Prefer:       "ctx, cancel := context.WithTimeout(parent, 5*time.Second)\ndefer cancel()",
		Detection:    "Static AST/type check via `godori scan`.",
	},
	{
		ID:           "GOROUTINE_WG_ADD_IN_GO",
		Severity:     "high",
		Category:     "goroutine",
		MinGoVersion: "1.0",
		Summary:      "Call wg.Add(1) before spawning a goroutine, or use Go 1.25+ wg.Go(...).",
		Why:          "Calling wg.Add inside the spawned goroutine races with wg.Wait(), causing premature returns and orphaned background goroutines.",
		Avoid:        "go func() {\n\twg.Add(1)\n\tdefer wg.Done()\n}()",
		Prefer:       "// Go 1.25+:\nwg.Go(func() { work() })\n// Earlier Go:\nwg.Add(1)\ngo func() { defer wg.Done(); work() }()",
		Detection:    "Static AST/type check via `godori scan`.",
	},
	{
		ID:           "MEMORY_TIME_AFTER_IN_LOOP",
		Severity:     "high",
		Category:     "memory",
		MinGoVersion: "1.0",
		Summary:      "Reuse a single time.NewTimer across loop iterations instead of calling time.After inside a loop.",
		Why:          "In hot loops (especially before Go 1.23, or when the loop iterates faster than the timeout), time.After allocates a new timer per iteration that stays live until it fires.",
		Avoid:        "for {\n\tselect {\n\tcase v := <-ch:\n\t\thandle(v)\n\tcase <-time.After(time.Second):\n\t\treturn\n\t}\n}",
		Prefer:       "timer := time.NewTimer(time.Second)\ndefer timer.Stop()\nfor {\n\tselect {\n\tcase v := <-ch:\n\t\thandle(v)\n\t\tif !timer.Stop() { select { case <-timer.C: default: } }\n\t\ttimer.Reset(time.Second)\n\tcase <-timer.C:\n\t\treturn\n\t}\n}",
		Detection:    "Static AST/type check via `godori scan`.",
	},
	{
		ID:           "OOM_MISSING_MEMLIMIT",
		Severity:     "medium",
		Category:     "oom",
		MinGoVersion: "1.19",
		Summary:      "Set GOMEMLIMIT (80-90% of container limit) or runtime/debug.SetMemoryLimit in containerized services.",
		Why:          "With default GOGC=100, Go waits until the heap doubles before running GC, which frequently exceeds container cgroup limits and triggers Linux OOM Killer (exit 137).",
		Avoid:        "FROM gcr.io/distroless/static\nCMD [\"/app\"]",
		Prefer:       "ENV GOMEMLIMIT=430MiB\n# or at startup:\ndebug.SetMemoryLimit(430 << 20) // or go.uber.org/automemlimit",
		Detection:    "Static container/code check via `godori scan` (checks Dockerfile / *.yaml / SetMemoryLimit).",
	},
	{
		ID:           "MEMORY_UNBOUNDED_MAP_GROWTH",
		Severity:     "medium",
		Category:     "oom",
		MinGoVersion: "1.0",
		Summary:      "Bound long-lived maps with max-size/LRU eviction, TTL delete/clear, or periodic map replacement.",
		Why:          "Maps that only receive writes grow monotonically until OOM; moreover, Go map buckets never shrink after delete(m, k), so high-water-mark memory stays pinned unless replaced.",
		Avoid:        "func (s *Store) Put(k string, v Entry) {\n\ts.entries[k] = v\n}",
		Prefer:       "func (s *Store) Put(k string, v Entry) {\n\tif len(s.entries) >= maxEntries {\n\t\tclear(s.entries) // or evict oldest / re-create map\n\t}\n\ts.entries[k] = v\n}",
		Detection:    "Package-wide static map write/eviction check via `godori scan` and heap growth diff via `godori pprof --diff`.",
	},
	{
		ID:           "MEMORY_SUBSLICE_RETENTION",
		Severity:     "medium",
		Category:     "memory",
		MinGoVersion: "1.20",
		Summary:      "Clone small subslices (bytes.Clone / slices.Clone) instead of returning a slice of a large buffer.",
		Why:          "Returning raw[:16] from a multi-megabyte slice keeps the entire backing array reachable and prevents GC from reclaiming the unused portion.",
		Avoid:        "func header(raw []byte) []byte {\n\treturn raw[:16]\n}",
		Prefer:       "func header(raw []byte) []byte {\n\treturn bytes.Clone(raw[:16])\n}",
		Detection:    "Static AST/type check via `godori scan`.",
	},
	{
		ID:           "MEMORY_DEFER_IN_LOOP",
		Severity:     "medium",
		Category:     "resource",
		MinGoVersion: "1.0",
		Summary:      "Extract loop bodies that use defer into a helper function so resources close each iteration.",
		Why:          "Deferred calls do not execute until the enclosing function returns, retaining open file descriptors and buffers across all iterations.",
		Avoid:        "for _, p := range paths {\n\tf, _ := os.Open(p)\n\tdefer f.Close()\n}",
		Prefer:       "for _, p := range paths {\n\tprocessFile(p) // opens and defer f.Close() inside helper\n}",
		Detection:    "Static AST check via `godori scan`.",
	},
	{
		ID:           "RESOURCE_UNCLOSED_TICKER",
		Severity:     "medium",
		Category:     "resource",
		MinGoVersion: "1.0",
		Summary:      "Call defer ticker.Stop() immediately after time.NewTicker.",
		Why:          "An unstopped time.Ticker keeps an active runtime timer and channel references alive.",
		Avoid:        "ticker := time.NewTicker(time.Second)",
		Prefer:       "ticker := time.NewTicker(time.Second)\ndefer ticker.Stop()",
		Detection:    "Static AST/type check via `godori scan`.",
	},
	{
		ID:           "MEMORY_LOOP_STRING_CONCAT",
		Severity:     "low",
		Category:     "memory",
		MinGoVersion: "1.10",
		Summary:      "Use strings.Builder (with Grow) instead of += string concatenation inside loops.",
		Why:          "Repeated += inside a loop allocates O(N^2) intermediate strings on the heap, increasing GC pressure.",
		Avoid:        "for _, s := range items { out += s }",
		Prefer:       "var b strings.Builder\nb.Grow(estimated)\nfor _, s := range items { b.WriteString(s) }",
		Detection:    "Static AST/type check via `godori scan` and `godori bench` alloc_space.",
	},
	{
		ID:           "MEMORY_LOOP_SLICE_APPEND_NO_CAP",
		Severity:     "low",
		Category:     "memory",
		MinGoVersion: "1.0",
		Summary:      "Preallocate slice capacity with make([]T, 0, n) before appending in a loop.",
		Why:          "Appending to a zero-capacity slice triggers repeated backing-array reallocations and copies.",
		Avoid:        "var out []int\nfor i := range n { out = append(out, i) }",
		Prefer:       "out := make([]int, 0, n)\nfor i := range n { out = append(out, i) }",
		Detection:    "Static AST/type check via `godori scan` and `godori bench` alloc_space.",
	},
	{
		ID:           "RUNTIME_GOROUTINELEAK_PROFILE",
		Severity:     "high",
		Category:     "goroutine",
		MinGoVersion: "1.27",
		Summary:      "Use Go 1.27 /debug/pprof/goroutineleak and `godori pprof --fail-on-leak` to catch unreachable blocked goroutines.",
		Why:          "Go 1.27's runtime/pprof goroutineleak detector identifies goroutines permanently blocked on synchronization primitives unreachable from any runnable goroutine.",
		Avoid:        "Relying only on wait-time heuristics in goroutine dumps.",
		Prefer:       "godori pprof http://localhost:6060 --diff 3s --gc --mem-limit 512MiB --fail-on-leak",
		Detection:    "Live runtime detection via `godori pprof` (sets `confirmedLeaks` and triggers `--fail-on-leak`).",
	},
	{
		ID:           "RUNTIME_GC_THRASHING",
		Severity:     "high",
		Category:     "oom",
		MinGoVersion: "1.19",
		Summary:      "Monitor GCCPUFraction and heap growth rate with `godori pprof --diff --gc --mem-limit` to catch pre-OOM thrashing.",
		Why:          "When live heap approaches GOMEMLIMIT or a leak persists, GC CPU rises above 10-25% (GC thrashing) right before OOM or latency collapse.",
		Avoid:        "Inspecting heap snapshots without forcing GC or comparing against container memory limits.",
		Prefer:       "godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak",
		Detection:    "Runtime MemStats & OOM ETA assessment via `godori pprof` and `godori tui --pprof`.",
	},
}

// ResolveGoVersion determines the applicable Go version ("major.minor") from an
// explicit override, a nearby go.mod discovered from filePath, or runtime.Version().
func ResolveGoVersion(filePath, override string) string {
	if v, ok := parseMajorMinor(override); ok {
		return v
	}

	startDir := "."
	if strings.TrimSpace(filePath) != "" {
		abs, err := filepath.Abs(filePath)
		if err == nil {
			info, statErr := os.Stat(abs)
			if statErr == nil && info.IsDir() {
				startDir = abs
			} else {
				startDir = filepath.Dir(abs)
			}
		}
	} else if wd, err := os.Getwd(); err == nil {
		startDir = wd
	}

	if v := findGoModVersion(startDir); v != "" {
		return v
	}

	if v, ok := parseMajorMinor(runtime.Version()); ok {
		return v
	}
	return "1.27"
}

// List returns all guidelines supported by goVersion, optionally filtered by category.
func List(goVersion, category string) []Guideline {
	target := cmp.Or(goVersion, "1.27")
	cat := strings.ToLower(strings.TrimSpace(category))

	var out []Guideline
	for _, g := range catalog {
		if compareVersions(g.MinGoVersion, target) > 0 {
			continue
		}
		if cat != "" && strings.ToLower(g.Category) != cat {
			continue
		}
		out = append(out, g)
	}
	return out
}

// Explain returns the full Guideline entries for the requested IDs (case-insensitive).
func Explain(ids []string) ([]Guideline, error) {
	if len(ids) == 0 {
		return nil, errors.New("provide at least one guideline ID (run `godori list` to see available IDs)")
	}

	byID := make(map[string]Guideline, len(catalog))
	for _, g := range catalog {
		byID[strings.ToUpper(g.ID)] = g
	}

	out := make([]Guideline, 0, len(ids))
	for _, raw := range ids {
		key := strings.ToUpper(strings.TrimSpace(raw))
		g, ok := byID[key]
		if !ok {
			return nil, fmt.Errorf("unknown guideline ID %q (run `godori list` to see available IDs)", raw)
		}
		out = append(out, g)
	}
	return out, nil
}

func findGoModVersion(dir string) string {
	cur := dir
	for {
		modPath := filepath.Join(cur, "go.mod")
		if data, err := os.ReadFile(modPath); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				trimmed := strings.TrimSpace(line)
				if rest, ok := strings.CutPrefix(trimmed, "go "); ok {
					if v, ok := parseMajorMinor(rest); ok {
						return v
					}
				}
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func parseMajorMinor(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	s = strings.TrimPrefix(s, "go")
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return "", false
	}
	maj, err1 := strconv.Atoi(parts[0])
	// Strip any pre-release suffix like "1rc1" or "5-devel".
	minPart := parts[1]
	for i, r := range minPart {
		if r < '0' || r > '9' {
			minPart = minPart[:i]
			break
		}
	}
	minV, err2 := strconv.Atoi(minPart)
	if err1 != nil || err2 != nil {
		return "", false
	}
	return fmt.Sprintf("%d.%d", maj, minV), true
}

func compareVersions(a, b string) int {
	aMaj, aMin := splitMajorMinor(a)
	bMaj, bMin := splitMajorMinor(b)
	if c := cmp.Compare(aMaj, bMaj); c != 0 {
		return c
	}
	return cmp.Compare(aMin, bMin)
}

func splitMajorMinor(v string) (int, int) {
	norm, ok := parseMajorMinor(v)
	if !ok {
		return 1, 27
	}
	parts := strings.Split(norm, ".")
	maj, _ := strconv.Atoi(parts[0])
	minV, _ := strconv.Atoi(parts[1])
	return maj, minV
}
