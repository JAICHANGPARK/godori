// Package watchdog provides an in-process Go runtime memory and goroutine
// watchdog with automatic pre-OOM heap and goroutine dump capture.
//
// Add it to any Go service's main() to detect sustained heap leaks, GC
// thrashing, goroutine explosions, and container memory-limit breaches before
// Kubernetes or the Linux OOM killer terminates the process (exit 137):
//
//	wd := watchdog.Start(ctx, watchdog.Config{
//		DumpDir: "/var/log/godori-dumps",
//		OnAlert: func(a watchdog.Alert) {
//			slog.Error("pre-oom alert", "level", a.Level, "reasons", a.Reasons)
//		},
//	})
//	defer wd.Stop()
package watchdog

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"sync"
	"time"
)

// Config configures the runtime watchdog thresholds and pre-OOM dump behavior.
type Config struct {
	OnAlert           func(Alert)
	sampleFn          func() Sample
	DumpDir           string
	Interval          time.Duration
	DumpCooldown      time.Duration
	MemoryLimitBytes  uint64
	MinGrowthBytes    uint64
	WarnPercent       float64
	CriticalPercent   float64
	GCThrashThreshold float64
	MaxGoroutines     int
	ConsecutiveGrowth int
}

// Sample captures a single point-in-time runtime memory and goroutine snapshot.
type Sample struct {
	Timestamp     time.Time `json:"timestamp"`
	HeapAlloc     uint64    `json:"heapAlloc"`
	HeapInuse     uint64    `json:"heapInuse"`
	HeapSys       uint64    `json:"heapSys"`
	MemoryLimit   uint64    `json:"memoryLimit"`
	NumGC         uint64    `json:"numGC"`
	GCCPUFraction float64   `json:"gcCpuFraction"`
	Goroutines    int       `json:"goroutines"`
}

// Alert describes a detected runtime OOM, GC-thrashing, or leak condition.
type Alert struct {
	Timestamp           time.Time `json:"timestamp"`
	Reasons             []string  `json:"reasons"`
	Level               string    `json:"level"` // "warn" or "critical"
	HeapDumpPath        string    `json:"heapDumpPath,omitempty"`
	GoroutineDumpPath   string    `json:"goroutineDumpPath,omitempty"`
	Sample              Sample    `json:"sample"`
	UsagePercent        float64   `json:"usagePercent,omitempty"`
	HeapRateBytesPerSec float64   `json:"heapRateBytesPerSec,omitempty"`
	OOMETASeconds       float64   `json:"oomEtaSeconds,omitempty"`
}

// Status reports the watchdog's latest state for health checks and /debug/godori.
type Status struct {
	LastAlert     *Alert   `json:"lastAlert,omitempty"`
	RecentSamples []Sample `json:"recentSamples,omitempty"`
	MemoryLimit   uint64   `json:"memoryLimit"`
	Latest        Sample   `json:"latest"`
	AlertCount    int      `json:"alertCount"`
	Running       bool     `json:"running"`
}

// Watchdog monitors runtime memory and goroutines in the background.
type Watchdog struct {
	ctx        context.Context
	stopCh     chan struct{}
	doneCh     chan struct{}
	lastAlert  *Alert
	samples    []Sample
	lastDump   time.Time
	cfg        Config
	mu         sync.Mutex
	alertCount int
	stopped    bool
}

const maxRetainedSamples = 30

func normalizeConfig(cfg Config) Config {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Second
	}
	if cfg.DumpCooldown <= 0 {
		cfg.DumpCooldown = 2 * time.Minute
	}
	if cfg.MemoryLimitBytes == 0 {
		if lim := debug.SetMemoryLimit(-1); lim > 0 && lim < math.MaxInt64 {
			cfg.MemoryLimitBytes = uint64(lim)
		}
	}
	if cfg.WarnPercent <= 0 {
		cfg.WarnPercent = 80
	}
	if cfg.CriticalPercent <= 0 {
		cfg.CriticalPercent = 90
	}
	if cfg.GCThrashThreshold <= 0 {
		cfg.GCThrashThreshold = 0.15
	}
	if cfg.ConsecutiveGrowth <= 0 {
		cfg.ConsecutiveGrowth = 5
	}
	if cfg.MinGrowthBytes == 0 {
		cfg.MinGrowthBytes = 4 << 20
	}
	if cfg.sampleFn == nil {
		cfg.sampleFn = defaultSampleFn(cfg.MemoryLimitBytes)
	}
	return cfg
}

