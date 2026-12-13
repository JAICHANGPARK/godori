// Package tui implements the interactive Bubble Tea terminal UI for godori.
package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/format"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
)

var (
	styleHeader    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	styleTabActive = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("39")).Padding(0, 1)
	styleTabIdle   = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Padding(0, 1)
	styleBox       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
	styleSelected  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57"))
	styleMuted     = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleHigh      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	styleMed       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	styleLow       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	styleHighlight = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229")).Background(lipgloss.Color("236"))
	styleBannerErr = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	styleOK        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	stylePadCell   = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Background(lipgloss.Color("52"))
	fieldPalette   = []lipgloss.Style{
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("39")),
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("42")),
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("214")),
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("141")),
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("45")),
		lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("220")),
	}
)

var tabKeys = []string{
	"tab.overview",
	"tab.escapes",
	"tab.blocks",
	"tab.goroutines",
	"tab.bench",
}

// ScanDoneMsg carries the completed project scan result or error to Model.
type ScanDoneMsg struct {
	Report *model.ScanReport
	Err    error
}

type benchDoneMsg struct {
	Report *model.BenchReport
	Err    error
}

// goroutineRow unifies Findings and GoroutineSpawns for Tab 4's list.
type goroutineRow struct {
	isFinding bool
	finding   model.Finding
	spawn     model.GoroutineSpawn
}

// Model is the Bubble Tea model for local project analysis.
type Model struct {
	ctx       context.Context
	targetDir string
	pattern   string

	width  int
	height int

	activeTab int
	scanErr   error
	benchErr  error

	report      *model.ScanReport
	benchReport *model.BenchReport

	filter string

	lang    i18n.Lang
	cursors [5]int

	scanning  bool
	benching  bool
	filtering bool
}

// NewProjectModel constructs a Model for the given target directory and Go package pattern.
func NewProjectModel(ctx context.Context, targetDir, pattern string) Model {
	return NewProjectModelWithLang(ctx, targetDir, pattern, i18n.LangEN)
}

// NewProjectModelWithLang constructs a Model with an explicit initial language.
func NewProjectModelWithLang(ctx context.Context, targetDir, pattern string, lang i18n.Lang) Model {
	lang = cmp.Or(lang, i18n.LangEN)
	return Model{
		ctx:       ctx,
		targetDir: targetDir,
		pattern:   pattern,
		width:     120,
		height:    36,
		scanning:  true,
		lang:      lang,
	}
}

// RunProjectTUI launches the interactive project analyzer TUI.
func RunProjectTUI(ctx context.Context, targetDir, pattern string) error {
	return RunProjectTUIWithLang(ctx, targetDir, pattern, i18n.LangEN)
}

// RunProjectTUIWithLang launches the interactive project analyzer TUI with a chosen language.
func RunProjectTUIWithLang(ctx context.Context, targetDir, pattern string, lang i18n.Lang) error {
	m := NewProjectModelWithLang(ctx, targetDir, pattern, lang)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return m.runScanCmd()
}

func (m Model) runScanCmd() tea.Cmd {
	return func() tea.Msg {
		rep, err := analyzer.Scan(m.ctx, analyzer.ScanOptions{
			TargetDir: m.targetDir,
			Pattern:   m.pattern,
		})
		return ScanDoneMsg{Report: rep, Err: err}
	}
}

