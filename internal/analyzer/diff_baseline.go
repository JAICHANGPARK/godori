package analyzer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/model"
)

// lineRange represents an inclusive 1-based changed line range in a file.
type lineRange struct {
	start int
	end   int
}

// BaselineFile stores a snapshot of existing findings so teams can adopt
// godori in CI without failing on legacy technical debt.
type BaselineFile struct {
	Entries []BaselineEntry `json:"entries"`
	Version int             `json:"version"`
}

// BaselineEntry identifies a single baselined finding independently of line shifts.
type BaselineEntry struct {
	RuleID      string `json:"ruleId"`
	RelFile     string `json:"relFile"`
	Fingerprint string `json:"fingerprint"`
}

// FilterChangedSince keeps only findings that touch lines added or modified
// since gitRef (plus untracked files under the repository).
func FilterChangedSince(ctx context.Context, targetDir, gitRef string, findings []model.Finding) ([]model.Finding, error) {
	ref := strings.TrimSpace(gitRef)
	if ref == "" || len(findings) == 0 {
		return findings, nil
	}

	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, fmt.Errorf("resolve target dir: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(absTarget); err == nil {
		absTarget = resolved
	}

	rootOut, err := runGit(ctx, absTarget, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	gitRoot := strings.TrimSpace(rootOut)
	if resolved, err := filepath.EvalSymlinks(gitRoot); err == nil {
		gitRoot = resolved
	}

	diffOut, err := runGit(ctx, gitRoot, "diff", "--unified=0", "--no-color", ref)
	if err != nil {
		return nil, fmt.Errorf("git diff %s: %w", ref, err)
	}
	untrackedOut, err := runGit(ctx, gitRoot, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}

	changedRanges := parseUnifiedDiffRanges(diffOut)
	untrackedFiles := make(map[string]bool)
	for _, raw := range strings.Split(untrackedOut, "\n") {
		p := filepath.ToSlash(strings.TrimSpace(raw))
		if p != "" {
			untrackedFiles[p] = true
		}
	}

	filtered := make([]model.Finding, 0, len(findings))
	for _, f := range findings {
		repoRel := findingRepoRelPath(gitRoot, absTarget, f)
		if untrackedFiles[repoRel] {
			filtered = append(filtered, f)
			continue
		}
		ranges := changedRanges[repoRel]
		if len(ranges) == 0 {
			continue
		}
		if f.Line <= 1 || lineInRanges(f.Line, ranges, 1) {
			filtered = append(filtered, f)
		}
	}
	return filtered, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return stdout.String(), nil
}

func parseUnifiedDiffRanges(diff string) map[string][]lineRange {
	out := make(map[string][]lineRange)
	var currentFile string

	for _, rawLine := range strings.Split(strings.ReplaceAll(diff, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(rawLine, "+++ ") {
			pathPart := strings.TrimSpace(strings.TrimPrefix(rawLine, "+++ "))
			if pathPart == "/dev/null" {
				currentFile = ""
				continue
			}
			pathPart = strings.TrimPrefix(pathPart, "b/")
			currentFile = filepath.ToSlash(pathPart)
			continue
		}
		if currentFile == "" || !strings.HasPrefix(rawLine, "@@ ") {
			continue
		}
		if r, ok := parseHunkNewRange(rawLine); ok {
			out[currentFile] = append(out[currentFile], r)
		}
	}
	return out
}

func parseHunkNewRange(hunkHeader string) (lineRange, bool) {
	plusIdx := strings.IndexByte(hunkHeader, '+')
	if plusIdx < 0 {
		return lineRange{}, false
	}
	rest := hunkHeader[plusIdx+1:]
	endIdx := strings.IndexAny(rest, " @")
	if endIdx >= 0 {
		rest = rest[:endIdx]
	}
	startStr, countStr, hasComma := strings.Cut(rest, ",")
	start, err := strconv.Atoi(startStr)
	if err != nil {
		return lineRange{}, false
	}
	count := 1
	if hasComma {
		c, err := strconv.Atoi(countStr)
		if err != nil {
			return lineRange{}, false
		}
		count = c
	}
	if count <= 0 {
		// Pure deletion hunk: mark the surrounding line so context checks can still match if needed.
		if start < 1 {
			start = 1
		}
		return lineRange{start: start, end: start}, true
	}
	return lineRange{start: start, end: start + count - 1}, true
}

func findingRepoRelPath(gitRoot, absTarget string, f model.Finding) string {
	if f.File != "" {
		filePath := f.File
		if resolved, err := filepath.EvalSymlinks(filePath); err == nil {
			filePath = resolved
		}
		if rel, err := filepath.Rel(gitRoot, filePath); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	joined := filepath.Join(absTarget, filepath.FromSlash(f.RelFile))
	if rel, err := filepath.Rel(gitRoot, joined); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(f.RelFile)
}

func lineInRanges(line int, ranges []lineRange, tolerance int) bool {
	for _, r := range ranges {
		if line >= r.start-tolerance && line <= r.end+tolerance {
			return true
		}
	}
	return false
}

// FindingFingerprint computes a stable content-based SHA-256 fingerprint for a finding.
func FindingFingerprint(f model.Finding) string {
	targetLine := extractTargetLine(f)
	payload := strings.ToUpper(f.RuleID) + "|" + filepath.ToSlash(f.RelFile) + "|" + targetLine
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func extractTargetLine(f model.Finding) string {
	if f.Snippet != nil && len(f.Snippet.Lines) > 0 {
		idx := f.Snippet.HighlightLine - f.Snippet.StartLine
		if idx >= 0 && idx < len(f.Snippet.Lines) {
			return strings.TrimSpace(f.Snippet.Lines[idx])
		}
	}
	if f.File != "" && f.Line > 0 {
		if data, err := os.ReadFile(f.File); err == nil {
			lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
			if f.Line-1 < len(lines) {
				return strings.TrimSpace(lines[f.Line-1])
			}
		}
	}
	return strconv.Itoa(f.Line) + "|" + strings.TrimSpace(f.Title)
}

// WriteBaseline writes findings to a deterministic JSON baseline file.
func WriteBaseline(path string, findings []model.Finding) error {
	entries := make([]BaselineEntry, 0, len(findings))
	for _, f := range findings {
		entries = append(entries, BaselineEntry{
			RuleID:      f.RuleID,
			RelFile:     filepath.ToSlash(f.RelFile),
			Fingerprint: FindingFingerprint(f),
		})
	}
	bf := BaselineFile{
		Version: 1,
		Entries: entries,
	}
	data, err := json.MarshalIndent(bf, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal baseline: %w", err)
	}
	data = append(data, '\n')
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create baseline dir: %w", err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write baseline %s: %w", path, err)
	}
	return nil
}

// LoadBaseline reads a JSON baseline file from disk.
func LoadBaseline(path string) (*BaselineFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read baseline %s: %w", path, err)
	}
	var bf BaselineFile
	if err := json.Unmarshal(data, &bf); err != nil {
		return nil, fmt.Errorf("parse baseline %s: %w", path, err)
	}
	return &bf, nil
}

// FilterBaseline removes findings matching the baseline multiset and returns
// the remaining findings along with the suppressed count.
func FilterBaseline(findings []model.Finding, base *BaselineFile) ([]model.Finding, int) {
	if base == nil || len(base.Entries) == 0 || len(findings) == 0 {
		return findings, 0
	}
	counts := make(map[string]int, len(base.Entries))
	for _, e := range base.Entries {
		counts[e.Fingerprint]++
	}
	remaining := make([]model.Finding, 0, len(findings))
	suppressed := 0
	for _, f := range findings {
		fp := FindingFingerprint(f)
		if counts[fp] > 0 {
			counts[fp]--
			suppressed++
			continue
		}
		remaining = append(remaining, f)
	}
	return remaining, suppressed
}

// RecomputeSummary updates report.Summary counts after post-scan filtering.
func RecomputeSummary(report *model.ScanReport) {
	if report == nil {
		return
	}
	bySev := map[string]int{"high": 0, "medium": 0, "low": 0}
	for _, f := range report.Findings {
		bySev[f.Severity]++
	}
	report.Summary.TotalFindings = len(report.Findings)
	report.Summary.FindingsBySeverity = bySev
}
