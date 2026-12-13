package analyzer

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/model"
)

// AnalyzeEscapes runs `go build -gcflags="-m=2"` on the target directory and parses
// heap escape diagnostics mapped to source files and lines.
func AnalyzeEscapes(ctx context.Context, targetDir, pattern string, snippets *SnippetReader) ([]model.EscapeItem, []string) {
	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, []string{fmt.Sprintf("resolve target dir: %v", err)}
	}
	pattern = cmp.Or(pattern, "./...")

	tmpDir, err := os.MkdirTemp("", "godori-esc-*")
	if err != nil {
		return nil, []string{fmt.Sprintf("create temp dir: %v", err)}
	}
	defer os.RemoveAll(tmpDir)

	var errs []string
	outDir := tmpDir + string(filepath.Separator)
	combined, runErr := runEscapeBuild(ctx, absDir, outDir, pattern)
	if runErr != nil && strings.Contains(combined, "no main packages to build") {
		// Library-only modules have no main package; build without -o so compiler still emits -m=2 diagnostics.
		combined, runErr = runEscapeBuild(ctx, absDir, "", pattern)
	}
	if runErr != nil {
		msg := strings.TrimSpace(combined)
		if msg == "" {
			msg = runErr.Error()
		}
		errs = append(errs, fmt.Sprintf("go build -gcflags=-m=2 failed: %s", firstLine(msg)))
	}

	items := ParseEscapeOutput(combined, absDir, snippets)
	return items, errs
}

func runEscapeBuild(ctx context.Context, absDir, outDir, pattern string) (string, error) {
	args := []string{"build"}
	if outDir != "" {
		args = append(args, "-o", outDir)
	}
	args = append(args, "-gcflags=-m=2", pattern)

	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = absDir

	var stderr bytes.Buffer
	var stdout bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stdout

	runErr := cmd.Run()
	combined := stderr.String()
	if stdout.Len() > 0 {
		combined += "\n" + stdout.String()
	}
	return combined, runErr
}

// ParseEscapeOutput parses raw `go build -gcflags="-m=2"` diagnostic lines into EscapeItems.
func ParseEscapeOutput(raw string, absDir string, snippets *SnippetReader) []model.EscapeItem {
	var items []model.EscapeItem
	indexByKey := make(map[string]int)
	var currentPkg string
	var currentItem *model.EscapeItem

	flush := func() {
		if currentItem == nil {
			return
		}
		key := fmt.Sprintf("%s:%d:%d:%s", currentItem.RelFile, currentItem.Line, currentItem.Col, currentItem.Expr)
		if idx, exists := indexByKey[key]; exists {
			existing := &items[idx]
			for _, d := range currentItem.Details {
				if !slices.Contains(existing.Details, d) {
					existing.Details = append(existing.Details, d)
				}
			}
			if len(currentItem.Details) > len(existing.Details) ||
				(len(currentItem.Details) == len(existing.Details) && len(currentItem.Summary) > len(existing.Summary)) {
				existing.Summary = currentItem.Summary
			}
			if existing.Package == "" {
				existing.Package = currentItem.Package
			}
			existing.Category = classifyEscape(existing.Summary, existing.Details)
		} else {
			currentItem.Category = classifyEscape(currentItem.Summary, currentItem.Details)
			if snippets != nil {
				currentItem.Snippet = snippets.Read(currentItem.File, currentItem.Line, 3)
			}
			indexByKey[key] = len(items)
			items = append(items, *currentItem)
		}
		currentItem = nil
	}

	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if pkg, ok := strings.CutPrefix(trimmed, "# "); ok {
			flush()
			currentPkg = strings.TrimSpace(pkg)
			continue
		}

		// Continuation lines for flow/explanation are indented with spaces or tabs.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if currentItem != nil {
				currentItem.Details = append(currentItem.Details, trimmed)
			}
			continue
		}

		file, lineNum, colNum, msg, ok := parseDiagPrefix(line)
		if !ok {
			continue
		}

		absFile := file
		if !filepath.IsAbs(absFile) && absDir != "" {
			absFile = filepath.Join(absDir, absFile)
		}
		absFile = filepath.Clean(absFile)

		if !isEscapeMessage(msg) {
			if currentItem != nil && absFile == currentItem.File && lineNum == currentItem.Line && colNum == currentItem.Col {
				currentItem.Details = append(currentItem.Details, msg)
				continue
			}
			flush()
			continue
		}

		flush()

		if absDir != "" && !isUnderDir(absDir, absFile) {
			continue
		}

		expr := extractEscapeExpr(msg)
		currentItem = &model.EscapeItem{
			File:    absFile,
			RelFile: relPath(absDir, absFile),
			Line:    lineNum,
			Col:     colNum,
			Package: currentPkg,
			Expr:    expr,
			Summary: msg,
		}
	}
	flush()

	slices.SortFunc(items, func(a, b model.EscapeItem) int {
		if c := cmp.Compare(a.RelFile, b.RelFile); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Line, b.Line); c != 0 {
			return c
		}
		return cmp.Compare(a.Col, b.Col)
	})

	return items
}

func parseDiagPrefix(line string) (file string, lineNum int, colNum int, msg string, ok bool) {
	// Format: <file>:<line>:<col>: <message>
	beforeMsg, afterMsg, found := strings.Cut(line, ": ")
	if !found {
		return "", 0, 0, "", false
	}
	rest, colStr, hasCol := cutLast(beforeMsg, ":")
	if !hasCol {
		return "", 0, 0, "", false
	}
	filePart, lineStr, hasLine := cutLast(rest, ":")
	if !hasLine || filePart == "" {
		return "", 0, 0, "", false
	}
	l, err1 := strconv.Atoi(lineStr)
	c, err2 := strconv.Atoi(colStr)
	if err1 != nil || err2 != nil || l <= 0 || c <= 0 {
		return "", 0, 0, "", false
	}
	return filePart, l, c, strings.TrimSpace(afterMsg), true
}

func isEscapeMessage(msg string) bool {
	return strings.Contains(msg, "escapes to heap") || strings.HasPrefix(msg, "moved to heap:")
}

func cutLast(s, sep string) (string, string, bool) {
	idx := strings.LastIndex(s, sep)
	if idx < 0 {
		return s, "", false
	}
	return s[:idx], s[idx+len(sep):], true
}

func extractEscapeExpr(msg string) string {
	if rest, ok := strings.CutPrefix(msg, "moved to heap:"); ok {
		return strings.TrimSpace(rest)
	}
	if before, _, ok := strings.Cut(msg, " escapes to heap"); ok {
		return strings.TrimSpace(before)
	}
	return msg
}

func classifyEscape(summary string, details []string) string {
	if strings.HasPrefix(summary, "moved to heap:") {
		return "moved-to-heap"
	}
	joined := strings.ToLower(summary + " " + strings.Join(details, " "))
	switch {
	case strings.Contains(joined, "interface-converted") || strings.Contains(joined, "... argument"):
		return "interface-boxing"
	case strings.Contains(joined, "captured by a func literal") || strings.Contains(joined, "func literal"):
		return "closure-capture"
	case strings.Contains(joined, "leaking param") || strings.Contains(joined, "~r") || strings.Contains(joined, "return"):
		return "pointer-return"
	case strings.Contains(joined, "make(") || strings.Contains(joined, "non-constant") || strings.Contains(joined, "too large"):
		return "dynamic-size"
	default:
		return "other"
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
