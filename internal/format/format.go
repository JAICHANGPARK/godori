// Package format renders godori reports in text, JSON (encoding/json), and Markdown.
package format

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
)

// Format represents an output format ("text", "json", or "md").
type Format string

const (
	FormatText   Format = "text"
	FormatJSON   Format = "json"
	FormatMD     Format = "md"
	FormatSARIF  Format = "sarif"
	FormatGitHub Format = "github"
)

// ParseFormat validates and normalizes a format string.
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "text", "txt":
		return FormatText, nil
	case "json":
		return FormatJSON, nil
	case "md", "markdown":
		return FormatMD, nil
	case "sarif":
		return FormatSARIF, nil
	case "github", "gha", "github-actions":
		return FormatGitHub, nil
	default:
		return "", fmt.Errorf("unsupported format %q (expected text, json, md, sarif, or github)", s)
	}
}

// WriteJSON writes any report value as indented JSON using encoding/json.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// WriteScanReport writes a ScanReport in the requested format (English).
func WriteScanReport(w io.Writer, r *model.ScanReport, f Format) error {
	return WriteScanReportWithLang(w, r, f, i18n.LangEN)
}

// WriteScanReportWithLang writes a ScanReport in the requested format and language.
func WriteScanReportWithLang(w io.Writer, r *model.ScanReport, f Format, lang i18n.Lang) error {
	switch f {
	case FormatJSON:
		if lang != i18n.LangEN && r != nil && len(r.Findings) > 0 {
			cloned := *r
			cloned.Findings = localizeFindings(lang, r.Findings)
			return WriteJSON(w, &cloned)
		}
		return WriteJSON(w, r)
	case FormatMD:
		return writeScanMarkdown(w, r, lang)
	case FormatSARIF:
		return writeScanSARIF(w, r, lang)
	case FormatGitHub:
		return writeScanGitHub(w, r, lang)
	default:
		return writeScanText(w, r, lang)
	}
}

// WriteBenchReport writes a BenchReport in the requested format (English).
func WriteBenchReport(w io.Writer, r *model.BenchReport, f Format) error {
	return WriteBenchReportWithLang(w, r, f, i18n.LangEN)
}

// WriteBenchReportWithLang writes a BenchReport in the requested format and language.
func WriteBenchReportWithLang(w io.Writer, r *model.BenchReport, f Format, lang i18n.Lang) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writeBenchMarkdown(w, r, lang)
	default:
		return writeBenchText(w, r, lang)
	}
}

// WritePprofReport writes a PprofReport in the requested format (English).
func WritePprofReport(w io.Writer, r *model.PprofReport, f Format) error {
	return WritePprofReportWithLang(w, r, f, i18n.LangEN)
}

// WritePprofReportWithLang writes a PprofReport in the requested format and language.
func WritePprofReportWithLang(w io.Writer, r *model.PprofReport, f Format, lang i18n.Lang) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writePprofMarkdown(w, r, lang)
	default:
		return writePprofText(w, r, lang)
	}
}

// WritePprofDiffReport writes a PprofDiffReport in the requested format (English).
func WritePprofDiffReport(w io.Writer, r *model.PprofDiffReport, f Format) error {
	return WritePprofDiffReportWithLang(w, r, f, i18n.LangEN)
}

// WritePprofDiffReportWithLang writes a PprofDiffReport in the requested format and language.
func WritePprofDiffReportWithLang(w io.Writer, r *model.PprofDiffReport, f Format, lang i18n.Lang) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writePprofDiffMarkdown(w, r, lang)
	default:
		return writePprofDiffText(w, r, lang)
	}
}

func localizeFindings(lang i18n.Lang, in []model.Finding) []model.Finding {
	out := slices.Clone(in)
	for i := range out {
		title, msg, sug := i18n.LocalizeFinding(lang, out[i])
		out[i].Title = title
		out[i].Message = msg
		out[i].Suggestion = sug
	}
	return out
}