func (m Model) runBenchCmd() tea.Cmd {
	return func() tea.Msg {
		rep, err := analyzer.RunBench(m.ctx, analyzer.BenchOptions{
			TargetDir:    m.targetDir,
			Pattern:      m.pattern,
			BenchPattern: ".",
			BenchTime:    "300ms",
		})
		return benchDoneMsg{Report: rep, Err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(60, msg.Width)
		m.height = max(20, msg.Height)
		return m, nil

	case ScanDoneMsg:
		m.scanning = false
		m.scanErr = msg.Err
		if msg.Report != nil {
			m.report = msg.Report
		}
		m.clampCursor()
		return m, nil

	case benchDoneMsg:
		m.benching = false
		m.benchErr = msg.Err
		if msg.Report != nil {
			m.benchReport = msg.Report
		}
		return m, nil

	case tea.KeyMsg:
		if m.filtering {
			return m.handleFilterKey(msg)
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "1", "2", "3", "4", "5":
			m.activeTab = int(msg.String()[0] - '1')
			m.clampCursor()
			return m, nil
		case "tab", "right", "l":
			m.activeTab = (m.activeTab + 1) % len(tabKeys)
			m.clampCursor()
			return m, nil
		case "shift+tab", "left", "h":
			m.activeTab = (m.activeTab - 1 + len(tabKeys)) % len(tabKeys)
			m.clampCursor()
			return m, nil
		case "L":
			m.lang = i18n.NextLang(m.lang)
			return m, nil
		case "up", "k":
			m.moveCursor(-1)
			return m, nil
		case "down", "j":
			m.moveCursor(1)
			return m, nil
		case "pgup":
			m.moveCursor(-10)
			return m, nil
		case "pgdown":
			m.moveCursor(10)
			return m, nil
		case "g":
			m.cursors[m.activeTab] = 0
			return m, nil
		case "G":
			n := m.activeListLen()
			if n > 0 {
				m.cursors[m.activeTab] = n - 1
			}
			return m, nil
		case "/":
			m.filtering = true
			return m, nil
		case "esc":
			if m.filter != "" {
				m.filter = ""
				m.clampCursor()
			}
			return m, nil
		case "R":
			m.scanning = true
			m.scanErr = nil
			return m, m.runScanCmd()
		case "r":
			if m.activeTab == 4 && !m.benching {
				m.benching = true
				m.benchErr = nil
				return m, m.runBenchCmd()
			}
			return m, nil
		}
	}
	return m, nil
}

func (m Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		m.filtering = false
		m.clampCursor()
	case tea.KeyEsc:
		m.filtering = false
		m.filter = ""
		m.clampCursor()
	case tea.KeyBackspace:
		if len(m.filter) > 0 {
			r := []rune(m.filter)
			m.filter = string(r[:len(r)-1])
			m.clampCursor()
		}
	case tea.KeyRunes:
		m.filter += string(msg.Runes)
		m.clampCursor()
	}
	return m, nil
}

func (m *Model) moveCursor(delta int) {
	n := m.activeListLen()
	if n == 0 {
		m.cursors[m.activeTab] = 0
		return
	}
	next := m.cursors[m.activeTab] + delta
	next = max(0, min(n-1, next))
	m.cursors[m.activeTab] = next
}

func (m *Model) clampCursor() {
	n := m.activeListLen()
	if n == 0 {
		m.cursors[m.activeTab] = 0
		return
	}
	if m.cursors[m.activeTab] >= n {
		m.cursors[m.activeTab] = n - 1
	}
}

func (m Model) activeListLen() int {
	switch m.activeTab {
	case 1:
		return len(m.filteredEscapes())
	case 2:
		return len(m.filteredPadding())
	case 3:
		return len(m.filteredGoroutineRows())
	default:
		return 0
	}
}

