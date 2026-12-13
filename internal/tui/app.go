// Package tui implements the interactive Bubble Tea terminal UI for godori.
package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/fixer"
	"github.com/JAICHANGPARK/godori/internal/format"
	"github.com/JAICHANGPARK/godori/internal/guidelines"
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

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type spinnerTickMsg time.Time

func spinnerTickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return spinnerTickMsg(t)
	})
}

type fixPreviewDoneMsg struct {
	Diff string
	Err  error
}

// Model is the Bubble Tea model for local project analysis.
// Fields are ordered by alignment/size for zero padding waste.
type Model struct {
	ctx         context.Context
	report      *model.ScanReport
	benchReport *model.BenchReport
	scanErr     error
	benchErr    error
	fixErr      error
	targetDir   string
	pattern     string
	filter      string
	sevFilter   string
	fixDiff     string
	lang        i18n.Lang

	width        int
	height       int
	activeTab    int
	detailScroll int
	spinnerIdx   int
	cursors      [5]int

	scanning  bool
	benching  bool
	fixing    bool
	filtering bool
	showHelp  bool
	showGuide bool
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
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.runScanCmd(), spinnerTickCmd())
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

func (m Model) runFixPreviewCmd() tea.Cmd {
	return func() tea.Msg {
		rep, err := fixer.FixPadding(m.ctx, fixer.FixOptions{
			TargetDir: m.targetDir,
			Pattern:   m.pattern,
			DryRun:    true,
		})
		if err != nil {
			return fixPreviewDoneMsg{Err: err}
		}
		return fixPreviewDoneMsg{Diff: rep.Diff}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(60, msg.Width)
		m.height = max(20, msg.Height)
		return m, nil

	case spinnerTickMsg:
		if m.scanning || m.benching || m.fixing {
			m.spinnerIdx = (m.spinnerIdx + 1) % len(spinnerFrames)
			return m, spinnerTickCmd()
		}
		return m, nil

	case ScanDoneMsg:
		m.scanning = false
		m.scanErr = msg.Err
		if msg.Report != nil {
			m.report = msg.Report
		}
		m.detailScroll = 0
		m.clampCursor()
		return m, nil

	case benchDoneMsg:
		m.benching = false
		m.benchErr = msg.Err
		if msg.Report != nil {
			m.benchReport = msg.Report
		}
		m.detailScroll = 0
		return m, nil

	case fixPreviewDoneMsg:
		m.fixing = false
		m.fixErr = msg.Err
		m.fixDiff = msg.Diff
		m.detailScroll = 0
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		if m.filtering {
			return m.handleFilterKey(msg)
		}
		if m.showHelp {
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "?", "esc", "enter":
				m.showHelp = false
			}
			return m, nil
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "?":
			m.showHelp = true
			return m, nil
		case "1", "2", "3", "4", "5":
			m.activeTab = int(msg.String()[0] - '1')
			m.detailScroll = 0
			m.clampCursor()
			return m, nil
		case "tab", "right", "l":
			m.activeTab = (m.activeTab + 1) % len(tabKeys)
			m.detailScroll = 0
			m.clampCursor()
			return m, nil
		case "shift+tab", "left", "h":
			m.activeTab = (m.activeTab - 1 + len(tabKeys)) % len(tabKeys)
			m.detailScroll = 0
			m.clampCursor()
			return m, nil
		case "L":
			m.lang = i18n.NextLang(m.lang)
			return m, nil
		case "up", "k":
			m.moveCursor(-1)
			m.detailScroll = 0
			return m, nil
		case "down", "j":
			m.moveCursor(1)
			m.detailScroll = 0
			return m, nil
		case "pgup":
			m.moveCursor(-10)
			m.detailScroll = 0
			return m, nil
		case "pgdown":
			m.moveCursor(10)
			m.detailScroll = 0
			return m, nil
		case "g":
			m.cursors[m.activeTab] = 0
			m.detailScroll = 0
			return m, nil
		case "G":
			n := m.activeListLen()
			if n > 0 {
				m.cursors[m.activeTab] = n - 1
			}
			m.detailScroll = 0
			return m, nil
		case "[", "ctrl+u":
			m.detailScroll = max(0, m.detailScroll-4)
			return m, nil
		case "]", "ctrl+d":
			m.detailScroll += 4
			return m, nil
		case "s":
			if m.activeTab == 3 {
				m.sevFilter = nextSeverityFilter(m.sevFilter)
				m.detailScroll = 0
				m.clampCursor()
			}
			return m, nil
		case "enter", "e":
			if m.activeTab == 3 {
				m.showGuide = !m.showGuide
				m.detailScroll = 0
			}
			return m, nil
		case "f":
			if m.activeTab == 2 && !m.fixing {
				if m.fixDiff != "" {
					m.fixDiff = ""
					m.fixErr = nil
					m.detailScroll = 0
					return m, nil
				}
				m.fixing = true
				m.fixErr = nil
				return m, tea.Batch(m.runFixPreviewCmd(), spinnerTickCmd())
			}
			return m, nil
		case "/":
			m.filtering = true
			return m, nil
		case "esc":
			if m.fixDiff != "" || m.fixErr != nil {
				m.fixDiff = ""
				m.fixErr = nil
				m.detailScroll = 0
				return m, nil
			}
			if m.showGuide {
				m.showGuide = false
				m.detailScroll = 0
				return m, nil
			}
			if m.filter != "" || m.sevFilter != "" {
				m.filter = ""
				m.sevFilter = ""
				m.detailScroll = 0
				m.clampCursor()
			}
			return m, nil
		case "R":
			m.scanning = true
			m.scanErr = nil
			m.fixDiff = ""
			return m, tea.Batch(m.runScanCmd(), spinnerTickCmd())
		case "r":
			if m.activeTab == 4 && !m.benching {
				m.benching = true
				m.benchErr = nil
				return m, tea.Batch(m.runBenchCmd(), spinnerTickCmd())
			}
			return m, nil
		}
	}
	return m, nil
}

