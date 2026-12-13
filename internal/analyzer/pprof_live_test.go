package analyzer

import (
	"bytes"
	"context"
	"net/http"
	httppprof "net/http/pprof"
	"net/http/httptest"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestParseGoroutineDump(t *testing.T) {
	dump := `goroutine 1 [running]:
main.main()
	/app/main.go:10 +0x1a

goroutine 7 [chan receive, 3 minutes]:
main.worker(0xc000120000)
	/app/worker.go:25 +0x44

goroutine 8 [chan receive, 5 minutes]:
main.worker(0xc0001200c0)
	/app/worker.go:25 +0x44
`
	clusters, states, total := ParseGoroutineDump(strings.NewReader(dump), false)
	if total != 3 {
		t.Fatalf("expected 3 goroutines, got %d", total)
	}
	if states["chan receive"] != 2 || states["running"] != 1 {
		t.Fatalf("unexpected state counts: %v", states)
	}
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters after address normalization, got %d", len(clusters))
	}
	if clusters[0].Count != 2 || clusters[0].MaxWaitMinutes != 5 {
		t.Fatalf("unexpected top cluster: %+v", clusters[0])
	}
}

func TestAnalyzeLiveAndDiffPprof(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", httppprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", httppprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", httppprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", httppprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", httppprof.Trace)
	// Handle named profiles like /debug/pprof/heap, /debug/pprof/goroutine, /debug/pprof/goroutineleak
	mux.HandleFunc("/debug/pprof/heap", httppprof.Handler("heap").ServeHTTP)
	mux.HandleFunc("/debug/pprof/goroutine", httppprof.Handler("goroutine").ServeHTTP)
	mux.HandleFunc("/debug/pprof/goroutineleak", httppprof.Handler("goroutineleak").ServeHTTP)

	srv := httptest.NewServer(mux)
	defer srv.Close()

	rep, err := AnalyzeLivePprof(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("AnalyzeLivePprof failed: %v", err)
	}
	if len(rep.Errors) > 0 {
		t.Fatalf("unexpected pprof errors: %v", rep.Errors)
	}
	if rep.TotalGoroutines == 0 {
		t.Fatal("expected >0 goroutines from live pprof")
	}
	wantLeak := pprof.Lookup("goroutineleak") != nil
	if rep.LeakProfileSupported != wantLeak {
		t.Fatalf("LeakProfileSupported = %v, want %v (goroutineleak lookup)", rep.LeakProfileSupported, wantLeak)
	}
	if rep.MemBlocks == nil || rep.MemBlocks.HeapSys == 0 || rep.MemBlocks.HeapAlloc == 0 {
		t.Fatalf("expected populated MemBlocks from /debug/pprof/heap?debug=1, got %+v", rep.MemBlocks)
	}

	diff, err := DiffLivePprof(context.Background(), srv.URL, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("DiffLivePprof failed: %v", err)
	}
	if diff.Before == nil || diff.After == nil {
		t.Fatal("expected Before and After snapshots in diff")
	}

	optRep, err := AnalyzeLivePprofWithOptions(context.Background(), srv.URL, PprofOptions{
		ForceGC:       true,
		MemLimitBytes: 512 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("AnalyzeLivePprofWithOptions failed: %v", err)
	}
	if optRep.OOMRisk == nil || optRep.OOMRisk.MemoryLimitBytes != 512*1024*1024 {
		t.Fatalf("expected OOMRisk with 512MiB limit, got %+v", optRep.OOMRisk)
	}
}

func TestParseByteSizeAndOOMRisk(t *testing.T) {
	if b, err := ParseByteSize("512MiB"); err != nil || b != 512*1024*1024 {
		t.Fatalf("ParseByteSize(512MiB) = %d, %v", b, err)
	}
	if b, err := ParseByteSize("1.5GiB"); err != nil || b != int64(1.5*1024*1024*1024) {
		t.Fatalf("ParseByteSize(1.5GiB) = %d, %v", b, err)
	}
	if _, err := ParseByteSize("bad"); err == nil {
		t.Fatal("expected error for invalid byte size")
	}

	memStatsText := `# HeapAlloc = 400000000
# HeapInuse = 460000000
# HeapSys = 500000000
# Sys = 550000000
# StackInuse = 10000000
# GCCPUFraction = 0.28
# PauseTotalNs = 1234567
# NumGC = 42
`
	mb := ParseHeapMemStats(strings.NewReader(memStatsText))
	if mb == nil || mb.Sys != 550000000 || mb.PauseTotalNs != 1234567 || mb.GCCPUFraction < 0.27 {
		t.Fatalf("unexpected ParseHeapMemStats result: %+v", mb)
	}

	rep := &model.PprofReport{MemBlocks: mb}
	risk := EvaluateOOMRisk(rep, 500*1024*1024)
	if risk == nil || risk.Level != "critical" {
		t.Fatalf("expected critical OOMRisk, got %+v", risk)
	}

	diff := &model.PprofDiffReport{
		IntervalSeconds:      10,
		TotalGoroutineDelta:  5,
		TotalInuseBytesDelta: 100 * 1024 * 1024,
		After: &model.PprofReport{
			TotalInuseBytes: 400 * 1024 * 1024,
			MemBlocks: &model.RuntimeMemBlocks{
				HeapInuse: 400 * 1024 * 1024,
			},
		},
	}
	diffRisk := EvaluateDiffOOMRisk(diff, 500*1024*1024)
	if diffRisk == nil || diffRisk.Level != "critical" || diffRisk.EstimatedOOMSeconds <= 0 {
		t.Fatalf("expected critical diff OOMRisk with ETA, got %+v", diffRisk)
	}
}

func TestComputePprofTrendMonotonicVsOscillating(t *testing.T) {
	mkSnap := func(heapInuse uint64) *model.PprofReport {
		return &model.PprofReport{
			Source:          "http://localhost:6060/debug/pprof",
			TotalInuseBytes: int64(heapInuse),
			MemBlocks:       &model.RuntimeMemBlocks{HeapInuse: heapInuse},
		}
	}

	// Monotonic growth: 100MB -> 150MB -> 200MB -> 250MB -> 300MB (10s interval)
	mono := []*model.PprofReport{
		mkSnap(100 << 20),
		mkSnap(150 << 20),
		mkSnap(200 << 20),
		mkSnap(250 << 20),
		mkSnap(300 << 20),
	}
	monoDiff := ComputePprofTrend(mono, 10*time.Second, 512<<20)
	if monoDiff.OOMRisk == nil || !monoDiff.OOMRisk.MonotonicGrowth || monoDiff.OOMRisk.TrendConfidence != "high" {
		t.Fatalf("expected monotonic high-confidence trend, got %+v", monoDiff.OOMRisk)
	}
	if monoDiff.OOMRisk.EstimatedOOMSeconds <= 0 || monoDiff.OOMRisk.Level != "critical" {
		t.Fatalf("expected critical ETA on monotonic leak, got %+v", monoDiff.OOMRisk)
	}

	// Oscillating spike: 100MB -> 220MB -> 110MB -> 210MB -> 105MB (should stay low confidence)
	osc := []*model.PprofReport{
		mkSnap(100 << 20),
		mkSnap(220 << 20),
		mkSnap(110 << 20),
		mkSnap(210 << 20),
		mkSnap(105 << 20),
	}
	oscDiff := ComputePprofTrend(osc, 10*time.Second, 512<<20)
	if oscDiff.OOMRisk == nil || oscDiff.OOMRisk.MonotonicGrowth || oscDiff.OOMRisk.TrendConfidence != "low" {
		t.Fatalf("expected low-confidence non-monotonic trend, got %+v", oscDiff.OOMRisk)
	}
	if oscDiff.OOMRisk.EstimatedOOMSeconds != 0 {
		t.Fatalf("expected no OOM ETA on oscillating traffic, got %.1fs", oscDiff.OOMRisk.EstimatedOOMSeconds)
	}
}

func TestSaveLivePprofDumpAndOfflineRoundTrip(t *testing.T) {
	var heapBuf bytes.Buffer
	if err := pprof.WriteHeapProfile(&heapBuf); err != nil {
		t.Fatalf("WriteHeapProfile: %v", err)
	}
	var gBuf bytes.Buffer
	if prof := pprof.Lookup("goroutine"); prof != nil {
		if err := prof.WriteTo(&gBuf, 2); err != nil {
			t.Fatalf("WriteTo goroutine: %v", err)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/debug/pprof/heap":
			_, _ = w.Write(heapBuf.Bytes())
		case "/debug/pprof/goroutine":
			_, _ = w.Write(gBuf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dumpDir := t.TempDir()
	hp, gp, err := SaveLivePprofDump(context.Background(), srv.URL, dumpDir, true)
	if err != nil {
		t.Fatalf("SaveLivePprofDump: %v", err)
	}
	rep, err := AnalyzeOfflinePprof(hp, gp)
	if err != nil {
		t.Fatalf("AnalyzeOfflinePprof: %v", err)
	}
	if rep.TotalGoroutines == 0 {
		t.Fatalf("expected non-zero goroutines parsed from saved dump")
	}
}