func (m Model) View() string {
	var b strings.Builder

	// Top header
	b.WriteString(styleHeader.Render("godori"))
	b.WriteString("  " + styleMuted.Render(m.targetDir+" ("+m.pattern+")"))
	b.WriteString("  " + styleLow.Render("["+i18n.LangLabel(m.lang)+"]"))
	if m.filter != "" || m.filtering {
		b.WriteString("  " + styleMed.Render("Filter: "+m.filter))
	}
	b.WriteString("\n")

	// Tabs
	for i, key := range tabKeys {
		name := i18n.T(m.lang, key)
		if i == m.activeTab {
			b.WriteString(styleTabActive.Render(name))
		} else {
			b.WriteString(styleTabIdle.Render(name))
		}
		b.WriteString(" ")
	}
	b.WriteString("\n")

	if m.scanning {
		b.WriteString("\n" + styleBox.Width(m.width-2).Render(i18n.T(m.lang, "tui.scanning")))
		b.WriteString("\n" + m.helpBar())
		return b.String()
	}

	if m.scanErr != nil {
		b.WriteString("\n" + styleBannerErr.Render("Scan error: "+m.scanErr.Error()))
		b.WriteString("\n" + m.helpBar())
		return b.String()
	}

	if m.report == nil {
		b.WriteString("\n" + i18n.T(m.lang, "tui.no_report") + "\n" + m.helpBar())
		return b.String()
	}

	bodyHeight := max(10, m.height-6)
	switch m.activeTab {
	case 0:
		b.WriteString(m.viewOverview(bodyHeight))
	case 1:
		b.WriteString(m.viewEscapes(bodyHeight))
	case 2:
		b.WriteString(m.viewPadding(bodyHeight))
	case 3:
		b.WriteString(m.viewGoroutines(bodyHeight))
	case 4:
		b.WriteString(m.viewBench(bodyHeight))
	}

	b.WriteString("\n" + m.helpBar())
	return b.String()
}

func (m Model) helpBar() string {
	if m.filtering {
		return styleMuted.Render(i18n.T(m.lang, "tui.help.filter"))
	}
	if m.activeTab == 4 {
		return styleMuted.Render(i18n.T(m.lang, "tui.help.bench"))
	}
	return styleMuted.Render(i18n.T(m.lang, "tui.help.default"))
}

func (m Model) viewOverview(bodyHeight int) string {
	s := m.report.Summary
	var out strings.Builder

	kpi := fmt.Sprintf(
		"%s: %d   %s: %d   %s: %d structs (%d B)   %s: %d   %s: %d (H:%d M:%d L:%d)   %s: %dms",
		i18n.T(m.lang, "kpi.packages"), s.AnalyzedPackages,
		i18n.T(m.lang, "kpi.escapes"), s.TotalEscapes,
		i18n.T(m.lang, "kpi.padding"), s.TotalPaddingStructs, s.TotalSavedBytes,
		i18n.T(m.lang, "kpi.goroutines"), s.TotalGoroutineSpawns,
		i18n.T(m.lang, "kpi.risks"), s.TotalFindings,
		s.FindingsBySeverity["high"],
		s.FindingsBySeverity["medium"],
		s.FindingsBySeverity["low"],
		i18n.T(m.lang, "kpi.scan"), s.DurationMS,
	)
	out.WriteString(styleBox.Width(m.width-2).Render(kpi) + "\n")

	var left strings.Builder
	left.WriteString(styleHeader.Render(i18n.T(m.lang, "sec.escape_categories")) + "\n")
	if len(s.EscapesByCategory) == 0 {
		left.WriteString(styleMuted.Render("  "+i18n.T(m.lang, "lbl.none_detected")) + "\n")
	} else {
		cats := sortedKeys(s.EscapesByCategory)
		maxCount := 1
		for _, c := range cats {
			maxCount = max(maxCount, s.EscapesByCategory[c])
		}
		for _, c := range cats {
			cnt := s.EscapesByCategory[c]
			barLen := max(1, (cnt*20)/maxCount)
			left.WriteString(fmt.Sprintf("  %-18s %s %d\n", c, strings.Repeat("#", barLen), cnt))
		}
	}

	var right strings.Builder
	right.WriteString(styleHeader.Render(i18n.T(m.lang, "sec.top_risks")) + "\n")
	if len(m.report.Findings) == 0 {
		right.WriteString(styleMuted.Render("  "+i18n.T(m.lang, "lbl.no_risks")) + "\n")
	} else {
		for _, f := range m.report.Findings[:min(8, len(m.report.Findings))] {
			title, _, _ := i18n.LocalizeFinding(m.lang, f)
			right.WriteString(fmt.Sprintf("  %s %s:%d %s\n", sevBadge(f.Severity), f.RelFile, f.Line, title))
		}
	}

	colW := max(25, (m.width-4)/2)
	row := lipgloss.JoinHorizontal(
		lipgloss.Top,
		styleBox.Width(colW).Height(max(6, bodyHeight-5)).Render(left.String()),
		styleBox.Width(m.width-colW-4).Height(max(6, bodyHeight-5)).Render(right.String()),
	)
	out.WriteString(row)
	return out.String()
}

