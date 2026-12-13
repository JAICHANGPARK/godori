package analyzer

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/JAICHANGPARK/godori/internal/model"
	"golang.org/x/tools/go/packages"
)

// ScanOptions configures a project-level static and compiler analysis run.
type ScanOptions struct {
	TargetDir    string
	Pattern      string
	ConfigPath   string
	IncludeTests bool
	Fast         bool // Skip compiler -gcflags=-m=2 escape build for sub-100ms CI/pre-commit scans
}

// Scan runs compiler escape analysis, struct padding analysis, and AST/type
// goroutine & memory risk detection on the target Go project.
func Scan(ctx context.Context, opts ScanOptions) (*model.ScanReport, error) {
	start := time.Now()
	targetDir := cmp.Or(opts.TargetDir, ".")
	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, fmt.Errorf("resolve target directory: %w", err)
	}
	pattern := cmp.Or(opts.Pattern, "./...")

	snippets := NewSnippetReader()
	report := &model.ScanReport{
		TargetDir: absDir,
		Pattern:   pattern,
		GoVersion: runtime.Version(),
		Timestamp: time.Now(),
	}

	var (
		wg         sync.WaitGroup
		escapes    []model.EscapeItem
		escapeErrs []string
		pkgs       []*packages.Package
		loadErr    error
	)

	if !opts.Fast {
		wg.Add(1)
		go func() {
			defer wg.Done()
			escapes, escapeErrs = AnalyzeEscapes(ctx, absDir, pattern, snippets)
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		cfg := &packages.Config{
			Context: ctx,
			Mode:    packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports | packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
			Dir:     absDir,
			Tests:   opts.IncludeTests,
		}
		pkgs, loadErr = packages.Load(cfg, pattern)
	}()

	wg.Wait()

	if len(escapeErrs) > 0 {
		report.Errors = append(report.Errors, escapeErrs...)
	}
	if loadErr != nil {
		report.Errors = append(report.Errors, fmt.Sprintf("packages.Load failed: %v", loadErr))
	}

	analyzedPkgs := 0
	for _, pkg := range pkgs {
		if pkg == nil {
			continue
		}
		analyzedPkgs++
		for _, pe := range pkg.Errors {
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %s", pkg.PkgPath, pe.Msg))
		}
	}

	allLayouts, paddingIssues := AnalyzeStructLayouts(pkgs, absDir, snippets)
	spawns, findings := AnalyzeStatic(pkgs, absDir, snippets)
	if memLimitFinding := checkContainerMemLimit(pkgs, absDir, snippets); memLimitFinding != nil {
		findings = append(findings, *memLimitFinding)
	}
	if raceFinding := checkDockerfileRaceFlag(absDir, snippets); raceFinding != nil {
		findings = append(findings, *raceFinding)
	}

	cfg, cfgErr := LoadConfig(absDir, opts.ConfigPath)
	if cfgErr != nil {
		report.Errors = append(report.Errors, cfgErr.Error())
	}
	filteredFindings, suppressed := ApplyFilters(findings, cfg)

	report.Escapes = escapes
	report.PaddingIssues = paddingIssues
	report.StructLayouts = allLayouts
	report.GoroutineSpawns = spawns
	report.Findings = filteredFindings
	report.Summary = buildScanSummary(escapes, paddingIssues, spawns, filteredFindings, suppressed, analyzedPkgs, time.Since(start))

	return report, nil
}

func buildScanSummary(
	escapes []model.EscapeItem,
	padding []model.PaddingIssue,
	spawns []model.GoroutineSpawn,
	findings []model.Finding,
	suppressed int,
	analyzedPkgs int,
	elapsed time.Duration,
) model.ScanSummary {
	escByCat := make(map[string]int)
	for _, e := range escapes {
		escByCat[e.Category]++
	}

	var totalSaved int64
	for _, p := range padding {
		totalSaved += p.SavedBytes
	}

	sevCounts := map[string]int{
		"high":   0,
		"medium": 0,
		"low":    0,
	}
	for _, f := range findings {
		sevCounts[f.Severity]++
	}

	return model.ScanSummary{
		TotalEscapes:         len(escapes),
		EscapesByCategory:    escByCat,
		TotalPaddingStructs:  len(padding),
		TotalSavedBytes:      totalSaved,
		TotalGoroutineSpawns: len(spawns),
		TotalFindings:        len(findings),
		SuppressedCount:      suppressed,
		FindingsBySeverity:   sevCounts,
		AnalyzedPackages:     analyzedPkgs,
		DurationMS:           elapsed.Milliseconds(),
	}
}