func writeScanText(w io.Writer, r *model.ScanReport, lang i18n.Lang) error {
	fmt.Fprintf(w, "godori scan: %s (%s, %s, %dms)\n", r.TargetDir, r.Pattern, r.GoVersion, r.Summary.DurationMS)
	fmt.Fprintf(w, "%s: %d | %s: %d | %s: %d (%d B) | %s: %d | %s: %d (H:%d M:%d L:%d)\n\n",
		i18n.T(lang, "kpi.packages"), r.Summary.AnalyzedPackages,
		i18n.T(lang, "kpi.escapes"), r.Summary.TotalEscapes,
		i18n.T(lang, "kpi.padding"), r.Summary.TotalPaddingStructs, r.Summary.TotalSavedBytes,
		i18n.T(lang, "kpi.goroutines"), r.Summary.TotalGoroutineSpawns,
		i18n.T(lang, "kpi.risks"), r.Summary.TotalFindings,
		r.Summary.FindingsBySeverity["high"],
		r.Summary.FindingsBySeverity["medium"],
		r.Summary.FindingsBySeverity["low"],
	)

	if len(r.Findings) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.static_risks"))
		for _, f := range r.Findings {
			title, _, sug := i18n.LocalizeFinding(lang, f)
			fmt.Fprintf(w, "  [%-6s] %-32s %s:%d  %s\n", strings.ToUpper(f.Severity), f.RuleID, f.RelFile, f.Line, title)
			fmt.Fprintf(w, "           %s: %s\n", i18n.T(lang, "lbl.fix"), sug)
		}
		fmt.Fprintln(w)
	}

	if len(r.PaddingIssues) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.struct_padding"))
		for i, p := range r.PaddingIssues {
			fmt.Fprintf(w, "  %-28s %s:%d  %dB -> %dB (-%dB / %.1f%%)\n",
				p.StructName, p.RelFile, p.Line, p.CurrentSize, p.OptimalSize, p.SavedBytes, p.SavedPercent)
			if i < 3 && len(p.CurrentBlocks) > 0 {
				fmt.Fprintln(w, "  "+i18n.T(lang, "lbl.current_blocks"))
				fmt.Fprint(w, RenderStructMemoryGrid(p.CurrentBlocks, p.CurrentSize, 8))
				if len(p.OptimalBlocks) > 0 {
					fmt.Fprintln(w, "  "+i18n.T(lang, "lbl.optimal_blocks"))
					fmt.Fprint(w, RenderStructMemoryGrid(p.OptimalBlocks, p.OptimalSize, 8))
				}
			}
		}
		fmt.Fprintln(w)
	}

	if len(r.Escapes) > 0 {
		hotFiles := topEscapeFiles(r.Escapes, 5)
		if len(hotFiles) > 0 {
			fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.top_escape_files"))
			for _, hf := range hotFiles {
				fmt.Fprintf(w, "  %4d  %s\n", hf.count, hf.file)
			}
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "=== %s (%d / %d) ===\n", i18n.T(lang, "sec.heap_escapes"), min(20, len(r.Escapes)), len(r.Escapes))
		for _, e := range r.Escapes[:min(20, len(r.Escapes))] {
			fmt.Fprintf(w, "  %-16s %s:%d:%d  %s\n", "["+e.Category+"]", e.RelFile, e.Line, e.Col, e.Summary)
		}
		fmt.Fprintln(w)
	}

	if len(r.GoroutineSpawns) > 0 {
		fmt.Fprintf(w, "=== %s (%d) ===\n", i18n.T(lang, "sec.goroutine_spawns"), len(r.GoroutineSpawns))
		for _, g := range r.GoroutineSpawns {
			fmt.Fprintf(w, "  %s:%d  %s -> go %s  (inLoop=%v ctx=%v wg=%v limiter=%v)\n",
				g.RelFile, g.Line, g.Caller, g.Target, g.InLoop, g.HasContext, g.HasWaitGroup, g.HasLimiter)
		}
		fmt.Fprintln(w)
	}

	for _, errMsg := range r.Errors {
		fmt.Fprintf(w, "WARN: %s\n", errMsg)
	}
	return nil
}

