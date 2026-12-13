// Package fixer applies deterministic, compiler-verified AST refactorings.
package fixer

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/model"
)

// FixOptions configures deterministic struct padding auto-remediation.
type FixOptions struct {
	TargetDir string
	Pattern   string
	DryRun    bool
	Verify    bool
}

// StructFix records a single struct field reordering applied or previewed.
type StructFix struct {
	StructName  string `json:"structName"`
	RelFile     string `json:"relFile"`
	Line        int    `json:"line"`
	BeforeBytes int64  `json:"beforeBytes"`
	AfterBytes  int64  `json:"afterBytes"`
	SavedBytes  int64  `json:"savedBytes"`
}

// FixReport summarizes all struct padding optimizations and optional verification.
type FixReport struct {
	TargetDir       string      `json:"targetDir"`
	DryRun          bool        `json:"dryRun"`
	Verified        bool        `json:"verified,omitempty"`
	AppliedFixes    []StructFix `json:"appliedFixes"`
	TotalSavedBytes int64       `json:"totalSavedBytes"`
	ModifiedFiles   []string    `json:"modifiedFiles,omitempty"`
	Diff            string      `json:"diff,omitempty"`
}

// FixPadding reorders struct fields to eliminate wasted alignment padding bytes
// while preserving comments, struct tags, and optionally running `go test ./...`
// with automatic rollback on failure.
type fileBackup struct {
	path    string
	relPath string
	orig    []byte
	updated []byte
}

func FixPadding(ctx context.Context, opts FixOptions) (*FixReport, error) {
	targetDir := cmp.Or(opts.TargetDir, ".")
	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, fmt.Errorf("resolve target dir: %w", err)
	}
	pattern := cmp.Or(opts.Pattern, "./...")

	scanRep, err := analyzer.Scan(ctx, analyzer.ScanOptions{
		TargetDir: absDir,
		Pattern:   pattern,
		Fast:      true,
	})
	if err != nil {
		return nil, err
	}

	report := &FixReport{
		TargetDir: absDir,
		DryRun:    opts.DryRun,
	}

	byFile := make(map[string][]model.PaddingIssue)
	var fileOrder []string
	for _, issue := range scanRep.PaddingIssues {
		if issue.SavedBytes <= 0 || len(issue.OptimalFields) == 0 {
			continue
		}
		if _, exists := byFile[issue.File]; !exists {
			fileOrder = append(fileOrder, issue.File)
		}
		byFile[issue.File] = append(byFile[issue.File], issue)
	}
	slices.Sort(fileOrder)

	var backups []fileBackup
	var diffBuf strings.Builder

	for _, filePath := range fileOrder {
		issues := byFile[filePath]
		origBytes, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", filePath, err)
		}

		fset := token.NewFileSet()
		astFile, err := parser.ParseFile(fset, filePath, origBytes, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", filePath, err)
		}
		cmap := ast.NewCommentMap(fset, astFile, astFile.Comments)

		changedInFile := false
		for _, issue := range issues {
			if applyStructReorder(fset, astFile, issue) {
				changedInFile = true
				report.AppliedFixes = append(report.AppliedFixes, StructFix{
					StructName:  issue.StructName,
					RelFile:     issue.RelFile,
					Line:        issue.Line,
					BeforeBytes: issue.CurrentSize,
					AfterBytes:  issue.OptimalSize,
					SavedBytes:  issue.SavedBytes,
				})
				report.TotalSavedBytes += issue.SavedBytes
			}
		}
		if !changedInFile {
			continue
		}

		astFile.Comments = cmap.Filter(astFile).Comments()
		var out bytes.Buffer
		if err := format.Node(&out, fset, astFile); err != nil {
			return nil, fmt.Errorf("format %s: %w", filePath, err)
		}

		rel := issues[0].RelFile
		backups = append(backups, fileBackup{
			path:    filePath,
			relPath: rel,
			orig:    origBytes,
			updated: out.Bytes(),
		})
		report.ModifiedFiles = append(report.ModifiedFiles, rel)
		diffBuf.WriteString(buildStructDiff(rel, string(origBytes), out.String()))
	}

	report.Diff = diffBuf.String()
	if opts.DryRun || len(backups) == 0 {
		return report, nil
	}

	for _, b := range backups {
		if err := os.WriteFile(b.path, b.updated, 0o644); err != nil {
			restoreBackups(backups)
			return nil, fmt.Errorf("write %s: %w", b.path, err)
		}
	}

	if opts.Verify {
		cmd := exec.CommandContext(ctx, "go", "test", pattern)
		cmd.Dir = absDir
		out, testErr := cmd.CombinedOutput()
		if testErr != nil {
			restoreBackups(backups)
			return nil, fmt.Errorf("verification `go test %s` failed (changes rolled back): %v\n%s",
				pattern, testErr, strings.TrimSpace(string(out)))
		}
		report.Verified = true
	}

	return report, nil
}

func restoreBackups(backups []fileBackup) {
	for _, b := range backups {
		_ = os.WriteFile(b.path, b.orig, 0o644)
	}
}

func applyStructReorder(fset *token.FileSet, file *ast.File, issue model.PaddingIssue) bool {
	var targetStruct *ast.StructType
	ast.Inspect(file, func(n ast.Node) bool {
		if targetStruct != nil {
			return false
		}
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name == nil || ts.Name.Name != issue.StructName {
			return true
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok || st.Fields == nil {
			return true
		}
		if issue.Line > 0 && fset.Position(ts.Pos()).Line != issue.Line {
			return true
		}
		targetStruct = st
		return false
	})

	if targetStruct == nil || len(targetStruct.Fields.List) != len(issue.OptimalFields) {
		return false
	}

	byName := make(map[string]*ast.Field, len(targetStruct.Fields.List))
	for _, f := range targetStruct.Fields.List {
		// Safety guard: only reorder explicit single-name fields (skip embedded/multi-name).
		if len(f.Names) != 1 || f.Names[0] == nil {
			return false
		}
		byName[f.Names[0].Name] = f
	}

	reordered := make([]*ast.Field, 0, len(issue.OptimalFields))
	for _, opt := range issue.OptimalFields {
		f, ok := byName[opt.Name]
		if !ok {
			return false
		}
		reordered = append(reordered, f)
	}
	targetStruct.Fields.List = reordered
	return true
}

func buildStructDiff(relFile, before, after string) string {
	bLines := strings.Split(strings.ReplaceAll(before, "\r\n", "\n"), "\n")
	aLines := strings.Split(strings.ReplaceAll(after, "\r\n", "\n"), "\n")
	if len(bLines) != len(aLines) {
		return fmt.Sprintf("--- a/%s\n+++ b/%s\n(reordered struct fields)\n", relFile, relFile)
	}
	var out strings.Builder
	wroteHeader := false
	for i := range bLines {
		if bLines[i] == aLines[i] {
			continue
		}
		if !wroteHeader {
			out.WriteString(fmt.Sprintf("--- a/%s\n+++ b/%s\n", relFile, relFile))
			wroteHeader = true
		}
		out.WriteString(fmt.Sprintf("@@ line %d @@\n-%s\n+%s\n", i+1, bLines[i], aLines[i]))
	}
	return out.String()
}