func defaultSampleFn(memLimit uint64) func() Sample {
	return func() Sample {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return Sample{
			Timestamp:     time.Now(),
			HeapAlloc:     ms.HeapAlloc,
			HeapInuse:     ms.HeapInuse,
			HeapSys:       ms.HeapSys,
			MemoryLimit:   memLimit,
			NumGC:         uint64(ms.NumGC),
			GCCPUFraction: ms.GCCPUFraction,
			Goroutines:    runtime.NumGoroutine(),
		}
	}
}

// Start launches the background runtime watchdog goroutine and returns it.
func Start(ctx context.Context, cfg Config) *Watchdog {
	if ctx == nil {
		ctx = context.Background()
	}
	norm := normalizeConfig(cfg)
	w := &Watchdog{
		ctx:     ctx,
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
		cfg:     norm,
		samples: make([]Sample, 0, maxRetainedSamples),
	}
	go w.loop()
	return w
}

func (w *Watchdog) loop() {
	defer close(w.doneCh)
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()

	w.CheckNow()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.CheckNow()
		}
	}
}

// Stop shuts down the background watchdog goroutine and waits for it to exit.
func (w *Watchdog) Stop() {
	w.mu.Lock()
	if !w.stopped {
		w.stopped = true
		close(w.stopCh)
	}
	w.mu.Unlock()
	<-w.doneCh
}

// CheckNow collects one runtime sample immediately and returns an Alert if any
// threshold or sustained leak rule triggered.
func (w *Watchdog) CheckNow() *Alert {
	s := w.cfg.sampleFn()
	if s.Timestamp.IsZero() {
		s.Timestamp = time.Now()
	}
	if s.MemoryLimit == 0 {
		s.MemoryLimit = w.cfg.MemoryLimitBytes
	}

	w.mu.Lock()
	w.samples = append(w.samples, s)
	if len(w.samples) > maxRetainedSamples {
		// Copy into a fresh window so old backing-array elements are never pinned.
		trimmed := make([]Sample, maxRetainedSamples)
		copy(trimmed, w.samples[len(w.samples)-maxRetainedSamples:])
		w.samples = trimmed
	}
	snapshot := make([]Sample, len(w.samples))
	copy(snapshot, w.samples)
	w.mu.Unlock()

	alert := evaluateSamples(snapshot, w.cfg)
	if alert == nil {
		return nil
	}

	var shouldDump bool
	w.mu.Lock()
	if w.cfg.DumpDir != "" && (w.lastDump.IsZero() || s.Timestamp.Sub(w.lastDump) >= w.cfg.DumpCooldown) {
		shouldDump = true
		w.lastDump = s.Timestamp
	}
	w.mu.Unlock()

	if shouldDump {
		heapPath, gPath, _ := writePreOOMDumps(w.cfg.DumpDir, s.Timestamp)
		alert.HeapDumpPath = heapPath
		alert.GoroutineDumpPath = gPath
	}

	w.mu.Lock()
	copied := *alert
	w.lastAlert = &copied
	w.alertCount++
	w.mu.Unlock()

	if w.cfg.OnAlert != nil {
		w.cfg.OnAlert(*alert)
	}
	return alert
}

// Status returns a thread-safe snapshot of the watchdog's recent samples and alerts.
func (w *Watchdog) Status() Status {
	w.mu.Lock()
	defer w.mu.Unlock()

	recent := make([]Sample, len(w.samples))
	copy(recent, w.samples)

	var latest Sample
	if len(recent) > 0 {
		latest = recent[len(recent)-1]
	}
	var lastAlertCopy *Alert
	if w.lastAlert != nil {
		c := *w.lastAlert
		lastAlertCopy = &c
	}

	running := !w.stopped && w.ctx.Err() == nil
	return Status{
		Running:       running,
		MemoryLimit:   w.cfg.MemoryLimitBytes,
		Latest:        latest,
		RecentSamples: recent,
		LastAlert:     lastAlertCopy,
		AlertCount:    w.alertCount,
	}
}

// Handler returns an http.Handler serving JSON watchdog status for /debug/godori.
func (w *Watchdog) Handler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(rw)
		enc.SetIndent("", "  ")
		_ = enc.Encode(w.Status())
	})
}

