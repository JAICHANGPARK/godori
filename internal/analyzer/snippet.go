// Package analyzer implements compiler, AST/type, benchmark, and pprof analyzers
// for Go memory and goroutine diagnostics.
package analyzer

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/JAICHANGPARK/godori/internal/model"
)

// SnippetReader reads and caches source file lines to extract small code windows.
type SnippetReader struct {
	mu    sync.Mutex
	cache map[string][]string
}

// NewSnippetReader creates an initialized SnippetReader.
func NewSnippetReader() *SnippetReader {
	return &SnippetReader{
		cache: make(map[string][]string),
	}
}

// Read returns a CodeSnippet centered around line (1-based) with the given radius.
// If radius <= 0, it defaults to 3. Returns nil if the file cannot be read or line is invalid.
func (sr *SnippetReader) Read(absFile string, line int, radius int) *model.CodeSnippet {
	if sr == nil || absFile == "" || line <= 0 {
		return nil
	}
	if radius <= 0 {
		radius = 3
	}

	lines := sr.loadLines(absFile)
	if len(lines) == 0 || line > len(lines) {
		return nil
	}

	start := max(1, line-radius)
	end := min(len(lines), line+radius)

	window := make([]string, 0, end-start+1)
	for i := start; i <= end; i++ {
		window = append(window, lines[i-1])
	}

	return &model.CodeSnippet{
		StartLine:     start,
		HighlightLine: line,
		Lines:         window,
	}
}

func (sr *SnippetReader) loadLines(absFile string) []string {
	cleaned := filepath.Clean(absFile)

	sr.mu.Lock()
	if lines, ok := sr.cache[cleaned]; ok {
		sr.mu.Unlock()
		return lines
	}
	sr.mu.Unlock()

	data, err := os.ReadFile(cleaned)
	if err != nil {
		sr.mu.Lock()
		sr.cache[cleaned] = nil
		sr.mu.Unlock()
		return nil
	}

	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(raw, "\n")

	sr.mu.Lock()
	sr.cache[cleaned] = lines
	sr.mu.Unlock()
	return lines
}

// relPath returns a clean relative path under targetDir, or the cleaned path if outside.
func relPath(targetDir, absFile string) string {
	cleaned := filepath.Clean(absFile)
	if targetDir == "" {
		return cleaned
	}
	rel, err := filepath.Rel(targetDir, cleaned)
	if err != nil || strings.HasPrefix(rel, "..") {
		return cleaned
	}
	return rel
}

// isUnderDir reports whether absFile resides inside targetDir.
func isUnderDir(targetDir, absFile string) bool {
	if targetDir == "" {
		return true
	}
	rel, err := filepath.Rel(targetDir, filepath.Clean(absFile))
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}
