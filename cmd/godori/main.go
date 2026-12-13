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
	"github.com/JAICHANGPARK/godori/internal/fixer"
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
	case "fix":
		err = cmdFix(ctx, args)
	case "list":
		err = cmdList(ctx, args)
	case "explain":
		err = cmdExplain(ctx, args)
	case "init":
		err = cmdInit(args)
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
  fix [dir]         Deterministically reorder struct fields to eliminate padding waste
  list              List Go-version-aware OOM & leak prevention guidelines
  explain <id...>   Explain specific OOM & leak guidelines with Avoid/Prefer examples
  init [dir]        Generate starter .godori.yaml (and --ci GitHub Actions workflow)
  version           Print godori and Go toolchain version

Examples:
  godori init --ci
  godori scan ./examples/leaky-app
  godori scan ./examples/leaky-app --format sarif --out godori.sarif
  godori scan . --fast --changed-since origin/main --format github --fail-on high
  godori scan ./examples/clean-service --fail-on high
  godori fix ./examples/leaky-app --dry-run
  godori list --file-path ./examples/http-api-service/internal/handler/handler.go
  godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT
  godori bench ./examples/leaky-app --bench .
  godori pprof http://localhost:6060 --diff 3s --samples 5 --gc --mem-limit 512MiB --fail-on-leak
  godori pprof http://localhost:6060 --watch --interval 5s --mem-limit 512MiB --dump-dir ./dumps
  godori tui ./examples/leaky-app
  godori tui --pprof http://localhost:6060 --mem-limit 512MiB
`)
}

func cmdScan(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	outFmt := fs.String("format", "text", "output format: text, json, md, sarif, github")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	configPath := fs.String("config", "", "optional path to .godori.yaml config file")
	changedSince := fs.String("changed-since", "", "only report findings on lines changed since git ref (e.g. origin/main)")
	baselinePath := fs.String("baseline", "", "suppress findings recorded in a baseline JSON file")
	writeBaseline := fs.String("write-baseline", "", "write current findings to a baseline JSON file")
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
		ConfigPath:   *configPath,
		IncludeTests: *tests,
		Fast:         *fast,
	})
	if err != nil {
		return err
	}
	if strings.TrimSpace(*writeBaseline) != "" {
		if err := analyzer.WriteBaseline(*writeBaseline, report.Findings); err != nil {
			return err
		}
	}
	if strings.TrimSpace(*baselinePath) != "" {
		base, err := analyzer.LoadBaseline(*baselinePath)
		if err != nil {
			return err
		}
		report.Findings, _ = analyzer.FilterBaseline(report.Findings, base)
		analyzer.RecomputeSummary(report)
	}
	if strings.TrimSpace(*changedSince) != "" {
		filtered, err := analyzer.FilterChangedSince(ctx, dir, *changedSince, report.Findings)
		if err != nil {
			return err
		}
		report.Findings = filtered
		analyzer.RecomputeSummary(report)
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
				if g.CWE != "" {
					fmt.Fprintf(w, "CWE: %s\n", g.CWE)
				}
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

func cmdFix(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("fix", flag.ContinueOnError)
	pattern := fs.String("pattern", "./...", "Go package pattern")
	dryRun := fs.Bool("dry-run", false, "preview struct padding fixes without modifying files")
	verify := fs.Bool("verify", false, "run `go test` after applying fixes and roll back automatically on failure")
	outFmt := fs.String("format", "text", "output format: text, json")
	outFile := fs.String("out", "", "optional output file path (defaults to stdout)")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}

	dir := argOrDot(fs.Args())
	rep, err := fixer.FixPadding(ctx, fixer.FixOptions{
		TargetDir: dir,
		Pattern:   *pattern,
		DryRun:    *dryRun,
		Verify:    *verify,
	})
	if err != nil {
		return err
	}

	return writeToOutput(*outFile, func(w io.Writer) error {
		switch strings.ToLower(strings.TrimSpace(*outFmt)) {
		case "json":
			return format.WriteJSON(w, rep)
		case "", "text", "txt":
			mode := "applied"
			if rep.DryRun {
				mode = "dry-run"
			}
			fmt.Fprintf(w, "godori fix (%s): %d struct(s), %d B saved", mode, len(rep.AppliedFixes), rep.TotalSavedBytes)
			if rep.Verified {
				fmt.Fprint(w, " [verified: go test passed]")
			}
			fmt.Fprintln(w)
			for _, f := range rep.AppliedFixes {
				fmt.Fprintf(w, "  %-24s %s:%d  %dB -> %dB (-%dB)\n",
					f.StructName, f.RelFile, f.Line, f.BeforeBytes, f.AfterBytes, f.SavedBytes)
			}
			if rep.Diff != "" {
				fmt.Fprintln(w)
				fmt.Fprint(w, rep.Diff)
			}
			return nil
		default:
			return fmt.Errorf("unsupported format %q (expected text or json)", *outFmt)
		}
	})
}

