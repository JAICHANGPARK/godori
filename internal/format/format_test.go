package format

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestParseFormat(t *testing.T) {
	cases := []struct {
		in      string
		want    Format
		wantErr bool
	}{
		{"", FormatText, false},
		{"text", FormatText, false},
		{"JSON", FormatJSON, false},
		{"md", FormatMD, false},
		{"markdown", FormatMD, false},
		{"yaml", "", true},
		{"sarif", FormatSARIF, false},
		{"SARIF", FormatSARIF, false},
	}
	for _, tc := range cases {
		got, err := ParseFormat(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseFormat(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Fatalf("ParseFormat(%q)=%q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHumanBytes(t *testing.T) {
	if got := HumanBytes(512); got != "512 B" {
		t.Fatalf("got %q", got)
	}
	if got := HumanBytes(2048); got != "2.0 KB" {
		t.Fatalf("got %q", got)
	}
	if got := HumanBytes(3 * 1024 * 1024); got != "3.00 MB" {
		t.Fatalf("got %q", got)
	}
	if got := HumanBytes(-1024); got != "-1.0 KB" {
		t.Fatalf("got %q", got)
	}
}

func TestWriteAllReports(t *testing.T) {
	scanRep := &model.ScanReport{
		TargetDir: "/repo",
		Pattern:   "./...",
		GoVersion: "go1.27.5",
		Timestamp: time.Now(),
		Summary: model.ScanSummary{
			TotalEscapes:       1,
			EscapesByCategory:  map[string]int{"moved-to-heap": 1},
			TotalFindings:      1,
			FindingsBySeverity: map[string]int{"high": 1, "medium": 0, "low": 0},
		},
		Escapes: []model.EscapeItem{
			{RelFile: "main.go", Line: 10, Col: 2, Category: "moved-to-heap", Expr: "x", Summary: "moved to heap: x"},
		},
		Findings: []model.Finding{
			{RuleID: "GOROUTINE_NO_CANCEL", Severity: "high", RelFile: "main.go", Line: 12, Title: "No cancel", Suggestion: "Use ctx"},
		},
	}

	for _, f := range []Format{FormatText, FormatJSON, FormatMD, FormatSARIF} {
		var buf bytes.Buffer
		if err := WriteScanReport(&buf, scanRep, f); err != nil {
			t.Fatalf("WriteScanReport(%s) failed: %v", f, err)
		}
		switch f {
		case FormatJSON:
			var decoded model.ScanReport
			if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
				t.Fatalf("invalid JSON from WriteScanReport: %v", err)
			}
		case FormatSARIF:
			if !strings.Contains(buf.String(), `"version": "2.1.0"`) || !strings.Contains(buf.String(), `"GOROUTINE_NO_CANCEL"`) {
				t.Fatalf("invalid SARIF output:\n%s", buf.String())
			}
		default:
			if !strings.Contains(buf.String(), "Top Escape Hotspot Files") {
				t.Fatalf("expected Top Escape Hotspot Files in %s output", f)
			}
		}
	}

	benchRep := &model.BenchReport{
		TargetDir:  "/repo",
		Benchmarks: []model.BenchItem{{Name: "BenchmarkFoo", Iterations: 100, NsPerOp: 12.3, BytesPerOp: 64, AllocsPerOp: 1}},
	}
	for _, f := range []Format{FormatText, FormatJSON, FormatMD} {
		var buf bytes.Buffer
		if err := WriteBenchReport(&buf, benchRep, f); err != nil {
			t.Fatalf("WriteBenchReport(%s) failed: %v", f, err)
		}
	}

	pprofRep := &model.PprofReport{
		Source:               "http://localhost:6060/debug/pprof",
		Timestamp:            time.Now(),
		TotalGoroutines:      3,
		StateCounts:          map[string]int{"running": 3},
		LeakProfileSupported: true,
		OOMRisk: &model.OOMRiskAssessment{
			Level:             "warn",
			MemoryLimitBytes:  512 * 1024 * 1024,
			CurrentUsageBytes: 400 * 1024 * 1024,
			UsagePercent:      78.1,
			GCCPUFraction:     0.12,
			Reasons:           []string{"memory usage at 78.1% of limit"},
		},
	}
	for _, f := range []Format{FormatText, FormatJSON, FormatMD} {
		var buf bytes.Buffer
		if err := WritePprofReport(&buf, pprofRep, f); err != nil {
			t.Fatalf("WritePprofReport(%s) failed: %v", f, err)
		}
		if f != FormatJSON && !strings.Contains(buf.String(), "OOM Risk Assessment") {
			t.Fatalf("expected OOM Risk Assessment in %s output", f)
		}
	}

	diffRep := &model.PprofDiffReport{
		Source:              pprofRep.Source,
		IntervalSeconds:     1.0,
		Before:              pprofRep,
		After:               pprofRep,
		TotalGoroutineDelta: 1,
		OOMRisk: &model.OOMRiskAssessment{
			Level:               "critical",
			MemoryLimitBytes:    512 * 1024 * 1024,
			CurrentUsageBytes:   450 * 1024 * 1024,
			UsagePercent:        87.9,
			GrowthBytesPerSec:   1024 * 1024,
			EstimatedOOMSeconds: 62,
			Reasons:             []string{"projected OOM in 62s"},
		},
	}
	for _, f := range []Format{FormatText, FormatJSON, FormatMD} {
		var buf bytes.Buffer
		if err := WritePprofDiffReport(&buf, diffRep, f); err != nil {
			t.Fatalf("WritePprofDiffReport(%s) failed: %v", f, err)
		}
		if f != FormatJSON && !strings.Contains(buf.String(), "OOM Risk Assessment") {
			t.Fatalf("expected OOM Risk Assessment in diff %s output", f)
		}
	}
}

func TestRenderMemoryBlocksHelpers(t *testing.T) {
	grid := RenderStructMemoryGrid([]model.MemoryBlock{
		{Offset: 0, Size: 1, Kind: "field", Label: "Active", Type: "bool"},
		{Offset: 1, Size: 7, Kind: "padding", Label: "pad"},
		{Offset: 8, Size: 8, Kind: "field", Label: "ID", Type: "int64"},
	}, 16, 8)
	if !strings.Contains(grid, "0x00 |") || !strings.Contains(grid, "0x08 |") || !strings.Contains(grid, "Active(1B)") {
		t.Fatalf("unexpected memory grid:\n%s", grid)
	}

	bars := RenderSizeClassBars([]model.SizeClassBucket{
		{Class: "<=64B (tiny/small)", Bytes: 1024, Objects: 32, SharePercent: 50},
		{Class: "65B-4KB (medium)", Bytes: 1024, Objects: 2, SharePercent: 50},
	}, 16)
	if !strings.Contains(bars, "<=64B (tiny/small)") || !strings.Contains(bars, "50.0%") {
		t.Fatalf("unexpected size class bars:\n%s", bars)
	}

	arena := RenderRuntimeArenaBar(&model.RuntimeMemBlocks{
		HeapAlloc:     1024 * 1024,
		HeapInuse:     2 * 1024 * 1024,
		HeapIdle:      2 * 1024 * 1024,
		HeapSys:       4 * 1024 * 1024,
		Sys:           6 * 1024 * 1024,
		StackInuse:    512 * 1024,
		MSpanInuse:    64 * 1024,
		MCacheInuse:   16 * 1024,
		NextGC:        4 * 1024 * 1024,
		NumGC:         5,
		GCCPUFraction: 0.15,
		MemoryLimit:   16 * 1024 * 1024,
	}, 24)
	if !strings.Contains(arena, "HeapSys [") || !strings.Contains(arena, "NumGC: 5") || !strings.Contains(arena, "GC CPU: 15.00%") {
		t.Fatalf("unexpected runtime arena bar:\n%s", arena)
	}
}

func TestWriteScanReportGitHubFormat(t *testing.T) {
	f, err := ParseFormat("github")
	if err != nil || f != FormatGitHub {
		t.Fatalf("ParseFormat(github) = (%v, %v), want FormatGitHub", f, err)
	}
	rep := &model.ScanReport{
		Findings: []model.Finding{
			{
				RuleID:     "OOM_DECOMPRESSION_BOMB",
				Severity:   "high",
				Title:      "Unbounded decompression: gzip",
				Message:    "Line1\nLine2 100%",
				Suggestion: "Use io.LimitReader",
				RelFile:    "internal/api/upload.go",
				Line:       42,
			},
			{
				RuleID:   "MEMORY_SYNC_POOL_OVERSIZED_PUT",
				Severity: "medium",
				Title:    "Pool put without cap",
				Message:  "Check Cap() first",
				RelFile:  "pool.go",
				Line:     0,
			},
		},
	}
	var buf bytes.Buffer
	if err := WriteScanReport(&buf, rep, FormatGitHub); err != nil {
		t.Fatalf("WriteScanReport(github): %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "::error file=internal/api/upload.go,line=42,title=[OOM_DECOMPRESSION_BOMB] Unbounded decompression%3A gzip::Line1%0ALine2 100%25 Fix: Use io.LimitReader") {
		t.Fatalf("unexpected GitHub error annotation:\n%s", out)
	}
	if !strings.Contains(out, "::warning file=pool.go,line=1,title=[MEMORY_SYNC_POOL_OVERSIZED_PUT] Pool put without cap::Check Cap() first") {
		t.Fatalf("unexpected GitHub warning annotation:\n%s", out)
	}
}
