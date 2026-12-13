package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/format"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
)

// LiveDataMsg carries a polled live pprof snapshot.
type LiveDataMsg struct {
	Report *model.PprofReport
	Err    error
}

type liveTickMsg time.Time

// LiveModel is the Bubble Tea model for real-time pprof + goroutineleak monitoring.
type LiveModel struct {
	ctx      context.Context
	baseURL  string
	interval time.Duration
	opts     analyzer.PprofOptions

	width  int
	height int

	pane    int // 0 = Goroutine Clusters & Leaks, 1 = Heap Top Allocators
	cursor  int
	paused  bool
	loading bool
	err     error
	lang    i18n.Lang

	baseline *model.PprofReport
	current  *model.PprofReport
}

// NewLiveModel constructs a LiveModel for the given pprof URL and polling interval.
func NewLiveModel(ctx context.Context, baseURL string, interval time.Duration) LiveModel {
	return NewLiveModelWithOptions(ctx, baseURL, interval, analyzer.PprofOptions{})
}

// NewLiveModelWithOptions constructs a LiveModel with custom pprof and OOM options.
func NewLiveModelWithOptions(ctx context.Context, baseURL string, interval time.Duration, opts analyzer.PprofOptions) LiveModel {
	return NewLiveModelWithOptionsAndLang(ctx, baseURL, interval, opts, i18n.LangEN)
}

// NewLiveModelWithOptionsAndLang constructs a LiveModel with custom pprof, OOM, and language options.
func NewLiveModelWithOptionsAndLang(ctx context.Context, baseURL string, interval time.Duration, opts analyzer.PprofOptions, lang i18n.Lang) LiveModel {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	if lang == "" {
		lang = i18n.LangEN
	}
	return LiveModel{
		ctx:      ctx,
		baseURL:  baseURL,
		interval: interval,
		opts:     opts,
		width:    120,
		height:   36,
		loading:  true,
		lang:     lang,
	}
}

// RunLivePprofTUI launches the interactive live pprof monitor TUI.
func RunLivePprofTUI(ctx context.Context, baseURL string, interval time.Duration) error {
	return RunLivePprofTUIWithOptions(ctx, baseURL, interval, analyzer.PprofOptions{})
}

// RunLivePprofTUIWithOptions launches the live pprof monitor TUI with OOM options.
func RunLivePprofTUIWithOptions(ctx context.Context, baseURL string, interval time.Duration, opts analyzer.PprofOptions) error {
	return RunLivePprofTUIWithOptionsAndLang(ctx, baseURL, interval, opts, i18n.LangEN)
}

// RunLivePprofTUIWithOptionsAndLang launches the live pprof monitor TUI with OOM and language options.
func RunLivePprofTUIWithOptionsAndLang(ctx context.Context, baseURL string, interval time.Duration, opts analyzer.PprofOptions, lang i18n.Lang) error {
	m := NewLiveModelWithOptionsAndLang(ctx, baseURL, interval, opts, lang)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}

func (m LiveModel) Init() tea.Cmd {
	return tea.Batch(m.fetchCmd(), m.tickCmd())
}

func (m LiveModel) fetchCmd() tea.Cmd {
	return func() tea.Msg {
		rep, err := analyzer.AnalyzeLivePprofWithOptions(m.ctx, m.baseURL, m.opts)
		return LiveDataMsg{Report: rep, Err: err}
	}
}

func (m LiveModel) tickCmd() tea.Cmd {
	return tea.Tick(m.interval, func(t time.Time) tea.Msg {
		return liveTickMsg(t)
	})
}

func (m LiveModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(60, msg.Width)
		m.height = max(20, msg.Height)
		return m, nil

	case LiveDataMsg:
		m.loading = false
		m.err = msg.Err
		if msg.Report != nil {
			m.current = msg.Report
			if m.baseline == nil {
				m.baseline = msg.Report
			}
			m.clampLiveCursor()
		}
		return m, nil

	case liveTickMsg:
		if m.paused {
			return m, m.tickCmd()
		}
		return m, tea.Batch(m.fetchCmd(), m.tickCmd())

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab", "1", "2":
			switch msg.String() {
			case "1":
				m.pane = 0
			case "2":
				m.pane = 1
			default:
				m.pane = (m.pane + 1) % 2
			}
			m.cursor = 0
			return m, nil
		case " ":
			m.paused = !m.paused
			return m, nil
		case "L":
			m.lang = i18n.NextLang(m.lang)
			return m, nil
		case "b":
			if m.current != nil {
				m.baseline = m.current
			}
			return m, nil
		case "r":
			m.loading = true
			return m, m.fetchCmd()
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "j":
			n := m.liveListLen()
			if m.cursor+1 < n {
				m.cursor++
			}
			return m, nil
		}
	}
	return m, nil
}