func (m Model) viewEscapes(bodyHeight int) string {
	items := m.filteredEscapes()
	if len(items) == 0 {
		return styleBox.Width(m.width-2).Height(bodyHeight).Render(i18n.T(m.lang, "lbl.no_escapes_filter"))
	}
	cur := min(m.cursors[1], len(items)-1)
	sel := items[cur]

	listLines := make([]string, len(items))
	for i, it := range items {
		listLines[i] = fmt.Sprintf("%s:%d [%s] %s", it.RelFile, it.Line, it.Category, it.Expr)
	}

	var detail strings.Builder
	detail.WriteString(styleHeader.Render(fmt.Sprintf("%s:%d:%d", sel.RelFile, sel.Line, sel.Col)) + "\n")
	detail.WriteString(fmt.Sprintf("Category: %s | Package: %s\n", sel.Category, sel.Package))
	detail.WriteString("Summary: " + sel.Summary + "\n")
	for _, d := range sel.Details {
		detail.WriteString("  " + styleMuted.Render(d) + "\n")
	}
	detail.WriteString("\n" + renderSnippet(sel.Snippet))

	return renderSplitPane(m.width, bodyHeight, listLines, cur, detail.String())
}

func (m Model) viewPadding(bodyHeight int) string {
	items := m.filteredPadding()
	if len(items) == 0 {
		return styleBox.Width(m.width-2).Height(bodyHeight).Render(i18n.T(m.lang, "lbl.no_structs"))
	}
	cur := min(m.cursors[2], len(items)-1)
	sel := items[cur]

	listLines := make([]string, len(items))
	for i, it := range items {
		if it.SavedBytes > 0 {
			listLines[i] = fmt.Sprintf("[-%dB / %.1f%%] %s (%s:%d)", it.SavedBytes, it.SavedPercent, it.StructName, it.RelFile, it.Line)
		} else {
			listLines[i] = fmt.Sprintf("[OK %dB] %s (%s:%d)", it.CurrentSize, it.StructName, it.RelFile, it.Line)
		}
	}

	fieldIDByLabel := make(map[string]int, len(sel.CurrentFields))
	for i, f := range sel.CurrentFields {
		fieldIDByLabel[f.Name] = i
	}

	var detail strings.Builder
	detail.WriteString(styleHeader.Render(fmt.Sprintf("%s (%s:%d)", sel.StructName, sel.RelFile, sel.Line)) + "\n")
	if sel.SavedBytes > 0 {
		detail.WriteString(styleHigh.Render(fmt.Sprintf("Size: %d B -> %d B (-%d B, %.1f%%)", sel.CurrentSize, sel.OptimalSize, sel.SavedBytes, sel.SavedPercent)) + "\n\n")
	} else {
		detail.WriteString(styleOK.Render(fmt.Sprintf("Size: %d B (%s)", sel.CurrentSize, i18n.T(m.lang, "lbl.optimal_ok"))) + "\n\n")
	}

	if len(sel.CurrentBlocks) > 0 {
		detail.WriteString(styleHeader.Render(i18n.T(m.lang, "lbl.current_blocks")) + "\n")
		detail.WriteString(renderColoredMemoryGrid(sel.CurrentBlocks, sel.CurrentSize, 8, fieldIDByLabel) + "\n")
	}
	if sel.SavedBytes > 0 && len(sel.OptimalBlocks) > 0 {
		detail.WriteString(styleHeader.Render(i18n.T(m.lang, "lbl.optimal_blocks")) + "\n")
		detail.WriteString(renderColoredMemoryGrid(sel.OptimalBlocks, sel.OptimalSize, 8, fieldIDByLabel) + "\n")
	}

	detail.WriteString(i18n.T(m.lang, "lbl.field_legend") + "\n")
	for i, f := range sel.CurrentFields {
		badge := fieldPalette[i%len(fieldPalette)].Render(fmt.Sprintf("F%d", i))
		detail.WriteString(fmt.Sprintf("  %s %-16s %-14s size=%2d align=%2d off=%2d\n", badge, f.Name, f.Type, f.Size, f.Align, f.Offset))
	}
	if sel.SavedBytes > 0 && len(sel.SuggestedOrder) > 0 {
		detail.WriteString("\n" + i18n.T(m.lang, "lbl.suggested_order") + " " + strings.Join(sel.SuggestedOrder, ", ") + "\n")
	}
	detail.WriteString("\n" + renderSnippet(sel.Snippet))

	return renderSplitPane(m.width, bodyHeight, listLines, cur, detail.String())
}

