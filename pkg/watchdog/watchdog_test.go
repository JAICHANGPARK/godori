package watchdog

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JAICHANGPARK/godori/pkg/leakguard"
)

func TestWatchdogWatermarkAutoDumpAndCooldown(t *testing.T) {
	dumpDir := t.TempDir()
	now := time.Now()
	var alerts []Alert

	wd := &Watchdog{
		ctx:    context.Background(),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
		cfg: normalizeConfig(Config{
			DumpDir:          dumpDir,
			DumpCooldown:     5 * time.Minute,
			MemoryLimitBytes: 100 << 20,
			WarnPercent:      80,
			CriticalPercent:  90,
			OnAlert: func(a Alert) {
				alerts = append(alerts, a)
			},
			sampleFn: func() Sample {
				now = now.Add(5 * time.Second)
				return Sample{
					Timestamp:   now,
					HeapAlloc:   92 << 20,
					HeapInuse:   92 << 20,
					MemoryLimit: 100 << 20,
					Goroutines:  12,
				}
			},
		}),
	}

	a1 := wd.CheckNow()
	if a1 == nil || a1.Level != "critical" {
		t.Fatalf("expected critical alert, got %+v", a1)
	}
	if a1.HeapDumpPath == "" || a1.GoroutineDumpPath == "" {
		t.Fatalf("expected both heap and goroutine dump paths, got %+v", a1)
	}
	if _, err := os.Stat(a1.HeapDumpPath); err != nil {
		t.Fatalf("heap dump missing: %v", err)
	}
	if _, err := os.Stat(a1.GoroutineDumpPath); err != nil {
		t.Fatalf("goroutine dump missing: %v", err)
	}

	// Second check within DumpCooldown should still alert but not write duplicate dumps.
	a2 := wd.CheckNow()
	if a2 == nil || a2.HeapDumpPath != "" || a2.GoroutineDumpPath != "" {
		t.Fatalf("expected cooldown to suppress duplicate dumps, got %+v", a2)
	}
	if len(alerts) != 2 {
		t.Fatalf("expected 2 OnAlert callbacks, got %d", len(alerts))
	}
}

func TestWatchdogSustainedHeapGrowthAndOOMETA(t *testing.T) {
	t0 := time.Now()
	step := 0

	wd := &Watchdog{
		ctx:    context.Background(),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
		cfg: normalizeConfig(Config{
			MemoryLimitBytes:  100 << 20,
			ConsecutiveGrowth: 4,
			MinGrowthBytes:    4 << 20,
			sampleFn: func() Sample {
				step++
				return Sample{
					Timestamp:   t0.Add(time.Duration(step) * 5 * time.Second),
					HeapAlloc:   uint64(step*4) << 20, // 4, 8, 12, 16 MiB
					HeapInuse:   uint64(step*4) << 20,
					MemoryLimit: 100 << 20,
					Goroutines:  10 + step*2,
				}
			},
		}),
	}

	for i := 0; i < 3; i++ {
		if a := wd.CheckNow(); a != nil {
			t.Fatalf("did not expect alert before ConsecutiveGrowth=4 at step %d: %+v", i+1, a)
		}
	}
	a := wd.CheckNow()
	if a == nil || a.Level != "warn" {
		t.Fatalf("expected warn alert on 4th monotonic growth sample, got %+v", a)
	}
	if a.HeapRateBytesPerSec <= 0 || a.OOMETASeconds <= 0 {
		t.Fatalf("expected positive HeapRateBytesPerSec and OOMETASeconds, got %+v", a)
	}

	// Verify /debug/godori JSON handler.
	rec := httptest.NewRecorder()
	wd.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/debug/godori", nil))
	if rec.Code != 200 {
		t.Fatalf("expected HTTP 200, got %d", rec.Code)
	}
	var st Status
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode Status JSON: %v", err)
	}
	if st.AlertCount != 1 || st.LastAlert == nil {
		t.Fatalf("unexpected Status: %+v", st)
	}
}

func TestWatchdogGCThrashAndGoroutineExplosion(t *testing.T) {
	wd := &Watchdog{
		ctx:    context.Background(),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
		cfg: normalizeConfig(Config{
			GCThrashThreshold: 0.15,
			MaxGoroutines:     50,
			sampleFn: func() Sample {
				return Sample{
					Timestamp:     time.Now(),
					GCCPUFraction: 0.22,
					Goroutines:    120,
				}
			},
		}),
	}

	a := wd.CheckNow()
	if a == nil || a.Level != "critical" {
		t.Fatalf("expected critical alert, got %+v", a)
	}
	joined := strings.Join(a.Reasons, "; ")
	if !strings.Contains(joined, "GC thrashing") || !strings.Contains(joined, "exceeded max") {
		t.Fatalf("expected GC thrashing and max goroutines reasons, got %q", joined)
	}
}

func TestWatchdogStartStopNoGoroutineLeak(t *testing.T) {
	leakguard.VerifyNoGoroutineLeak(t)

	wd := Start(context.Background(), Config{
		Interval: 10 * time.Millisecond,
	})
	time.Sleep(25 * time.Millisecond)
	wd.Stop()

	if st := wd.Status(); st.Running {
		t.Fatalf("expected watchdog Running=false after Stop()")
	}
}