func checkContainerMemLimit(pkgs []*packages.Package, targetDir string, snippets *SnippetReader) *model.Finding {
	dockerfilePath := filepath.Join(targetDir, "Dockerfile")
	data, err := os.ReadFile(dockerfilePath)
	if err != nil {
		return nil
	}
	if strings.Contains(string(data), "GOMEMLIMIT") {
		return nil
	}

	if hasProgrammaticMemLimit(pkgs) {
		return nil
	}

	return &model.Finding{
		RuleID:     "OOM_MISSING_MEMLIMIT",
		Severity:   "medium",
		Category:   "memory",
		Title:      "Container Dockerfile lacks GOMEMLIMIT or SetMemoryLimit",
		Message:    "Without GOMEMLIMIT (or debug.SetMemoryLimit / automemlimit), Go's default GOGC=100 can grow the heap past container memory limits and trigger a kernel OOM kill (exit 137).",
		Suggestion: "Set `ENV GOMEMLIMIT=<80-90% of container limit>` in Dockerfile or call `runtime/debug.SetMemoryLimit` at startup.",
		Package:    "container",
		File:       dockerfilePath,
		RelFile:    "Dockerfile",
		Line:       1,
		Snippet:    snippets.Read(dockerfilePath, 1, 3),
	}
}

func hasProgrammaticMemLimit(pkgs []*packages.Package) bool {
	for _, pkg := range pkgs {
		if pkg == nil {
			continue
		}
		for impPath := range pkg.Imports {
			if strings.Contains(impPath, "automemlimit") {
				return true
			}
		}
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			found := false
			ast.Inspect(file, func(n ast.Node) bool {
				if found {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "SetMemoryLimit" {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok {
					if obj := pkg.TypesInfo.Uses[id]; obj != nil {
						if pkgName, ok := obj.(*types.PkgName); ok && pkgName.Imported().Path() == "runtime/debug" {
							found = true
							return false
						}
					}
					if id.Name == "debug" {
						found = true
						return false
					}
				}
				return true
			})
			if found {
				return true
			}
		}
	}
	return false
}

func checkDockerfileRaceFlag(absDir string, snippets *SnippetReader) *model.Finding {
	dockerfilePath := filepath.Join(absDir, "Dockerfile")
	data, err := os.ReadFile(dockerfilePath)
	if err != nil {
		return nil
	}

	lines := strings.Split(string(data), "\n")
	inGoBuild := false
	for i, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			inGoBuild = false
			continue
		}
		if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		hasBuild := strings.Contains(trimmed, "go build") || strings.Contains(trimmed, "go install")
		hasRace := false
		for _, tok := range strings.Fields(trimmed) {
			if tok == "-race" || strings.HasPrefix(tok, "-race=") {
				hasRace = true
				break
			}
		}
		if (hasBuild || inGoBuild) && hasRace {
			line := i + 1
			return &model.Finding{
				RuleID:     "OOM_RACE_FLAG_IN_DOCKERFILE",
				Severity:   "high",
				Category:   "memory",
				Title:      "Production Dockerfile builds Go binary with -race",
				Message:    "Building a production container image with `go build -race` enables ThreadSanitizer shadow memory in C heap, inflating RSS by 5x-10x and causing container OOM (exit 137) outside Go's GC/GOMEMLIMIT.",
				Suggestion: "Remove `-race` from production Dockerfile build commands; restrict `-race` to CI/test stages only.",
				Package:    "container",
				File:       dockerfilePath,
				RelFile:    "Dockerfile",
				Line:       line,
				Snippet:    snippets.Read(dockerfilePath, line, 3),
			}
		}
		inGoBuild = strings.HasSuffix(trimmed, "\\") && (hasBuild || inGoBuild)
	}
	return nil
}