func renderColoredMemoryGrid(blocks []model.MemoryBlock, totalSize int64, wordSize int64, fieldIDByLabel map[string]int) string {
	if len(blocks) == 0 || totalSize <= 0 {
		return ""
	}
	if wordSize <= 0 {
		wordSize = 8
	}
	type byteCell struct {
		tag     string
		isPad   bool
		fieldID int
	}
	cells := make([]byteCell, totalSize)
	for i := range cells {
		cells[i] = byteCell{tag: "..", isPad: true}
	}
	fallbackIdx := 0
	for _, b := range blocks {
		if b.Kind == "field" {
			fid := fallbackIdx
			if mapped, ok := fieldIDByLabel[b.Label]; ok {
				fid = mapped
			}
			tag := fmt.Sprintf("F%d", fid)
			if len(tag) > 2 {
				tag = "F+"
			}
			end := min(totalSize, b.Offset+b.Size)
			for off := max(int64(0), b.Offset); off < end; off++ {
				cells[off] = byteCell{tag: tag, isPad: false, fieldID: fid}
			}
			fallbackIdx++
		}
	}

	totalRows := (totalSize + wordSize - 1) / wordSize
	var out strings.Builder
	renderRow := func(r int64) {
		start := r * wordSize
		end := min(totalSize, start+wordSize)
		out.WriteString(fmt.Sprintf("  0x%02x ", start))
		for off := start; off < start+wordSize; off++ {
			if off < end {
				c := cells[off]
				if c.isPad {
					out.WriteString(stylePadCell.Render(".."))
				} else {
					out.WriteString(fieldPalette[c.fieldID%len(fieldPalette)].Render(c.tag))
				}
			} else {
				out.WriteString("  ")
			}
			out.WriteString(" ")
		}
		out.WriteString("\n")
	}

	if totalRows <= 10 {
		for r := range totalRows {
			renderRow(r)
		}
	} else {
		for r := range int64(8) {
			renderRow(r)
		}
		out.WriteString(styleMuted.Render(fmt.Sprintf("  ... (%d more words) ...\n", totalRows-9)))
		renderRow(totalRows - 1)
	}
	return out.String()
}

