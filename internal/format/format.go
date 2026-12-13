// Package format renders godori reports in text, JSON (encoding/json/v2), and Markdown.
package format

import (
	"cmp"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/model"
)

// Format represents an output format ("text", "json", or "md").
type Format string

const (
	FormatText Format = "text"
	FormatJSON Format = "json"
	FormatMD   Format = "md"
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
	default:
		return "", fmt.Errorf("unsupported format %q (expected text, json, or md)", s)
	}
}

// WriteJSON writes any report value as indented JSON using encoding/json/v2.
func WriteJSON(w io.Writer, v any) error {
	if err := json.MarshalWrite(w, v, jsontext.WithIndent("  ")); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// WriteScanReport writes a ScanReport in the requested format.
func WriteScanReport(w io.Writer, r *model.ScanReport, f Format) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writeScanMarkdown(w, r)
	default:
		return writeScanText(w, r)
	}
}

// WriteBenchReport writes a BenchReport in the requested format.
func WriteBenchReport(w io.Writer, r *model.BenchReport, f Format) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writeBenchMarkdown(w, r)
	default:
		return writeBenchText(w, r)
	}
}

// WritePprofReport writes a PprofReport in the requested format.
func WritePprofReport(w io.Writer, r *model.PprofReport, f Format) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writePprofMarkdown(w, r)
	default:
		return writePprofText(w, r)
	}
}

// WritePprofDiffReport writes a PprofDiffReport in the requested format.
func WritePprofDiffReport(w io.Writer, r *model.PprofDiffReport, f Format) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, r)
	case FormatMD:
		return writePprofDiffMarkdown(w, r)
	default:
		return writePprofDiffText(w, r)
	}
}