func nextSeverityFilter(cur string) string {
	switch cur {
	case "":
		return "high"
	case "high":
		return "medium"
	case "medium":
		return "low"
	default:
		return ""
	}
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.showHelp || m.scanning {
		return m, nil
	}
	leftW := max(28, m.width*42/100)
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if msg.X <= leftW && (m.activeTab == 1 || m.activeTab == 2 || m.activeTab == 3) {
			m.moveCursor(-1)
			m.detailScroll = 0
		} else {
			m.detailScroll = max(0, m.detailScroll-3)
		}
		return m, nil
	case tea.MouseButtonWheelDown:
		if msg.X <= leftW && (m.activeTab == 1 || m.activeTab == 2 || m.activeTab == 3) {
			m.moveCursor(1)
			m.detailScroll = 0
		} else {
			m.detailScroll += 3
		}
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if msg.Y == 1 {
			x := 0
			for i, key := range tabKeys {
				name := i18n.T(m.lang, key)
				w := lipgloss.Width(styleTabIdle.Render(name)) + 1
				if msg.X >= x && msg.X < x+w {
					m.activeTab = i
					m.detailScroll = 0
					m.clampCursor()
					return m, nil
				}
				x += w
			}
			return m, nil
		}
		if msg.Y >= 3 && msg.X <= leftW && (m.activeTab == 1 || m.activeTab == 2 || m.activeTab == 3) {
			idx := msg.Y - 3
			n := m.activeListLen()
			if idx >= 0 && idx < n {
				m.cursors[m.activeTab] = idx
				m.detailScroll = 0
			}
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
	if m.sevFilter != "" {
		b.WriteString("  " + styleHigh.Render("[Sev: "+strings.ToUpper(m.sevFilter)+"]"))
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

	if m.showHelp {
		bodyHeight := max(10, m.height-6)
		b.WriteString(renderProjectHelpOverlay(m.width, bodyHeight))
		b.WriteString("\n" + m.helpBar())
		return b.String()
	}

	if m.scanning {
		spin := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
		b.WriteString("\n" + styleBox.Width(m.width-2).Render(spin+" "+i18n.T(m.lang, "tui.scanning")))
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
	if m.showHelp {
		return styleMuted.Render("?/esc/enter: close help | q: quit")
	}
	if m.filtering {
		return styleMuted.Render(i18n.T(m.lang, "tui.help.filter"))
	}
	switch m.activeTab {
	case 2:
		return styleMuted.Render(i18n.T(m.lang, "tui.help.default") + " | [/]: scroll | f: fix diff | ?: help")
	case 3:
		return styleMuted.Render(i18n.T(m.lang, "tui.help.default") + " | [/]: scroll | enter: guide | s: sev | ?: help")
	case 4:
		return styleMuted.Render(i18n.T(m.lang, "tui.help.bench") + " | [/]: scroll | ?: help")
	default:
		return styleMuted.Render(i18n.T(m.lang, "tui.help.default") + " | [/]: scroll | ?: help")
	}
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

	return renderSplitPane(m.width, bodyHeight, listLines, cur, detail.String(), m.detailScroll)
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
	if m.fixing {
		spin := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
		detail.WriteString(styleMed.Render(spin+" Computing dry-run padding fix diff...") + "\n\n")
	} else if m.fixErr != nil {
		detail.WriteString(styleBannerErr.Render("Fix preview error: "+m.fixErr.Error()) + "\n\n")
	} else if m.fixDiff != "" {
		detail.WriteString(styleOK.Render("=== Dry-Run Fix Preview (`godori fix --dry-run`, press f/esc to close) ===") + "\n")
		detail.WriteString(m.fixDiff + "\n")
	} else {
		detail.WriteString("\n" + renderSnippet(sel.Snippet))
	}

	return renderSplitPane(m.width, bodyHeight, listLines, cur, detail.String(), m.detailScroll)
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
		if m.showGuide {
			if items, err := guidelines.Explain([]string{f.RuleID}); err == nil && len(items) > 0 {
				g := items[0]
				detail.WriteString(styleOK.Render("=== Guideline ("+g.ID+", Go "+g.MinGoVersion+"+) ===") + "\n")
				if g.CWE != "" {
					detail.WriteString("CWE: " + g.CWE + "\n")
				}
				detail.WriteString(styleHigh.Render("Avoid:") + "\n" + g.Avoid + "\n\n")
				detail.WriteString(styleOK.Render("Prefer:") + "\n" + g.Prefer + "\n\n")
			}
		} else {
			detail.WriteString(styleMuted.Render("(Press Enter or 'e' to show Avoid/Prefer guide)") + "\n\n")
		}
		detail.WriteString(renderSnippet(f.Snippet))
	} else {
		g := sel.spawn
		detail.WriteString(styleHeader.Render(fmt.Sprintf("go %s (%s:%d)", g.Target, g.RelFile, g.Line)) + "\n")
		detail.WriteString(fmt.Sprintf("Caller: %s | Package: %s\n", g.Caller, g.Package))
		detail.WriteString(fmt.Sprintf("InLoop: %v | HasContext: %v | HasWaitGroup: %v | HasLimiter: %v\n\n",
			g.InLoop, g.HasContext, g.HasWaitGroup, g.HasLimiter))
		detail.WriteString(renderSnippet(g.Snippet))
	}

	return renderSplitPane(m.width, bodyHeight, listLines, cur, detail.String(), m.detailScroll)
}

func (m Model) viewBench(bodyHeight int) string {
	var out strings.Builder
	if m.benching {
		spin := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
		out.WriteString(spin + " " + i18n.T(m.lang, "lbl.bench_running") + "\n")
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
	return styleBox.Width(m.width-2).Height(bodyHeight).Render(scrollContent(out.String(), max(4, bodyHeight-2), m.detailScroll))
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
		if m.sevFilter != "" && !strings.EqualFold(f.Severity, m.sevFilter) {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(f.RuleID+" "+f.RelFile+" "+f.Title+" "+f.Severity), q) {
			out = append(out, goroutineRow{isFinding: true, finding: f})
		}
	}
	for _, g := range m.report.GoroutineSpawns {
		if m.sevFilter != "" {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(g.RelFile+" "+g.Caller+" "+g.Target), q) {
			out = append(out, goroutineRow{isFinding: false, spawn: g})
		}
	}
	return out
}

func renderSplitPane(totalW, bodyH int, listLines []string, cursor int, detail string, detailScroll int) string {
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

	detailBody := scrollContent(detail, visible, detailScroll)
	leftPane := styleBox.Width(leftW).Height(bodyH).Render(lb.String())
	rightPane := styleBox.Width(rightW).Height(bodyH).Render(detailBody)
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)
}

func scrollContent(content string, visibleLines, offset int) string {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	total := len(lines)
	if total <= visibleLines || visibleLines <= 2 {
		return content
	}
	bodySlots := visibleLines - 1
	maxOffset := max(0, total-bodySlots)
	start := max(0, min(offset, maxOffset))
	end := min(total, start+bodySlots)
	slice := strings.Join(lines[start:end], "\n")
	footer := styleMuted.Render(fmt.Sprintf("Lines %d-%d/%d  ([ / ] or wheel to scroll)", start+1, end, total))
	return slice + "\n" + footer
}

func renderProjectHelpOverlay(width, height int) string {
	lines := []string{
		styleHeader.Render("godori TUI Keyboard & Mouse Shortcuts"),
		"",
		"  1-5 / Tab / Click    Switch analysis tabs",
		"  j / k / Up / Down    Move list selection (or mouse wheel/click)",
		"  [ / ] or Ctrl+U/D    Scroll right detail pane (or mouse wheel)",
		"  /  then Esc          Filter items by file, rule, or summary",
		"  s  (Tab 4)           Cycle severity filter: all -> HIGH -> MED -> LOW",
		"  Enter / e (Tab 4)    Toggle Avoid/Prefer remediation guide",
		"  f  (Tab 3)           Preview `godori fix --dry-run` struct diff",
		"  r  (Tab 5)           Run `go test -bench . -benchmem`",
		"  R                    Re-scan project",
		"  L                    Cycle language (EN / 한국어 / 中文 / 日本語)",
		"  ? / q                Toggle this help / Quit",
	}
	return styleBox.Width(width-2).Height(height).Render(strings.Join(lines, "\n"))
}

func renderSparkline(values []int64, maxPoints int) string {
	if len(values) == 0 {
		return ""
	}
	blocks := []rune("▁▂▃▄▅▆▇█")
	start := 0
	if maxPoints > 0 && len(values) > maxPoints {
		start = len(values) - maxPoints
	}
	window := values[start:]
	minV, maxV := window[0], window[0]
	for _, v := range window[1:] {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	var out strings.Builder
	span := maxV - minV
	for _, v := range window {
		if span <= 0 {
			out.WriteRune(blocks[3])
			continue
		}
		idx := int((v - minV) * int64(len(blocks)-1) / span)
		idx = max(0, min(len(blocks)-1, idx))
		out.WriteRune(blocks[idx])
	}
	return out.String()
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

func truncateLine(s string, maxWidth int) string {
	if maxWidth <= 3 || lipgloss.Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	curW := 0
	limit := maxWidth - 3
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if curW+rw > limit {
			break
		}
		b.WriteRune(r)
		curW += rw
	}
	return b.String() + "..."
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