func (m Model) viewGoroutines(bodyHeight int) string {
	rows := m.filteredGoroutineRows()
	if len(rows) == 0 {
		return styleBox.Width(m.width-2).Height(bodyHeight).Render(i18n.T(m.lang, "lbl.no_goroutines_filter"))
	}
	cur := min(m.cursors[3], len(rows)-1)
	sel := rows[cur]

	listLines := make([]string, len(rows))
	for i, r := range rows {
		if r.isFinding {
			listLines[i] = fmt.Sprintf("[%s] %s:%d %s", strings.ToUpper(r.finding.Severity), r.finding.RelFile, r.finding.Line, r.finding.RuleID)
		} else {
			listLines[i] = fmt.Sprintf("[SPAWN] %s:%d %s -> go %s", r.spawn.RelFile, r.spawn.Line, r.spawn.Caller, r.spawn.Target)
		}
	}

	var detail strings.Builder
	if sel.isFinding {
		f := sel.finding
		title, msg, sug := i18n.LocalizeFinding(m.lang, f)
		detail.WriteString(sevBadge(f.Severity) + " " + styleHeader.Render(f.RuleID) + "\n")
		detail.WriteString(fmt.Sprintf("%s: %s:%d\n", i18n.T(m.lang, "lbl.location"), f.RelFile, f.Line))
		detail.WriteString(i18n.T(m.lang, "lbl.title") + ": " + title + "\n\n")
		detail.WriteString(i18n.T(m.lang, "lbl.why") + ": " + msg + "\n")
		detail.WriteString(i18n.T(m.lang, "lbl.fix") + ": " + sug + "\n\n")
		detail.WriteString(renderSnippet(f.Snippet))
	} else {
		g := sel.spawn
		detail.WriteString(styleHeader.Render(fmt.Sprintf("go %s (%s:%d)", g.Target, g.RelFile, g.Line)) + "\n")
		detail.WriteString(fmt.Sprintf("Caller: %s | Package: %s\n", g.Caller, g.Package))
		detail.WriteString(fmt.Sprintf("InLoop: %v | HasContext: %v | HasWaitGroup: %v | HasLimiter: %v\n\n",
			g.InLoop, g.HasContext, g.HasWaitGroup, g.HasLimiter))
		detail.WriteString(renderSnippet(g.Snippet))
	}

	return renderSplitPane(m.width, bodyHeight, listLines, cur, detail.String())
}

func (m Model) viewBench(bodyHeight int) string {
	var out strings.Builder
	if m.benching {
		out.WriteString(i18n.T(m.lang, "lbl.bench_running") + "\n")
		return styleBox.Width(m.width-2).Height(bodyHeight).Render(out.String())
	}
	if m.benchErr != nil {
		out.WriteString(styleBannerErr.Render("Benchmark error: "+m.benchErr.Error()) + "\n")
	}
	if m.benchReport == nil {
		out.WriteString(i18n.T(m.lang, "lbl.bench_prompt") + "\n")
		return styleBox.Width(m.width-2).Height(bodyHeight).Render(out.String())
	}

	out.WriteString(styleHeader.Render(i18n.T(m.lang, "sec.benchmarks")) + fmt.Sprintf(" (%dms)\n", m.benchReport.DurationMS))
	if len(m.benchReport.Benchmarks) == 0 {
		out.WriteString("  " + i18n.T(m.lang, "lbl.no_benchmarks") + "\n")
	} else {
		for _, b := range m.benchReport.Benchmarks {
			out.WriteString(fmt.Sprintf("  %-34s %9d iters  %9.1f ns/op  %7d B/op  %5d allocs/op\n",
				b.Name, b.Iterations, b.NsPerOp, b.BytesPerOp, b.AllocsPerOp))
		}
	}

	if len(m.benchReport.SizeClasses) > 0 {
		out.WriteString("\n" + styleHeader.Render(i18n.T(m.lang, "sec.size_classes")) + "\n")
		out.WriteString(format.RenderSizeClassBars(m.benchReport.SizeClasses, 24))
	}

	out.WriteString("\n" + styleHeader.Render(i18n.T(m.lang, "sec.top_alloc_space")) + "\n")
	for _, fn := range m.benchReport.TopAllocSpace[:min(10, len(m.benchReport.TopAllocSpace))] {
		out.WriteString(fmt.Sprintf("  %-46s flat=%s  cum=%s\n",
			fn.Function, format.HumanBytes(fn.FlatBytes), format.HumanBytes(fn.CumBytes)))
	}
	for _, e := range m.benchReport.Errors {
		out.WriteString("\n" + styleBannerErr.Render("WARN: "+e))
	}
	return styleBox.Width(m.width-2).Height(bodyHeight).Render(out.String())
}

