package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/format"
	"github.com/JAICHANGPARK/godori/internal/guidelines"
	"github.com/JAICHANGPARK/godori/internal/i18n"
	"github.com/JAICHANGPARK/godori/internal/model"
	"golang.org/x/tools/go/packages"
)

const appVersion = "0.1.0"

type exitError struct {
	code int
	msg  string
}

func (e *exitError) Error() string {
	return e.msg
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	sub := os.Args[1]
	args := os.Args[2:]

	var err error
	switch sub {
	case "scan":
		err = cmdScan(ctx, args)
	case "escape":
		err = cmdEscape(ctx, args)
	case "padding":
		err = cmdPadding(ctx, args)
	case "goroutines":
		err = cmdGoroutines(ctx, args)
	case "bench":
		err = cmdBench(ctx, args)
	case "pprof":
		err = cmdPprof(ctx, args)
	case "tui":
		err = cmdTUI(ctx, args)
	case "list":
		err = cmdList(ctx, args)
	case "explain":
		err = cmdExplain(ctx, args)
	case "version", "-v", "--version":
		fmt.Printf("godori v%s (%s %s/%s)\n", appVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", sub)
		printUsage()
		os.Exit(2)
	}

	if err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			fmt.Fprintf(os.Stderr, "gate failed: %s\n", ee.msg)
			os.Exit(ee.code)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`godori - Go Memory & Goroutine Analyzer (CLI + TUI)

Usage:
  godori <command> [flags] [target]

Commands:
  scan [dir]        Run full static analysis (escape + padding + goroutine/memory risks)
  escape [dir]      Run compiler escape analysis (-gcflags=-m=2)
  padding [dir]     Analyze struct field padding & memory savings
  goroutines [dir]  Map goroutine spawns & detect static concurrency/leak risks
  bench [dir]       Run benchmarks with -benchmem and -memprofile pprof analysis
  pprof [url]       Analyze live pprof endpoint (or offline --heap / --goroutine files)
  tui [dir]         Launch interactive TUI (or --pprof <url> for live monitor)
  list              List Go-version-aware OOM & leak prevention guidelines
  explain <id...>   Explain specific OOM & leak guidelines with Avoid/Prefer examples
  version           Print godori and Go toolchain version

Examples:
  godori scan ./examples/leaky-app
  godori scan ./examples/leaky-app --format json
  godori scan ./examples/clean-service --fail-on high
  godori list --file-path ./examples/http-api-service/internal/handler/handler.go
  godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT
  godori bench ./examples/leaky-app --bench .
  godori pprof http://localhost:6060 --diff 3s --gc --mem-limit 512MiB --fail-on-leak
  godori tui ./examples/leaky-app
  godori tui --pprof http://localhost:6060 --mem-limit 512MiB
`)
}

func cmdScan(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	tests := fs.Bool("tests", false, "include test files in static AST/type analysis")
	fast := fs.Bool("fast", false, "skip compiler escape build for ultra-fast AST/padding scan")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	failOn := fs.String("fail-on", "", "exit code 3 if findings meet severity threshold: high, medium, low")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	if err := validateFailOn(*failOn); err != nil {
		return err
	}
	dir := argOrDot(fs.Args())
	report, err := analyzer.Scan(ctx, analyzer.ScanOptions{
		TargetDir:    dir,
		Pattern:      *pattern,
		IncludeTests: *tests,
		Fast:         *fast,
	})
	if err != nil {
		return err
	}
	if err := writeToOutput(*outFile, func(w io.Writer) error {
		return format.WriteScanReportWithLang(w, report, f, lang)
	}); err != nil {
		return err
	}
	return checkFindingsGate(report.Findings, *failOn)
}

