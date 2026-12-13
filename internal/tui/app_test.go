package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestProjectModelNavigationAndView(t *testing.T) {
	m := NewProjectModel(context.Background(), "/demo", "./...", i18n.LangEN)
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
	lm := NewLiveModel(context.Background(), "http://localhost:6060", 2*time.Second, analyzer.PprofOptions{}, i18n.LangEN)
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

func TestProjectTUIUXEnhancements(t *testing.T) {
	m := NewProjectModel(context.Background(), "/demo", "./...", i18n.LangEN)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(Model)

	rep := &model.ScanReport{
		Findings: []model.Finding{
			{
				RuleID:   "MEMORY_UNBOUNDED_READALL",
				Severity: "high",
				RelFile:  "api.go",
				Line:     12,
				Title:    "Unbounded ReadAll",
				Message:  "May OOM",
			},
			{
				RuleID:   "MEMORY_LOOP_STRING_CONCAT",
				Severity: "low",
				RelFile:  "str.go",
				Line:     5,
				Title:    "String concat",
				Message:  "Allocates",
			},
		},
	}
	updated, _ = m.Update(ScanDoneMsg{Report: rep})
	m = updated.(Model)

	// Toggle help overlay with '?' and close with Esc.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "Keyboard & Mouse Shortcuts") {
		t.Fatalf("expected help overlay, got:\n%s", view)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)

	// Switch to Tab 4 (Goroutines & Risks), cycle severity filter ('s' -> high), and toggle Avoid/Prefer guide (Enter).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = updated.(Model)
	if len(m.filteredGoroutineRows()) != 1 {
		t.Fatalf("expected 1 high finding after severity filter, got %d", len(m.filteredGoroutineRows()))
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "Avoid:") || !strings.Contains(view, "Prefer:") {
		t.Fatalf("expected Avoid/Prefer guide on Tab 4 after Enter, got:\n%s", view)
	}

	// Scroll detail pane via ']' and mouse wheel.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	m = updated.(Model)
	if m.detailScroll <= 0 {
		t.Fatalf("expected detailScroll > 0 after pressing ']'")
	}
	updated, _ = m.Update(tea.MouseMsg{X: 80, Y: 10, Button: tea.MouseButtonWheelUp})
	m = updated.(Model)
	if m.detailScroll != 1 {
		t.Fatalf("expected detailScroll == 1 after mouse wheel up, got %d", m.detailScroll)
	}

	// Mouse click on Tab 1 (X=2, Y=1) switches back to Overview.
	updated, _ = m.Update(tea.MouseMsg{X: 2, Y: 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.activeTab != 0 {
		t.Fatalf("expected activeTab == 0 after clicking Tab 1, got %d", m.activeTab)
	}
}

func TestLiveModelSparklineAndOOMETA(t *testing.T) {
	lm := NewLiveModel(context.Background(), "http://localhost:6060", 2*time.Second, analyzer.PprofOptions{
		MemLimitBytes: 10 << 20, // 10 MiB
	}, i18n.LangEN)
	updated, _ := lm.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	lm = updated.(LiveModel)

	t0 := time.Now().Add(-10 * time.Second)
	for i := 0; i < 3; i++ {
		updated, _ = lm.Update(LiveDataMsg{
			Report: &model.PprofReport{
				Timestamp:       t0.Add(time.Duration(i*5) * time.Second),
				TotalGoroutines: 10 + i*5,
				TotalInuseBytes: int64(2+i*2) << 20, // 2 MiB -> 4 MiB -> 6 MiB
			},
		})
		lm = updated.(LiveModel)
	}

	view := lm.View()
	if !strings.Contains(view, "Trend (3):") || !strings.Contains(view, "OOM ETA:") {
		t.Fatalf("expected Trend sparkline and OOM ETA in LiveModel view, got:\n%s", view)
	}

	// Help overlay toggle in LiveModel
	updated, _ = lm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	lm = updated.(LiveModel)
	if hView := lm.View(); !strings.Contains(hView, "godori live pprof Shortcuts") {
		t.Fatalf("expected live help overlay, got:\n%s", hView)
	}
}

func TestTruncateLineCJKWidth(t *testing.T) {
	s := "고루틴 누수 및 메모리 할당 최적화 테스트 문자열입니다"
	got := truncateLine(s, 20)
	if w := lipgloss.Width(got); w > 20 {
		t.Fatalf("expected display width <= 20, got %d (%q)", w, got)
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("expected ellipsis suffix, got %q", got)
	}
}