func writeScanMarkdown(w io.Writer, r *model.ScanReport, lang i18n.Lang) error {
	fmt.Fprintf(w, "# godori Scan Report\n\n")
	fmt.Fprintf(w, "- **Target**: `%s` (`%s`)\n", r.TargetDir, r.Pattern)
	fmt.Fprintf(w, "- **Go**: `%s` | **%s**: %d | **%s**: %dms\n\n", r.GoVersion, i18n.T(lang, "kpi.packages"), r.Summary.AnalyzedPackages, i18n.T(lang, "kpi.scan"), r.Summary.DurationMS)

	fmt.Fprintln(w, "## Summary")
	fmt.Fprintln(w, "| Metric | Value |")
	fmt.Fprintln(w, "| :--- | ---: |")
	fmt.Fprintf(w, "| %s | %d |\n", i18n.T(lang, "kpi.escapes"), r.Summary.TotalEscapes)
	fmt.Fprintf(w, "| %s | %d (%d B) |\n", i18n.T(lang, "kpi.padding"), r.Summary.TotalPaddingStructs, r.Summary.TotalSavedBytes)
	fmt.Fprintf(w, "| %s | %d |\n", i18n.T(lang, "kpi.goroutines"), r.Summary.TotalGoroutineSpawns)
	fmt.Fprintf(w, "| %s (H / M / L) | %d (%d / %d / %d) |\n\n",
		i18n.T(lang, "kpi.risks"),
		r.Summary.TotalFindings,
		r.Summary.FindingsBySeverity["high"],
		r.Summary.FindingsBySeverity["medium"],
		r.Summary.FindingsBySeverity["low"],
	)

	if len(r.Findings) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.static_risks"))
		fmt.Fprintln(w, "| Severity | Rule | Location | Title | Suggestion |")
		fmt.Fprintln(w, "| :--- | :--- | :--- | :--- | :--- |")
		for _, f := range r.Findings {
			title, _, sug := i18n.LocalizeFinding(lang, f)
			fmt.Fprintf(w, "| %s | `%s` | `%s:%d` | %s | %s |\n",
				strings.ToUpper(f.Severity), f.RuleID, f.RelFile, f.Line, title, sug)
		}
		fmt.Fprintln(w)
	}

	if len(r.PaddingIssues) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.struct_padding"))
		fmt.Fprintln(w, "| Struct | Location | Current | Optimal | Saved |")
		fmt.Fprintln(w, "| :--- | :--- | ---: | ---: | ---: |")
		for _, p := range r.PaddingIssues {
			fmt.Fprintf(w, "| `%s` | `%s:%d` | %d B | %d B | %d B (%.1f%%) |\n",
				p.StructName, p.RelFile, p.Line, p.CurrentSize, p.OptimalSize, p.SavedBytes, p.SavedPercent)
		}
		fmt.Fprintln(w)
		for i, p := range r.PaddingIssues {
			if i >= 3 || len(p.CurrentBlocks) == 0 {
				break
			}
			fmt.Fprintf(w, "### `%s` Memory Blocks (%d B -> %d B)\n\n```text\n", p.StructName, p.CurrentSize, p.OptimalSize)
			fmt.Fprintln(w, i18n.T(lang, "lbl.current_blocks"))
			fmt.Fprint(w, RenderStructMemoryGrid(p.CurrentBlocks, p.CurrentSize, 8))
			if len(p.OptimalBlocks) > 0 {
				fmt.Fprintln(w, i18n.T(lang, "lbl.optimal_blocks"))
				fmt.Fprint(w, RenderStructMemoryGrid(p.OptimalBlocks, p.OptimalSize, 8))
			}
			fmt.Fprintln(w, "```")
			fmt.Fprintln(w)
		}
	}

	if len(r.Escapes) > 0 {
		hotFiles := topEscapeFiles(r.Escapes, 5)
		if len(hotFiles) > 0 {
			fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.top_escape_files"))
			fmt.Fprintln(w, "| File | Escapes |")
			fmt.Fprintln(w, "| :--- | ---: |")
			for _, hf := range hotFiles {
				fmt.Fprintf(w, "| `%s` | %d |\n", hf.file, hf.count)
			}
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "## %s (%d)\n", i18n.T(lang, "sec.heap_escapes"), len(r.Escapes))
		fmt.Fprintln(w, "| Category | Location | Diagnostic |")
		fmt.Fprintln(w, "| :--- | :--- | :--- |")
		for _, e := range r.Escapes[:min(30, len(r.Escapes))] {
			fmt.Fprintf(w, "| `%s` | `%s:%d:%d` | `%s` |\n", e.Category, e.RelFile, e.Line, e.Col, e.Summary)
		}
		fmt.Fprintln(w)
	}
	return nil
}