func writeScanText(w io.Writer, r *model.ScanReport) error {
	fmt.Fprintf(w, "godori scan: %s (%s, %s, %dms)\n", r.TargetDir, r.Pattern, r.GoVersion, r.Summary.DurationMS)
	fmt.Fprintf(w, "Packages: %d | Heap Escapes: %d | Padding Savings: %d structs (%d B) | Goroutines: %d | Findings: %d (H:%d M:%d L:%d)\n\n",
		r.Summary.AnalyzedPackages,
		r.Summary.TotalEscapes,
		r.Summary.TotalPaddingStructs,
		r.Summary.TotalSavedBytes,
		r.Summary.TotalGoroutineSpawns,
		r.Summary.TotalFindings,
		r.Summary.FindingsBySeverity["high"],
		r.Summary.FindingsBySeverity["medium"],
		r.Summary.FindingsBySeverity["low"],
	)

	if len(r.Findings) > 0 {
		fmt.Fprintln(w, "=== Static Goroutine & Memory Risks ===")
		for _, f := range r.Findings {
			fmt.Fprintf(w, "  [%-6s] %-32s %s:%d  %s\n", strings.ToUpper(f.Severity), f.RuleID, f.RelFile, f.Line, f.Title)
			fmt.Fprintf(w, "           Fix: %s\n", f.Suggestion)
		}
		fmt.Fprintln(w)
	}

	if len(r.PaddingIssues) > 0 {
		fmt.Fprintln(w, "=== Struct Padding Optimizations ===")
		for i, p := range r.PaddingIssues {
			fmt.Fprintf(w, "  %-28s %s:%d  %dB -> %dB (save %dB / %.1f%%)\n",
				p.StructName, p.RelFile, p.Line, p.CurrentSize, p.OptimalSize, p.SavedBytes, p.SavedPercent)
			if i < 3 && len(p.CurrentBlocks) > 0 {
				fmt.Fprintln(w, "  Current Memory Blocks:")
				fmt.Fprint(w, RenderStructMemoryGrid(p.CurrentBlocks, p.CurrentSize, 8))
				if len(p.OptimalBlocks) > 0 {
					fmt.Fprintln(w, "  Optimal Memory Blocks:")
					fmt.Fprint(w, RenderStructMemoryGrid(p.OptimalBlocks, p.OptimalSize, 8))
				}
			}
		}
		fmt.Fprintln(w)
	}

	if len(r.Escapes) > 0 {
		hotFiles := topEscapeFiles(r.Escapes, 5)
		if len(hotFiles) > 0 {
			fmt.Fprintln(w, "=== Top Escape Hotspot Files ===")
			for _, hf := range hotFiles {
				fmt.Fprintf(w, "  %4d escapes  %s\n", hf.count, hf.file)
			}
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "=== Heap Escapes (showing top %d of %d) ===\n", min(20, len(r.Escapes)), len(r.Escapes))
		for _, e := range r.Escapes[:min(20, len(r.Escapes))] {
			fmt.Fprintf(w, "  %-16s %s:%d:%d  %s\n", "["+e.Category+"]", e.RelFile, e.Line, e.Col, e.Summary)
		}
		fmt.Fprintln(w)
	}

	if len(r.GoroutineSpawns) > 0 {
		fmt.Fprintf(w, "=== Goroutine Spawns (%d) ===\n", len(r.GoroutineSpawns))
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

func writeScanMarkdown(w io.Writer, r *model.ScanReport) error {
	fmt.Fprintf(w, "# godori Scan Report\n\n")
	fmt.Fprintf(w, "- **Target**: `%s` (`%s`)\n", r.TargetDir, r.Pattern)
	fmt.Fprintf(w, "- **Go**: `%s` | **Packages**: %d | **Duration**: %dms\n\n", r.GoVersion, r.Summary.AnalyzedPackages, r.Summary.DurationMS)

	fmt.Fprintln(w, "## Summary")
	fmt.Fprintln(w, "| Metric | Value |")
	fmt.Fprintln(w, "| :--- | ---: |")
	fmt.Fprintf(w, "| Heap Escapes | %d |\n", r.Summary.TotalEscapes)
	fmt.Fprintf(w, "| Struct Padding Opportunities | %d (%d B saveable) |\n", r.Summary.TotalPaddingStructs, r.Summary.TotalSavedBytes)
	fmt.Fprintf(w, "| Goroutine Spawns | %d |\n", r.Summary.TotalGoroutineSpawns)
	fmt.Fprintf(w, "| Risk Findings (High / Med / Low) | %d (%d / %d / %d) |\n\n",
		r.Summary.TotalFindings,
		r.Summary.FindingsBySeverity["high"],
		r.Summary.FindingsBySeverity["medium"],
		r.Summary.FindingsBySeverity["low"],
	)

	if len(r.Findings) > 0 {
		fmt.Fprintln(w, "## Findings")
		fmt.Fprintln(w, "| Severity | Rule | Location | Title | Suggestion |")
		fmt.Fprintln(w, "| :--- | :--- | :--- | :--- | :--- |")
		for _, f := range r.Findings {
			fmt.Fprintf(w, "| %s | `%s` | `%s:%d` | %s | %s |\n",
				strings.ToUpper(f.Severity), f.RuleID, f.RelFile, f.Line, f.Title, f.Suggestion)
		}
		fmt.Fprintln(w)
	}

	if len(r.PaddingIssues) > 0 {
		fmt.Fprintln(w, "## Struct Padding")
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
			fmt.Fprintln(w, "Current:")
			fmt.Fprint(w, RenderStructMemoryGrid(p.CurrentBlocks, p.CurrentSize, 8))
			if len(p.OptimalBlocks) > 0 {
				fmt.Fprintln(w, "Optimal:")
				fmt.Fprint(w, RenderStructMemoryGrid(p.OptimalBlocks, p.OptimalSize, 8))
			}
			fmt.Fprintln(w, "```")
			fmt.Fprintln(w)
		}
	}

	if len(r.Escapes) > 0 {
		hotFiles := topEscapeFiles(r.Escapes, 5)
		if len(hotFiles) > 0 {
			fmt.Fprintln(w, "## Top Escape Hotspot Files")
			fmt.Fprintln(w, "| File | Escapes |")
			fmt.Fprintln(w, "| :--- | ---: |")
			for _, hf := range hotFiles {
				fmt.Fprintf(w, "| `%s` | %d |\n", hf.file, hf.count)
			}
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "## Top Heap Escapes (%d total)\n", len(r.Escapes))
		fmt.Fprintln(w, "| Category | Location | Diagnostic |")
		fmt.Fprintln(w, "| :--- | :--- | :--- |")
		for _, e := range r.Escapes[:min(30, len(r.Escapes))] {
			fmt.Fprintf(w, "| `%s` | `%s:%d:%d` | `%s` |\n", e.Category, e.RelFile, e.Line, e.Col, e.Summary)
		}
		fmt.Fprintln(w)
	}
	return nil
}

func writeBenchText(w io.Writer, r *model.BenchReport) error {
	fmt.Fprintf(w, "godori bench: %s (pattern=%s, bench=%s, %dms)\n\n", r.TargetDir, r.Pattern, r.BenchPattern, r.DurationMS)
	if len(r.Benchmarks) > 0 {
		fmt.Fprintln(w, "=== Benchmarks ===")
		for _, b := range r.Benchmarks {
			fmt.Fprintf(w, "  %-36s %10d iters  %10.1f ns/op  %8d B/op  %6d allocs/op\n",
				b.Name, b.Iterations, b.NsPerOp, b.BytesPerOp, b.AllocsPerOp)
		}
		fmt.Fprintln(w)
	}
	if len(r.SizeClasses) > 0 {
		fmt.Fprintln(w, "=== Heap Object Block Size Classes ===")
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w)
	}
	if len(r.TopAllocSpace) > 0 {
		fmt.Fprintln(w, "=== Top alloc_space (pprof) ===")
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

func writeBenchMarkdown(w io.Writer, r *model.BenchReport) error {
	fmt.Fprintf(w, "# godori Benchmark & Allocation Report\n\n")
	if len(r.Benchmarks) > 0 {
		fmt.Fprintln(w, "## Benchmarks")
		fmt.Fprintln(w, "| Name | Iterations | ns/op | B/op | allocs/op |")
		fmt.Fprintln(w, "| :--- | ---: | ---: | ---: | ---: |")
		for _, b := range r.Benchmarks {
			fmt.Fprintf(w, "| `%s` | %d | %.1f | %d | %d |\n", b.Name, b.Iterations, b.NsPerOp, b.BytesPerOp, b.AllocsPerOp)
		}
		fmt.Fprintln(w)
	}
	if len(r.SizeClasses) > 0 {
		fmt.Fprintln(w, "## Heap Object Block Size Classes")
		fmt.Fprintln(w, "```text")
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w, "```")
		fmt.Fprintln(w)
	}
	if len(r.TopAllocSpace) > 0 {
		fmt.Fprintln(w, "## Top `alloc_space` Functions")
		fmt.Fprintln(w, "| Function | Flat | Cumulative |")
		fmt.Fprintln(w, "| :--- | ---: | ---: |")
		for _, fn := range r.TopAllocSpace {
			fmt.Fprintf(w, "| `%s` | %s | %s |\n", fn.Function, HumanBytes(fn.FlatBytes), HumanBytes(fn.CumBytes))
		}
		fmt.Fprintln(w)
	}
	return nil
}

func writePprofText(w io.Writer, r *model.PprofReport) error {
	fmt.Fprintf(w, "godori pprof: %s\n", r.Source)
	fmt.Fprintf(w, "Goroutines: %d | Heap Inuse: %s | Heap Alloc: %s | goroutineleak supported: %v (confirmed leaks: %d)\n\n",
		r.TotalGoroutines, HumanBytes(r.TotalInuseBytes), HumanBytes(r.TotalAllocBytes), r.LeakProfileSupported, len(r.ConfirmedLeaks))

	if r.OOMRisk != nil {
		writeOOMRiskText(w, r.OOMRisk)
	}

	if len(r.ConfirmedLeaks) > 0 {
		fmt.Fprintln(w, "=== Confirmed Goroutine Leaks (Go 1.27 goroutineleak) ===")
		for _, c := range r.ConfirmedLeaks {
			fmt.Fprintf(w, "  x%d [%s] %s\n", c.Count, c.State, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if len(r.StateCounts) > 0 {
		fmt.Fprintln(w, "=== Goroutine States ===")
		keys := slices.Sorted(maps.Keys(r.StateCounts))
		for _, k := range keys {
			fmt.Fprintf(w, "  %-24s %d\n", k, r.StateCounts[k])
		}
		fmt.Fprintln(w)
	}

	if len(r.GoroutineClusters) > 0 {
		fmt.Fprintf(w, "=== Top Goroutine Clusters (%d groups) ===\n", len(r.GoroutineClusters))
		for _, c := range r.GoroutineClusters[:min(10, len(r.GoroutineClusters))] {
			fmt.Fprintf(w, "  x%-4d [%-14s wait=%dm] %s\n", c.Count, c.State, c.MaxWaitMinutes, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if r.MemBlocks != nil {
		fmt.Fprintln(w, "=== Go Runtime Memory Blocks (MemStats) ===")
		fmt.Fprint(w, RenderRuntimeArenaBar(r.MemBlocks, 36))
		fmt.Fprintln(w)
	}

	if len(r.SizeClasses) > 0 {
		fmt.Fprintln(w, "=== Heap Object Block Size Classes ===")
		fmt.Fprint(w, RenderSizeClassBars(r.SizeClasses, 24))
		fmt.Fprintln(w)
	}

	if len(r.TopInuseSpace) > 0 {
		fmt.Fprintln(w, "=== Top Heap Inuse ===")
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

func writePprofMarkdown(w io.Writer, r *model.PprofReport) error {
	fmt.Fprintf(w, "# godori pprof Report\n\n")
	fmt.Fprintf(w, "- **Source**: `%s`\n", r.Source)
	fmt.Fprintf(w, "- **Goroutines**: %d | **Heap Inuse**: %s | **Heap Alloc**: %s\n", r.TotalGoroutines, HumanBytes(r.TotalInuseBytes), HumanBytes(r.TotalAllocBytes))
	fmt.Fprintf(w, "- **Go `goroutineleak` Supported**: %v (Confirmed Leaks: %d)\n\n", r.LeakProfileSupported, len(r.ConfirmedLeaks))

	if r.OOMRisk != nil {
		writeOOMRiskMarkdown(w, r.OOMRisk)
	}

	if len(r.ConfirmedLeaks) > 0 {
		fmt.Fprintln(w, "## Confirmed Goroutine Leaks")
		for _, c := range r.ConfirmedLeaks {
			fmt.Fprintf(w, "- **x%d** `[%s]` `%s`\n", c.Count, c.State, firstStackFrame(c.Stack))
		}
		fmt.Fprintln(w)
	}

	if len(r.GoroutineClusters) > 0 {
		fmt.Fprintln(w, "## Goroutine Clusters")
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

func writePprofDiffText(w io.Writer, r *model.PprofDiffReport) error {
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

func writePprofDiffMarkdown(w io.Writer, r *model.PprofDiffReport) error {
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
	if risk.GrowthBytesPerSec != 0 {
		growthLine := fmt.Sprintf("  Growth: %s/s", HumanBytes(int64(risk.GrowthBytesPerSec)))
		if risk.EstimatedOOMSeconds > 0 {
			growthLine += fmt.Sprintf(" | Estimated OOM ETA: %s", HumanDurationSeconds(risk.EstimatedOOMSeconds))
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
	if risk.GrowthBytesPerSec != 0 {
		fmt.Fprintf(w, "- **Growth Rate**: %s/s", HumanBytes(int64(risk.GrowthBytesPerSec)))
		if risk.EstimatedOOMSeconds > 0 {
			fmt.Fprintf(w, " | **Estimated OOM ETA**: %s", HumanDurationSeconds(risk.EstimatedOOMSeconds))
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