func cmdEscape(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("escape", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	dir := argOrDot(fs.Args())
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	start := time.Now()
	items, errs := analyzer.AnalyzeEscapes(ctx, absDir, *pattern, analyzer.NewSnippetReader())
	byCat := make(map[string]int)
	for _, it := range items {
		byCat[it.Category]++
	}
	rep := &model.ScanReport{
		TargetDir: absDir,
		Pattern:   *pattern,
		GoVersion: runtime.Version(),
		Timestamp: time.Now(),
		Escapes:   items,
		Errors:    errs,
		Summary: model.ScanSummary{
			TotalEscapes:       len(items),
			EscapesByCategory:  byCat,
			FindingsBySeverity: map[string]int{"high": 0, "medium": 0, "low": 0},
			DurationMS:         time.Since(start).Milliseconds(),
		},
	}
	return writeToOutput(*outFile, func(w io.Writer) error {
		return format.WriteScanReportWithLang(w, rep, f, lang)
	})
}

func cmdPadding(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("padding", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	dir := argOrDot(fs.Args())
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	start := time.Now()
	pkgs, err := loadPackages(ctx, absDir, *pattern)
	if err != nil {
		return err
	}
	allLayouts, issues := analyzer.AnalyzeStructLayouts(pkgs, absDir, analyzer.NewSnippetReader())
	var saved int64
	for _, p := range issues {
		saved += p.SavedBytes
	}
	rep := &model.ScanReport{
		TargetDir:     absDir,
		Pattern:       *pattern,
		GoVersion:     runtime.Version(),
		Timestamp:     time.Now(),
		PaddingIssues: issues,
		StructLayouts: allLayouts,
		Summary: model.ScanSummary{
			TotalPaddingStructs: len(issues),
			TotalSavedBytes:     saved,
			EscapesByCategory:   map[string]int{},
			FindingsBySeverity:  map[string]int{"high": 0, "medium": 0, "low": 0},
			AnalyzedPackages:    len(pkgs),
			DurationMS:          time.Since(start).Milliseconds(),
		},
	}
	return writeToOutput(*outFile, func(w io.Writer) error {
		return format.WriteScanReportWithLang(w, rep, f, lang)
	})
}

func cmdGoroutines(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("goroutines", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	failOn := fs.String("fail-on", "", "exit code 3 if findings meet severity threshold: high, medium, low")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	if err := validateFailOn(*failOn); err != nil {
		return err
	}
	dir := argOrDot(fs.Args())
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	start := time.Now()
	pkgs, err := loadPackages(ctx, absDir, *pattern)
	if err != nil {
		return err
	}
	spawns, findings := analyzer.AnalyzeStatic(pkgs, absDir, analyzer.NewSnippetReader())
	sevCounts := map[string]int{"high": 0, "medium": 0, "low": 0}
	for _, fd := range findings {
		sevCounts[fd.Severity]++
	}
	rep := &model.ScanReport{
		TargetDir:       absDir,
		Pattern:         *pattern,
		GoVersion:       runtime.Version(),
		Timestamp:       time.Now(),
		GoroutineSpawns: spawns,
		Findings:        findings,
		Summary: model.ScanSummary{
			TotalGoroutineSpawns: len(spawns),
			TotalFindings:        len(findings),
			FindingsBySeverity:   sevCounts,
			EscapesByCategory:    map[string]int{},
			AnalyzedPackages:     len(pkgs),
			DurationMS:           time.Since(start).Milliseconds(),
		},
	}
	if err := writeToOutput(*outFile, func(w io.Writer) error {
		return format.WriteScanReportWithLang(w, rep, f, lang)
	}); err != nil {
		return err
	}
	return checkFindingsGate(findings, *failOn)
}

func cmdBench(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	benchPat := fs.String("bench", ".", "benchmark regex passed to -bench")
	benchTime := fs.String("benchtime", "300ms", "benchmark duration passed to -benchtime")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	dir := argOrDot(fs.Args())
	rep, err := analyzer.RunBench(ctx, analyzer.BenchOptions{
		TargetDir:    dir,
		Pattern:      *pattern,
		BenchPattern: *benchPat,
		BenchTime:    *benchTime,
	})
	if err != nil {
		return err
	}
	return writeToOutput(*outFile, func(w io.Writer) error {
		return format.WriteBenchReportWithLang(w, rep, f, lang)
	})
}

func cmdPprof(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("pprof", flag.ContinueOnError)
	heapFile := fs.String("heap", "", "path to offline heap.pprof file")
	goroutineFile := fs.String("goroutine", "", "path to offline goroutine (?debug=2) dump file")
	diffDur := fs.Duration("diff", 0, "optional interval for live snapshot diff (e.g. 3s)")
	memLimitStr := fs.String("mem-limit", "", "memory limit for OOM risk assessment (e.g. 512MiB, 1GiB)")
	forceGC := fs.Bool("gc", false, "force GC (?gc=1) before capturing live heap profiles")
	failOnLeak := fs.Bool("fail-on-leak", false, "exit code 3 on confirmed goroutineleak, critical OOM risk, or simultaneous heap+goroutine growth")
	maxGoroutines := fs.Int("max-goroutines", 0, "exit code 3 if total goroutines exceed this threshold")
	maxHeapMB := fs.Int64("max-heap-mb", 0, "exit code 3 if live heap usage exceeds this threshold in MiB")
	outFmt := fs.String("format", "text", "output format: text, json, md")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	langStr := fs.String("lang", "", "output language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	f, err := format.ParseFormat(*outFmt)
	if err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	memLimitBytes, err := analyzer.ParseByteSize(*memLimitStr)
	if err != nil {
		return err
	}
	opts := analyzer.PprofOptions{
		ForceGC:       *forceGC,
		MemLimitBytes: memLimitBytes,
	}

	if *heapFile != "" || *goroutineFile != "" {
		rep, err := analyzer.AnalyzeOfflinePprof(*heapFile, *goroutineFile)
		if err != nil {
			return err
		}
		rep.OOMRisk = analyzer.EvaluateOOMRisk(rep, memLimitBytes)
		if err := writeToOutput(*outFile, func(w io.Writer) error {
			return format.WritePprofReportWithLang(w, rep, f, lang)
		}); err != nil {
			return err
		}
		return checkPprofGate(rep, *failOnLeak, *maxGoroutines, *maxHeapMB)
	}

	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("provide a pprof URL (e.g. http://localhost:6060) or --heap / --goroutine file")
	}
	url := rest[0]
	if *diffDur > 0 {
		diffRep, err := analyzer.DiffLivePprofWithOptions(ctx, url, *diffDur, opts)
		if err != nil {
			return err
		}
		if err := writeToOutput(*outFile, func(w io.Writer) error {
			return format.WritePprofDiffReportWithLang(w, diffRep, f, lang)
		}); err != nil {
			return err
		}
		return checkPprofDiffGate(diffRep, *failOnLeak, *maxGoroutines, *maxHeapMB)
	}

	rep, err := analyzer.AnalyzeLivePprofWithOptions(ctx, url, opts)
	if err != nil {
		return err
	}
	if err := writeToOutput(*outFile, func(w io.Writer) error {
		return format.WritePprofReportWithLang(w, rep, f, lang)
	}); err != nil {
		return err
	}
	return checkPprofGate(rep, *failOnLeak, *maxGoroutines, *maxHeapMB)
}

func cmdTUI(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	pprofURL := fs.String("pprof", "", "live pprof endpoint URL for real-time TUI mode")
	interval := fs.Duration("interval", 2*time.Second, "polling interval in live pprof TUI mode")
	memLimitStr := fs.String("mem-limit", "", "memory limit for live OOM risk assessment (e.g. 512MiB)")
	forceGC := fs.Bool("gc", false, "force GC (?gc=1) on live heap polls")
	langStr := fs.String("lang", "", "UI language: en, ko, zh, ja (default auto/en)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}
	lang, err := i18n.ParseLang(*langStr)
	if err != nil {
		return err
	}
	memLimitBytes, err := analyzer.ParseByteSize(*memLimitStr)
	if err != nil {
		return err
	}

	if *pprofURL != "" {
		return runLivePprofTUIWithOptions(ctx, *pprofURL, *interval, analyzer.PprofOptions{
			ForceGC:       *forceGC,
			MemLimitBytes: memLimitBytes,
		}, lang)
	}
	dir := argOrDot(fs.Args())
	return runProjectTUI(ctx, dir, *pattern, lang)
}

func validateFailOn(failOn string) error {
	switch strings.ToLower(strings.TrimSpace(failOn)) {
	case "", "high", "medium", "low":
		return nil
	default:
		return fmt.Errorf("invalid --fail-on %q (expected high, medium, or low)", failOn)
	}
}

func severityThresholdRank(sev string) int {
	switch strings.ToLower(strings.TrimSpace(sev)) {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func checkFindingsGate(findings []model.Finding, failOn string) error {
	if strings.TrimSpace(failOn) == "" {
		return nil
	}
	thresh := severityThresholdRank(failOn)
	matched := 0
	for _, f := range findings {
		if severityThresholdRank(f.Severity) >= thresh {
			matched++
		}
	}
	if matched > 0 {
		return &exitError{
			code: 3,
			msg:  fmt.Sprintf("%d finding(s) meet --fail-on=%s threshold", matched, strings.ToLower(failOn)),
		}
	}
	return nil
}

func checkPprofGate(rep *model.PprofReport, failOnLeak bool, maxGoroutines int, maxHeapMB int64) error {
	if rep == nil {
		return nil
	}
	var reasons []string
	if failOnLeak {
		if len(rep.ConfirmedLeaks) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d confirmed goroutineleak cluster(s)", len(rep.ConfirmedLeaks)))
		}
		if rep.OOMRisk != nil && rep.OOMRisk.Level == "critical" {
			reasons = append(reasons, "OOM risk level is critical")
		}
	}
	if maxGoroutines > 0 && rep.TotalGoroutines > maxGoroutines {
		reasons = append(reasons, fmt.Sprintf("goroutines %d > max %d", rep.TotalGoroutines, maxGoroutines))
	}
	if maxHeapMB > 0 {
		effBytes := analyzer.EffectiveMemoryBytes(rep)
		maxBytes := maxHeapMB * 1024 * 1024
		if effBytes > maxBytes {
			reasons = append(reasons, fmt.Sprintf("heap %s > max %d MiB", format.HumanBytes(effBytes), maxHeapMB))
		}
	}
	if len(reasons) > 0 {
		return &exitError{code: 3, msg: strings.Join(reasons, "; ")}
	}
	return nil
}

func checkPprofDiffGate(diff *model.PprofDiffReport, failOnLeak bool, maxGoroutines int, maxHeapMB int64) error {
	if diff == nil {
		return nil
	}
	if err := checkPprofGate(diff.After, failOnLeak, maxGoroutines, maxHeapMB); err != nil {
		return err
	}
	if failOnLeak && diff.TotalGoroutineDelta > 0 && diff.TotalInuseBytesDelta > 0 {
		return &exitError{
			code: 3,
			msg:  fmt.Sprintf("simultaneous goroutine (%+d) and heap (%+d B) growth", diff.TotalGoroutineDelta, diff.TotalInuseBytesDelta),
		}
	}
	return nil
}

func parseFlagsPermissive(fs *flag.FlagSet, args []string) error {
	var flags []string
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			if !containsEquals(a) {
				name := trimDashes(a)
				if f := fs.Lookup(name); f != nil {
					if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
						if i+1 < len(args) {
							i++
							flags = append(flags, args[i])
						}
					}
				}
			}
			continue
		}
		pos = append(pos, a)
	}
	return fs.Parse(append(flags, pos...))
}

func containsEquals(s string) bool {
	for i := range len(s) {
		if s[i] == '=' {
			return true
		}
	}
	return false
}

func trimDashes(s string) string {
	for len(s) > 0 && s[0] == '-' {
		s = s[1:]
	}
	return s
}

func writeToOutput(outPath string, fn func(io.Writer) error) error {
	if outPath == "" {
		return fn(os.Stdout)
	}
	if dir := filepath.Dir(outPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output dir: %w", err)
		}
	}
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create output file %s: %w", outPath, err)
	}
	defer f.Close()
	if err := fn(f); err != nil {
		return err
	}
	return f.Close()
}