func writeBenchText(w io.Writer, r *model.BenchReport, lang i18n.Lang) error {
	fmt.Fprintf(w, "godori bench: %s (pattern=%s, bench=%s, %dms)\n\n", r.TargetDir, r.Pattern, r.BenchPattern, r.DurationMS)
	if len(r.Benchmarks) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.benchmarks"))
		for _, b := range r.Benchmarks {
			fmt.Fprintf(w, "  %-36s %10d iters  %10.1f ns/op  %8d B/op  %6d allocs/op\n",
				b.Name, b.Iterations, b.NsPerOp, b.BytesPerOp, b.AllocsPerOp)
		}
		fmt.Fprintln(w)
	}
	if len(r.SizeClasses) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.size_classes"))
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w)
	}
	if len(r.TopAllocSpace) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.top_alloc_space"))
		for _, fn := range r.TopAllocSpace {
			fmt.Fprintf(w, "  %-48s flat=%s  cum=%s\n", fn.Function, HumanBytes(fn.FlatBytes), HumanBytes(fn.CumBytes))
		}
		fmt.Fprintln(w)
	}
	for _, errMsg := range r.Errors {
		fmt.Fprintf(w, "WARN: %s\n", errMsg)
	}
	return nil
}

func writeBenchMarkdown(w io.Writer, r *model.BenchReport, lang i18n.Lang) error {
	fmt.Fprintf(w, "# godori Benchmark & Allocation Report\n\n")
	if len(r.Benchmarks) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.benchmarks"))
		fmt.Fprintln(w, "| Name | Iterations | ns/op | B/op | allocs/op |")
		fmt.Fprintln(w, "| :--- | ---: | ---: | ---: | ---: |")
		for _, b := range r.Benchmarks {
			fmt.Fprintf(w, "| `%s` | %d | %.1f | %d | %d |\n", b.Name, b.Iterations, b.NsPerOp, b.BytesPerOp, b.AllocsPerOp)
		}
		fmt.Fprintln(w)
	}
	if len(r.SizeClasses) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.size_classes"))
		fmt.Fprintln(w, "```text")
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w, "```")
		fmt.Fprintln(w)
	}
	if len(r.TopAllocSpace) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.top_alloc_space"))
		fmt.Fprintln(w, "| Function | Flat | Cumulative |")
		fmt.Fprintln(w, "| :--- | ---: | ---: |")
		for _, fn := range r.TopAllocSpace {
			fmt.Fprintf(w, "| `%s` | %s | %s |\n", fn.Function, HumanBytes(fn.FlatBytes), HumanBytes(fn.CumBytes))
		}
		fmt.Fprintln(w)
	}
	return nil
}