func (m *LiveModel) clampLiveCursor() {
	n := m.liveListLen()
	if n == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
}

func (m LiveModel) liveListLen() int {
	if m.current == nil {
		return 0
	}
	if m.pane == 0 {
		return len(m.current.ConfirmedLeaks) + len(m.current.GoroutineClusters)
	}
	return len(m.current.TopInuseSpace)
}

func (m LiveModel) View() string {
	var b strings.Builder

	status := "LIVE"
	if m.paused {
		status = "PAUSED"
	}
	b.WriteString(styleHeader.Render("godori live pprof") + "  " + styleMuted.Render(m.baseURL) + "  " + styleMed.Render("["+status+"]") + "  " + styleLow.Render("["+i18n.LangLabel(m.lang)+"]") + "\n")

	for i, key := range []string{"live.tab.goroutines", "live.tab.heap"} {
		name := i18n.T(m.lang, key)
		if i == m.pane {
			b.WriteString(styleTabActive.Render(name))
		} else {
			b.WriteString(styleTabIdle.Render(name))
		}
		b.WriteString(" ")
	}
	b.WriteString("\n")

	if m.err != nil {
		b.WriteString(styleBannerErr.Render("Error: "+m.err.Error()) + "\n")
	}
	if m.current == nil {
		b.WriteString("\n" + styleBox.Width(m.width-2).Render(i18n.T(m.lang, "tui.live.connecting")))
		b.WriteString("\n" + m.liveHelpBar())
		return b.String()
	}

	gDelta := 0
	var hDelta int64
	if m.baseline != nil {
		gDelta = m.current.TotalGoroutines - m.baseline.TotalGoroutines
		hDelta = m.current.TotalInuseBytes - m.baseline.TotalInuseBytes
	}

	summary := fmt.Sprintf(
		"%s: %d (%+d)   Heap Inuse: %s (%+d B)   Heap Alloc: %s   goroutineleak: %v (%d)   %s",
		i18n.T(m.lang, "kpi.goroutines"), m.current.TotalGoroutines, gDelta,
		format.HumanBytes(m.current.TotalInuseBytes), hDelta,
		format.HumanBytes(m.current.TotalAllocBytes),
		m.current.LeakProfileSupported, len(m.current.ConfirmedLeaks),
		m.current.Timestamp.Format("15:04:05"),
	)
	b.WriteString(styleBox.Width(m.width-2).Render(summary) + "\n")

	if len(m.current.ConfirmedLeaks) > 0 {
		b.WriteString(styleHigh.Render(fmt.Sprintf(i18n.T(m.lang, "tui.live.alert_leak"), len(m.current.ConfirmedLeaks))) + "\n")
	}

	if r := m.current.OOMRisk; r != nil && r.Level != "ok" {
		banner := fmt.Sprintf("OOM RISK [%s]: usage=%s", strings.ToUpper(r.Level), format.HumanBytes(r.CurrentUsageBytes))
		if r.MemoryLimitBytes > 0 {
			banner += fmt.Sprintf("/%s (%.1f%%)", format.HumanBytes(r.MemoryLimitBytes), r.UsagePercent)
		}
		if r.GCCPUFraction > 0 {
			banner += fmt.Sprintf(" gcCpu=%.1f%%", r.GCCPUFraction*100)
		}
		if len(r.Reasons) > 0 {
			banner += " | " + strings.Join(r.Reasons, "; ")
		}
		if r.Level == "critical" {
			b.WriteString(styleHigh.Render(banner) + "\n")
		} else {
			b.WriteString(styleMed.Render(banner) + "\n")
		}
	}

	// State breakdown line
	if len(m.current.StateCounts) > 0 {
		var parts []string
		for _, k := range slices.Sorted(maps.Keys(m.current.StateCounts)) {
			parts = append(parts, fmt.Sprintf("%s=%d", k, m.current.StateCounts[k]))
		}
		b.WriteString(styleMuted.Render("States: "+strings.Join(parts, " | ")) + "\n")
	}

	bodyH := max(8, m.height-9)
	if m.pane == 0 {
		b.WriteString(m.viewLiveGoroutines(bodyH))
	} else {
		b.WriteString(m.viewLiveHeap(bodyH))
	}

	b.WriteString("\n" + m.liveHelpBar())
	return b.String()
}