func (m Model) filteredEscapes() []model.EscapeItem {
	if m.report == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(m.filter))
	if q == "" {
		return m.report.Escapes
	}
	var out []model.EscapeItem
	for _, it := range m.report.Escapes {
		if strings.Contains(strings.ToLower(it.RelFile+" "+it.Category+" "+it.Summary), q) {
			out = append(out, it)
		}
	}
	return out
}

func (m Model) filteredPadding() []model.PaddingIssue {
	if m.report == nil {
		return nil
	}
	source := m.report.StructLayouts
	if len(source) == 0 {
		source = m.report.PaddingIssues
	}
	q := strings.ToLower(strings.TrimSpace(m.filter))
	if q == "" {
		return source
	}
	var out []model.PaddingIssue
	for _, it := range source {
		if strings.Contains(strings.ToLower(it.RelFile+" "+it.StructName), q) {
			out = append(out, it)
		}
	}
	return out
}

func (m Model) filteredGoroutineRows() []goroutineRow {
	if m.report == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(m.filter))
	out := make([]goroutineRow, 0, len(m.report.Findings)+len(m.report.GoroutineSpawns))
	for _, f := range m.report.Findings {
		if q == "" || strings.Contains(strings.ToLower(f.RuleID+" "+f.RelFile+" "+f.Title+" "+f.Severity), q) {
			out = append(out, goroutineRow{isFinding: true, finding: f})
		}
	}
	for _, g := range m.report.GoroutineSpawns {
		if q == "" || strings.Contains(strings.ToLower(g.RelFile+" "+g.Caller+" "+g.Target), q) {
			out = append(out, goroutineRow{isFinding: false, spawn: g})
		}
	}
	return out
}

func renderSplitPane(totalW, bodyH int, listLines []string, cursor int, detail string) string {
	leftW := max(28, totalW*42/100)
	rightW := max(30, totalW-leftW-4)
	visible := max(4, bodyH-2)

	start := 0
	if cursor >= visible {
		start = cursor - visible + 1
	}
	end := min(len(listLines), start+visible)

	var lb strings.Builder
	for i := start; i < end; i++ {
		line := truncateLine(listLines[i], leftW-4)
		if i == cursor {
			lb.WriteString(styleSelected.Render(line))
		} else {
			lb.WriteString(line)
		}
		if i+1 < end {
			lb.WriteString("\n")
		}
	}

	leftPane := styleBox.Width(leftW).Height(bodyH).Render(lb.String())
	rightPane := styleBox.Width(rightW).Height(bodyH).Render(detail)
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)
}

func renderSnippet(s *model.CodeSnippet) string {
	if s == nil || len(s.Lines) == 0 {
		return styleMuted.Render("(source snippet unavailable)")
	}
	var b strings.Builder
	for i, line := range s.Lines {
		ln := s.StartLine + i
		prefix := fmt.Sprintf("%4d | ", ln)
		if ln == s.HighlightLine {
			b.WriteString(styleHighlight.Render("> "+prefix+line) + "\n")
		} else {
			b.WriteString(styleMuted.Render("  "+prefix) + line + "\n")
		}
	}
	return b.String()
}

func sevBadge(sev string) string {
	switch sev {
	case "high":
		return styleHigh.Render("[HIGH]")
	case "medium":
		return styleMed.Render("[MED]")
	default:
		return styleLow.Render("[LOW]")
	}
}

func truncateLine(s string, maxLen int) string {
	if maxLen <= 3 {
		return s
	}
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen-3]) + "..."
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