func writePprofText(w io.Writer, r *model.PprofReport, lang i18n.Lang) error {
	fmt.Fprintf(w, "godori pprof: %s\n", r.Source)
	fmt.Fprintf(w, "%s: %d | Heap Inuse: %s | Heap Alloc: %s | goroutineleak supported: %v (confirmed leaks: %d)\n\n",
		i18n.T(lang, "kpi.goroutines"), r.TotalGoroutines, HumanBytes(r.TotalInuseBytes), HumanBytes(r.TotalAllocBytes), r.LeakProfileSupported, len(r.ConfirmedLeaks))

	if r.OOMRisk != nil {
		writeOOMRiskText(w, r.OOMRisk)
	}

	if len(r.ConfirmedLeaks) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.confirmed_leaks"))
		for _, c := range r.ConfirmedLeaks {
			fmt.Fprintf(w, "  x%d [%s] %s\n", c.Count, c.State, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if len(r.StateCounts) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.goroutine_states"))
		keys := sortedMapKeys(r.StateCounts)
		for _, k := range keys {
			fmt.Fprintf(w, "  %-24s %d\n", k, r.StateCounts[k])
		}
		fmt.Fprintln(w)
	}

	if len(r.GoroutineClusters) > 0 {
		fmt.Fprintf(w, "=== %s (%d) ===\n", i18n.T(lang, "sec.goroutine_clusters"), len(r.GoroutineClusters))
		for _, c := range r.GoroutineClusters[:min(10, len(r.GoroutineClusters))] {
			fmt.Fprintf(w, "  x%-4d [%-14s wait=%dm] %s\n", c.Count, c.State, c.MaxWaitMinutes, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if r.MemBlocks != nil {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.runtime_mem_blocks"))
		fmt.Fprint(w, RenderRuntimeArenaBar(r.MemBlocks, 36))
		fmt.Fprintln(w)
	}

	if len(r.SizeClasses) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.size_classes"))
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w)
	}

	if len(r.TopInuseSpace) > 0 {
		fmt.Fprintf(w, "=== %s ===\n", i18n.T(lang, "sec.top_heap_inuse"))
		for _, fn := range r.TopInuseSpace[:min(10, len(r.TopInuseSpace))] {
			fmt.Fprintf(w, "  %-48s flat=%s  cum=%s\n", fn.Function, HumanBytes(fn.FlatBytes), HumanBytes(fn.CumBytes))
		}
		fmt.Fprintln(w)
	}

	for _, errMsg := range r.Errors {
		fmt.Fprintf(w, "WARN: %s\n", errMsg)
	}
	return nil
}

func writePprofMarkdown(w io.Writer, r *model.PprofReport, lang i18n.Lang) error {
	fmt.Fprintf(w, "# godori pprof Report\n\n")
	fmt.Fprintf(w, "- **Source**: `%s`\n", r.Source)
	fmt.Fprintf(w, "- **%s**: %d | **Heap Inuse**: %s | **Heap Alloc**: %s\n", i18n.T(lang, "kpi.goroutines"), r.TotalGoroutines, HumanBytes(r.TotalInuseBytes), HumanBytes(r.TotalAllocBytes))
	fmt.Fprintf(w, "- **Go `goroutineleak` Supported**: %v (Confirmed Leaks: %d)\n\n", r.LeakProfileSupported, len(r.ConfirmedLeaks))

	if r.OOMRisk != nil {
		writeOOMRiskMarkdown(w, r.OOMRisk)
	}

	if len(r.ConfirmedLeaks) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.confirmed_leaks"))
		for _, c := range r.ConfirmedLeaks {
			fmt.Fprintf(w, "- **x%d** `[%s]` `%s`\n", c.Count, c.State, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if len(r.GoroutineClusters) > 0 {
		fmt.Fprintf(w, "## %s\n", i18n.T(lang, "sec.goroutine_clusters"))
		fmt.Fprintln(w, "| Count | State | Max Wait (m) | Top Frame |")
		fmt.Fprintln(w, "| ---: | :--- | ---: | :--- |")
		for _, c := range r.GoroutineClusters[:min(15, len(r.GoroutineClusters))] {
			fmt.Fprintf(w, "| %d | `%s` | %d | `%s` |\n", c.Count, c.State, c.MaxWaitMinutes, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if r.MemBlocks != nil {
		fmt.Fprintln(w, "## Go Runtime Memory Blocks (MemStats)")
		fmt.Fprintln(w, "```text")
		fmt.Fprint(w, RenderRuntimeArenaBar(r.MemBlocks, 36))
		fmt.Fprintln(w, "```")
		fmt.Fprintln(w)
	}

	if len(r.SizeClasses) > 0 {
		fmt.Fprintln(w, "## Heap Object Block Size Classes")
		fmt.Fprintln(w, "```text")
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w, "```")
		fmt.Fprintln(w)
	}

	if len(r.TopInuseSpace) > 0 {
		fmt.Fprintln(w, "## Top Heap Inuse")
		fmt.Fprintln(w, "| Function | Flat | Cumulative |")
		fmt.Fprintln(w, "| :--- | ---: | ---: |")
		for _, fn := range r.TopInuseSpace[:min(15, len(r.TopInuseSpace))] {
			fmt.Fprintf(w, "| `%s` | %s | %s |\n", fn.Function, HumanBytes(fn.FlatBytes), HumanBytes(fn.CumBytes))
		}
		fmt.Fprintln(w)
	}
	return nil
}

func writePprofDiffText(w io.Writer, r *model.PprofDiffReport, _ i18n.Lang) error {
	fmt.Fprintf(w, "godori pprof diff: %s (interval=%.1fs)\n", r.Source, r.IntervalSeconds)
	fmt.Fprintf(w, "Goroutine Delta: %+d (now %d) | Heap Inuse Delta: %+d B (now %s)\n\n",
		r.TotalGoroutineDelta, r.After.TotalGoroutines, r.TotalInuseBytesDelta, HumanBytes(r.After.TotalInuseBytes))
	if r.After.LeakProfileSupported {
		fmt.Fprintf(w, "Confirmed goroutineleak groups: %d\n\n", len(r.After.ConfirmedLeaks))
	}
	if r.OOMRisk != nil {
		writeOOMRiskText(w, r.OOMRisk)
	}
	if len(r.GrowingGoroutines) > 0 {
		fmt.Fprintln(w, "=== Goroutine Changes ===")
		for _, g := range r.GrowingGoroutines[:min(10, len(r.GrowingGoroutines))] {
			fmt.Fprintf(w, "  %+d (%d -> %d) [%s] %s\n", g.DeltaCount, g.BeforeCount, g.AfterCount, g.State, firstStackFrame(g.Stack))
		}
		fmt.Fprintln(w)
	}
	if len(r.GrowingHeap) > 0 {
		fmt.Fprintln(w, "=== Heap Inuse Changes ===")
		for _, h := range r.GrowingHeap[:min(10, len(r.GrowingHeap))] {
			fmt.Fprintf(w, "  %+d B  %-48s (%s -> %s)\n", h.DeltaBytes, h.Function, HumanBytes(h.BeforeBytes), HumanBytes(h.AfterBytes))
		}
		fmt.Fprintln(w)
	}
	return nil
}

func writePprofDiffMarkdown(w io.Writer, r *model.PprofDiffReport, _ i18n.Lang) error {
	fmt.Fprintf(w, "# godori pprof Diff Report\n\n")
	fmt.Fprintf(w, "- **Source**: `%s` (interval: %.1fs)\n", r.Source, r.IntervalSeconds)
	fmt.Fprintf(w, "- **Goroutine Delta**: %+d (now %d)\n", r.TotalGoroutineDelta, r.After.TotalGoroutines)
	fmt.Fprintf(w, "- **Heap Inuse Delta**: %+d B (now %s)\n\n", r.TotalInuseBytesDelta, HumanBytes(r.After.TotalInuseBytes))
	if r.OOMRisk != nil {
		writeOOMRiskMarkdown(w, r.OOMRisk)
	}
	if len(r.GrowingGoroutines) > 0 {
		fmt.Fprintln(w, "## Goroutine Deltas")
		fmt.Fprintln(w, "| Delta | Before -> After | State | Top Frame |")
		fmt.Fprintln(w, "| ---: | :---: | :--- | :--- |")
		for _, g := range r.GrowingGoroutines[:min(10, len(r.GrowingGoroutines))] {
			fmt.Fprintf(w, "| %+d | %d -> %d | `%s` | `%s` |\n", g.DeltaCount, g.BeforeCount, g.AfterCount, g.State, firstStackFrame(g.Stack))
		}
		fmt.Fprintln(w)
	}
	if len(r.GrowingHeap) > 0 {
		fmt.Fprintln(w, "## Heap Inuse Deltas")
		fmt.Fprintln(w, "| Delta | Function | Before | After |")
		fmt.Fprintln(w, "| ---: | :--- | ---: | ---: |")
		for _, h := range r.GrowingHeap[:min(10, len(r.GrowingHeap))] {
			fmt.Fprintf(w, "| %+d B | `%s` | %s | %s |\n", h.DeltaBytes, h.Function, HumanBytes(h.BeforeBytes), HumanBytes(h.AfterBytes))
		}
		fmt.Fprintln(w)
	}
	return nil
}

// HumanBytes formats byte counts cleanly for CLI and TUI display.
func HumanBytes(b int64) string {
	neg := b < 0
	if neg {
		b = -b
	}
	var s string
	switch {
	case b >= 1024*1024*1024:
		s = fmt.Sprintf("%.2f GB", float64(b)/(1024*1024*1024))
	case b >= 1024*1024:
		s = fmt.Sprintf("%.2f MB", float64(b)/(1024*1024))
	case b >= 1024:
		s = fmt.Sprintf("%.1f KB", float64(b)/1024)
	default:
		s = fmt.Sprintf("%d B", b)
	}
	if neg {
		return "-" + s
	}
	return cmp.Or(s, "0 B")
}

// HumanDurationSeconds formats a duration in seconds into a readable string (e.g. "4m12s").
func HumanDurationSeconds(sec float64) string {
	if sec <= 0 {
		return "0s"
	}
	total := int64(sec + 0.5)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm%ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

func writeOOMRiskText(w io.Writer, risk *model.OOMRiskAssessment) {
	if risk == nil {
		return
	}
	fmt.Fprintln(w, "=== OOM Risk Assessment ===")
	line := fmt.Sprintf("  Level: %-8s | Usage: %s", strings.ToUpper(risk.Level), HumanBytes(risk.CurrentUsageBytes))
	if risk.MemoryLimitBytes > 0 {
		line += fmt.Sprintf(" / %s (%.1f%%)", HumanBytes(risk.MemoryLimitBytes), risk.UsagePercent)
	}
	if risk.GCCPUFraction > 0 {
		line += fmt.Sprintf(" | GC CPU: %.2f%%", risk.GCCPUFraction*100)
	}
	fmt.Fprintln(w, line)
	if risk.GrowthBytesPerSec != 0 || risk.SampleCount > 2 {
		growthLine := fmt.Sprintf("  Growth: %s/s", HumanBytes(int64(risk.GrowthBytesPerSec)))
		if risk.EstimatedOOMSeconds > 0 {
			growthLine += fmt.Sprintf(" | Estimated OOM ETA: %s", HumanDurationSeconds(risk.EstimatedOOMSeconds))
		}
		if risk.SampleCount > 2 {
			growthLine += fmt.Sprintf(" | Samples: %d | Monotonic: %v | Confidence: %s",
				risk.SampleCount, risk.MonotonicGrowth, cmp.Or(risk.TrendConfidence, "low"))
		}
		fmt.Fprintln(w, growthLine)
	}
	for _, reason := range risk.Reasons {
		fmt.Fprintf(w, "  - %s\n", reason)
	}
	fmt.Fprintln(w)
}

func writeOOMRiskMarkdown(w io.Writer, risk *model.OOMRiskAssessment) {
	if risk == nil {
		return
	}
	fmt.Fprintln(w, "## OOM Risk Assessment")
	fmt.Fprintf(w, "- **Level**: `%s` | **Usage**: %s", strings.ToUpper(risk.Level), HumanBytes(risk.CurrentUsageBytes))
	if risk.MemoryLimitBytes > 0 {
		fmt.Fprintf(w, " / %s (%.1f%%)", HumanBytes(risk.MemoryLimitBytes), risk.UsagePercent)
	}
	if risk.GCCPUFraction > 0 {
		fmt.Fprintf(w, " | **GC CPU**: %.2f%%", risk.GCCPUFraction*100)
	}
	fmt.Fprintln(w)
	if risk.GrowthBytesPerSec != 0 || risk.SampleCount > 2 {
		fmt.Fprintf(w, "- **Growth Rate**: %s/s", HumanBytes(int64(risk.GrowthBytesPerSec)))
		if risk.EstimatedOOMSeconds > 0 {
			fmt.Fprintf(w, " | **Estimated OOM ETA**: %s", HumanDurationSeconds(risk.EstimatedOOMSeconds))
		}
		if risk.SampleCount > 2 {
			fmt.Fprintf(w, " | **Samples**: %d | **Monotonic**: %v | **Confidence**: `%s`",
				risk.SampleCount, risk.MonotonicGrowth, cmp.Or(risk.TrendConfidence, "low"))
		}
		fmt.Fprintln(w)
	}
	for _, reason := range risk.Reasons {
		fmt.Fprintf(w, "- %s\n", reason)
	}
	fmt.Fprintln(w)
}

func firstStackFrame(stack []string) string {
	if len(stack) == 0 {
		return "<unknown>"
	}
	return stack[0]
}

type fileEscapeCount struct {
	file  string
	count int
}

func topEscapeFiles(escapes []model.EscapeItem, limit int) []fileEscapeCount {
	counts := make(map[string]int)
	for _, e := range escapes {
		counts[e.RelFile]++
	}
	list := make([]fileEscapeCount, 0, len(counts))
	for file, cnt := range counts {
		list = append(list, fileEscapeCount{file: file, count: cnt})
	}
	slices.SortFunc(list, func(a, b fileEscapeCount) int {
		if c := cmp.Compare(b.count, a.count); c != 0 {
			return c
		}
		return cmp.Compare(a.file, b.file)
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list
}

func sortedMapKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func writeScanGitHub(w io.Writer, r *model.ScanReport, lang i18n.Lang) error {
	if r == nil {
		return nil
	}
	findings := localizeFindings(lang, r.Findings)
	for _, f := range findings {
		level := "notice"
		switch f.Severity {
		case "high":
			level = "error"
		case "medium":
			level = "warning"
		}
		file := f.RelFile
		if file == "" {
			file = f.File
		}
		line := f.Line
		if line <= 0 {
			line = 1
		}
		title := fmt.Sprintf("[%s] %s", f.RuleID, f.Title)
		msg := f.Message
		if f.Suggestion != "" {
			msg += " Fix: " + f.Suggestion
		}
		_, err := fmt.Fprintf(w, "::%s file=%s,line=%d,title=%s::%s\n",
			level,
			escapeGHAProperty(file),
			line,
			escapeGHAProperty(title),
			escapeGHAData(msg),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func escapeGHAData(s string) string {
	r := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	return r.Replace(s)
}

func escapeGHAProperty(s string) string {
	r := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	return r.Replace(s)
}