func (m LiveModel) viewLiveGoroutines(bodyH int) string {
	all := make([]model.GoroutineCluster, 0, len(m.current.ConfirmedLeaks)+len(m.current.GoroutineClusters))
	all = append(all, m.current.ConfirmedLeaks...)
	all = append(all, m.current.GoroutineClusters...)
	if len(all) == 0 {
		return styleBox.Width(m.width-2).Height(bodyH).Render(i18n.T(m.lang, "tui.live.no_goroutines"))
	}
	cur := min(m.cursor, len(all)-1)
	sel := all[cur]

	listLines := make([]string, len(all))
	for i, c := range all {
		prefix := "      "
		if c.IsConfirmedLeak {
			prefix = "[LEAK]"
		}
		top := "<unknown>"
		if len(c.Stack) > 0 {
			top = c.Stack[0]
		}
		listLines[i] = fmt.Sprintf("%s x%-3d [%-12s %dm] %s", prefix, c.Count, c.State, c.MaxWaitMinutes, top)
	}

	var detail strings.Builder
	if sel.IsConfirmedLeak {
		detail.WriteString(styleHigh.Render(i18n.T(m.lang, "tui.live.confirmed_leak")) + "\n")
	}
	detail.WriteString(fmt.Sprintf("State: %s | Count: %d | Max Wait: %dm\n", sel.State, sel.Count, sel.MaxWaitMinutes))
	if len(sel.SampleIDs) > 0 {
		detail.WriteString(fmt.Sprintf("Sample IDs: %v\n", sel.SampleIDs))
	}
	detail.WriteString("\n" + i18n.T(m.lang, "lbl.stack_trace") + "\n")
	for _, frame := range sel.Stack {
		detail.WriteString("  " + frame + "\n")
	}

	return renderSplitPane(m.width, bodyH, listLines, cur, detail.String())
}

func (m LiveModel) viewLiveHeap(bodyH int) string {
	var out strings.Builder
	if m.current.MemBlocks != nil {
		out.WriteString(styleHeader.Render(i18n.T(m.lang, "sec.runtime_mem_blocks")) + "\n")
		out.WriteString(format.RenderRuntimeArenaBar(m.current.MemBlocks, 32) + "\n")
	}
	if len(m.current.SizeClasses) > 0 {
		out.WriteString(styleHeader.Render(i18n.T(m.lang, "sec.size_classes")) + "\n")
		out.WriteString(format.RenderSizeClassBars(m.current.SizeClasses, 24) + "\n")
	}

	out.WriteString(styleHeader.Render(i18n.T(m.lang, "sec.top_heap_inuse")) + "\n")
	if len(m.current.TopInuseSpace) == 0 {
		out.WriteString(styleMuted.Render("  "+i18n.T(m.lang, "tui.live.no_heap")) + "\n")
	} else {
		baseMap := make(map[string]int64)
		if m.baseline != nil {
			for _, fn := range m.baseline.TopInuseSpace {
				baseMap[fn.Function] = fn.CumBytes
			}
		}

		for i, fn := range m.current.TopInuseSpace[:min(10, len(m.current.TopInuseSpace))] {
			delta := fn.CumBytes - baseMap[fn.Function]
			line := fmt.Sprintf("%-46s flat=%-9s cum=%-9s delta=%+d B",
				truncateLine(fn.Function, 46),
				format.HumanBytes(fn.FlatBytes),
				format.HumanBytes(fn.CumBytes),
				delta,
			)
			if i == m.cursor {
				out.WriteString(styleSelected.Render(line) + "\n")
			} else {
				out.WriteString(line + "\n")
			}
		}
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1).Width(m.width-2).Height(bodyH).Render(out.String())
}

func (m LiveModel) liveHelpBar() string {
	return styleMuted.Render(i18n.T(m.lang, "tui.live.help"))
}