func argOrDot(args []string) string {
	if len(args) > 0 && args[0] != "" {
		return args[0]
	}
	return "."
}

func loadPackages(ctx context.Context, absDir, pattern string) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Context: ctx,
		Mode:    packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports | packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:     absDir,
	}
	return packages.Load(cfg, pattern)
}

func cmdList(_ context.Context, args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	filePath := fs.String("file-path", "", "optional Go file or directory to resolve go.mod Go version")
	goVersion := fs.String("go-version", "", "explicit Go version override (e.g. 1.24)")
	category := fs.String("category", "", "optional category filter: oom, memory, goroutine, resource")
	outFmt := fs.String("format", "text", "output format: text, json")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}

	resolved := guidelines.ResolveGoVersion(*filePath, *goVersion)
	items := guidelines.List(resolved, *category)

	return writeToOutput(*outFile, func(w io.Writer) error {
		switch strings.ToLower(strings.TrimSpace(*outFmt)) {
		case "json":
			payload := struct {
				GoVersion  string                  `json:"goVersion"`
				Guidelines []guidelines.Guideline `json:"guidelines"`
			}{
				GoVersion:  resolved,
				Guidelines: items,
			}
			return format.WriteJSON(w, payload)
		case "", "text", "txt":
			for _, g := range items {
				fmt.Fprintf(w, "%s [%s|%s]: %s\n", g.ID, strings.ToUpper(g.Severity), g.Category, g.Summary)
			}
			return nil
		default:
			return fmt.Errorf("unsupported format %q (expected text or json)", *outFmt)
		}
	})
}

func cmdExplain(_ context.Context, args []string) error {
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	outFmt := fs.String("format", "text", "output format: text, json")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}

	items, err := guidelines.Explain(fs.Args())
	if err != nil {
		return err
	}

	return writeToOutput(*outFile, func(w io.Writer) error {
		switch strings.ToLower(strings.TrimSpace(*outFmt)) {
		case "json":
			return format.WriteJSON(w, items)
		case "", "text", "txt":
			for i, g := range items {
				if i > 0 {
					fmt.Fprintln(w)
				}
				fmt.Fprintf(w, "# %s (%s, %s, Go %s+)\n", g.ID, g.Severity, g.Category, g.MinGoVersion)
				fmt.Fprintf(w, "Why: %s\n", g.Why)
				fmt.Fprintf(w, "Detection: %s\n", g.Detection)
				fmt.Fprintf(w, "Avoid:\n```go\n%s\n```\n", g.Avoid)
				fmt.Fprintf(w, "Prefer:\n```go\n%s\n```\n", g.Prefer)
			}
			return nil
		default:
			return fmt.Errorf("unsupported format %q (expected text or json)", *outFmt)
		}
	})
}
