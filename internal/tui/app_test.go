package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestProjectModelNavigationAndView(t *testing.T) {
	m := NewProjectModel(context.Background(), "/demo", "./...")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = updated.(Model)

	sampleReport := &model.ScanReport{
		TargetDir: "/demo",
		Pattern:   "./...",
		GoVersion: "go1.27.5",
		Summary: model.ScanSummary{
			TotalEscapes:         1,
			EscapesByCategory:    map[string]int{"moved-to-heap": 1},
			TotalPaddingStructs:  1,
			TotalSavedBytes:      16,
			TotalGoroutineSpawns: 1,
			TotalFindings:        1,
			FindingsBySeverity:   map[string]int{"high": 1, "medium": 0, "low": 0},
			AnalyzedPackages:     1,
			DurationMS:           42,
		},
		Escapes: []model.EscapeItem{
			{RelFile: "main.go", Line: 10, Col: 2, Category: "moved-to-heap", Expr: "x", Summary: "moved to heap: x"},
		},
		PaddingIssues: []model.PaddingIssue{
			{
				StructName:   "Bad",
				RelFile:      "main.go",
				Line:         5,
				CurrentSize:  16,
				OptimalSize:  16,
				SavedBytes:   0,
				CurrentFields: []model.FieldLayout{
					{Name: "A", Type: "int64", Size: 8, Align: 8, Offset: 0},
					{Name: "B", Type: "bool", Size: 1, Align: 1, Offset: 8},
				},
				CurrentBlocks: []model.MemoryBlock{
					{Offset: 0, Size: 8, Kind: "field", Label: "A", Type: "int64"},
					{Offset: 8, Size: 1, Kind: "field", Label: "B", Type: "bool"},
					{Offset: 9, Size: 7, Kind: "padding", Label: "tail pad"},
				},
			},
		},
		Findings: []model.Finding{
			{RuleID: "GOROUTINE_NO_CANCEL", Severity: "high", RelFile: "main.go", Line: 20, Title: "No cancel"},
		},
	}

	updated, _ = m.Update(ScanDoneMsg{Report: sampleReport})
	m = updated.(Model)

	for _, key := range []string{"1", "2", "3", "4", "5"} {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		m = updated.(Model)
		view := m.View()
		if strings.TrimSpace(view) == "" {
			t.Fatalf("empty view on tab %s", key)
		}
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "0x00") {
		t.Fatalf("expected memory block offset 0x00 in Tab 3 view, got:\n%s", view)
	}

	// Filter mode test on Tab 2
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("main")})
	m = updated.(Model)
	if len(m.filteredEscapes()) != 1 {
		t.Fatalf("expected 1 filtered escape, got %d", len(m.filteredEscapes()))
	}

	// Language switch test (L key cycles en -> ko -> zh -> ja -> en)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "[한국어]") {
		t.Fatalf("expected Korean badge after pressing L, got:\n%s", view)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "[中文]") {
		t.Fatalf("expected Chinese badge after pressing L twice, got:\n%s", view)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "[日本語]") {
		t.Fatalf("expected Japanese badge after pressing L three times, got:\n%s", view)
	}
}

func TestLiveModelView(t *testing.T) {
	lm := NewLiveModel(context.Background(), "http://localhost:6060", 2*time.Second)
	updated, _ := lm.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	lm = updated.(LiveModel)

	updated, _ = lm.Update(LiveDataMsg{
		Report: &model.PprofReport{
			Source:               "http://localhost:6060/debug/pprof",
			Timestamp:            time.Now(),
			TotalGoroutines:      5,
			StateCounts:          map[string]int{"chan receive": 3, "running": 2},
			LeakProfileSupported: true,
			ConfirmedLeaks: []model.GoroutineCluster{
				{State: "chan receive", Count: 2, Stack: []string{"main.leak()"}, IsConfirmedLeak: true},
			},
			MemBlocks: &model.RuntimeMemBlocks{
				HeapAlloc: 1024 * 1024,
				HeapInuse: 2 * 1024 * 1024,
				HeapSys:   4 * 1024 * 1024,
			},
			SizeClasses: []model.SizeClassBucket{
				{Class: "<=64B (tiny/small)", Bytes: 1024, Objects: 16, SharePercent: 100},
			},
			TopInuseSpace: []model.ProfileFunc{
				{Function: "main.alloc", FlatBytes: 1024, CumBytes: 2048},
			},
			OOMRisk: &model.OOMRiskAssessment{
				Level:             "critical",
				MemoryLimitBytes:  4 * 1024 * 1024,
				CurrentUsageBytes: 3 * 1024 * 1024,
				UsagePercent:      75.0,
				GCCPUFraction:     0.26,
				Reasons:           []string{"GC CPU thrashing"},
			},
		},
	})
	lm = updated.(LiveModel)

	if view := lm.View(); !strings.Contains(view, "ALERT") || !strings.Contains(view, "OOM RISK [CRITICAL]") {
		t.Fatalf("expected leak and OOM risk alert in LiveModel view, got:\n%s", view)
	}
	updated, _ = lm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	lm = updated.(LiveModel)
	if view := lm.View(); !strings.Contains(view, "main.alloc") || !strings.Contains(view, "HeapSys") {
		t.Fatalf("expected heap function and HeapSys in pane 2 view, got:\n%s", view)
	}
}