func evaluateSamples(samples []Sample, cfg Config) *Alert {
	if len(samples) == 0 {
		return nil
	}
	latest := samples[len(samples)-1]
	var reasons []string
	level := ""

	escalate := func(next string) {
		if next == "critical" || (next == "warn" && level == "") {
			level = next
		}
	}

	var usagePct float64
	if cfg.MemoryLimitBytes > 0 {
		usageBytes := max(latest.HeapAlloc, latest.HeapInuse)
		usagePct = float64(usageBytes) * 100.0 / float64(cfg.MemoryLimitBytes)
		if usagePct >= cfg.CriticalPercent {
			escalate("critical")
			reasons = append(reasons, fmt.Sprintf("heap usage %.1f%% >= critical %.0f%%", usagePct, cfg.CriticalPercent))
		} else if usagePct >= cfg.WarnPercent {
			escalate("warn")
			reasons = append(reasons, fmt.Sprintf("heap usage %.1f%% >= warn %.0f%%", usagePct, cfg.WarnPercent))
		}
	}

	if latest.GCCPUFraction >= cfg.GCThrashThreshold {
		escalate("critical")
		reasons = append(reasons, fmt.Sprintf("GC thrashing: GCCPUFraction=%.1f%%", latest.GCCPUFraction*100))
	}

	if cfg.MaxGoroutines > 0 && latest.Goroutines > cfg.MaxGoroutines {
		escalate("critical")
		reasons = append(reasons, fmt.Sprintf("goroutines %d exceeded max %d", latest.Goroutines, cfg.MaxGoroutines))
	}

	var heapRate, oomETA float64
	n := cfg.ConsecutiveGrowth
	if n >= 2 && len(samples) >= n {
		win := samples[len(samples)-n:]
		heapMono := true
		gMono := true
		for i := 1; i < len(win); i++ {
			if win[i].HeapAlloc <= win[i-1].HeapAlloc {
				heapMono = false
			}
			if win[i].Goroutines <= win[i-1].Goroutines {
				gMono = false
			}
		}
		first := win[0]
		last := win[len(win)-1]
		if heapMono && last.HeapAlloc >= first.HeapAlloc+cfg.MinGrowthBytes {
			escalate("warn")
			delta := last.HeapAlloc - first.HeapAlloc
			elapsed := last.Timestamp.Sub(first.Timestamp).Seconds()
			if elapsed > 0 {
				heapRate = float64(delta) / elapsed
				if cfg.MemoryLimitBytes > last.HeapAlloc && heapRate > 0 {
					oomETA = float64(cfg.MemoryLimitBytes-last.HeapAlloc) / heapRate
				}
			}
			reasons = append(reasons, fmt.Sprintf("sustained heap growth +%d MiB over %d samples", delta>>20, n))
		}
		if gMono && last.Goroutines-first.Goroutines >= n {
			escalate("warn")
			reasons = append(reasons, fmt.Sprintf("sustained goroutine growth %d -> %d", first.Goroutines, last.Goroutines))
		}
	}

	if level == "" {
		return nil
	}
	return &Alert{
		Timestamp:           latest.Timestamp,
		Level:               level,
		Reasons:             reasons,
		Sample:              latest,
		UsagePercent:        usagePct,
		HeapRateBytesPerSec: heapRate,
		OOMETASeconds:       oomETA,
	}
}

func writePreOOMDumps(dir string, ts time.Time) (string, string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	stamp := ts.UTC().Format("20060102-150405.000")
	heapPath := filepath.Join(dir, "heap-"+stamp+".pprof")
	gPath := filepath.Join(dir, "goroutine-"+stamp+".txt")

	hf, err := os.Create(heapPath)
	if err != nil {
		return "", "", err
	}
	heapErr := pprof.WriteHeapProfile(hf)
	closeHeapErr := hf.Close()
	if heapErr != nil || closeHeapErr != nil {
		heapPath = ""
	}

	gf, err := os.Create(gPath)
	if err != nil {
		return heapPath, "", err
	}
	var gErr error
	if prof := pprof.Lookup("goroutine"); prof != nil {
		gErr = prof.WriteTo(gf, 2)
	}
	closeGErr := gf.Close()
	if gErr != nil || closeGErr != nil {
		gPath = ""
	}
	return heapPath, gPath, nil
}
