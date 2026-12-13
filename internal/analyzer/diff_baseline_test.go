package analyzer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestBaselineWriteLoadFilterAndLineShiftResilience(t *testing.T) {
	tmp := t.TempDir()
	basePath := filepath.Join(tmp, ".godori-baseline.json")

	f1 := model.Finding{
		RuleID:   "MEMORY_UNBOUNDED_READALL",
		Severity: "high",
		RelFile:  "handler.go",
		Line:     12,
		Snippet: &model.CodeSnippet{
			StartLine:     11,
			HighlightLine: 12,
			Lines:         []string{"func handle(r *http.Request) {", "\tbody, _ := io.ReadAll(r.Body)", "}"},
		},
	}
	f2 := model.Finding{
		RuleID:   "OOM_HTTP_NO_TIMEOUT",
		Severity: "high",
		RelFile:  "client.go",
		Line:     8,
		Snippet: &model.CodeSnippet{
			StartLine:     7,
			HighlightLine: 8,
			Lines:         []string{"func get() {", "\t_, _ = http.Get(\"https://example.com\")", "}"},
		},
	}

	if err := WriteBaseline(basePath, []model.Finding{f1}); err != nil {
		t.Fatalf("WriteBaseline: %v", err)
	}
	loaded, err := LoadBaseline(basePath)
	if err != nil {
		t.Fatalf("LoadBaseline: %v", err)
	}

	// Simulate inserting 10 lines above f1 (line 12 -> 22, same trimmed code line).
	f1Shifted := f1
	f1Shifted.Line = 22
	f1Shifted.Snippet = &model.CodeSnippet{
		StartLine:     21,
		HighlightLine: 22,
		Lines:         []string{"func handle(r *http.Request) {", "\tbody, _ := io.ReadAll(r.Body)", "}"},
	}

	remaining, suppressed := FilterBaseline([]model.Finding{f1Shifted, f2}, loaded)
	if suppressed != 1 {
		t.Fatalf("expected 1 suppressed finding, got %d", suppressed)
	}
	if len(remaining) != 1 || remaining[0].RuleID != "OOM_HTTP_NO_TIMEOUT" {
		t.Fatalf("expected only OOM_HTTP_NO_TIMEOUT remaining, got %+v", remaining)
	}
}

func TestFilterChangedSinceGitDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	repo := t.TempDir()
	runGitCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}

	runGitCmd("init")
	runGitCmd("config", "user.email", "test@example.com")
	runGitCmd("config", "user.name", "Test")

	legacyPath := filepath.Join(repo, "legacy.go")
	if err := os.WriteFile(legacyPath, []byte("package main\n\nfunc legacy() {\n\t// old line\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd("add", ".")
	runGitCmd("commit", "-m", "initial")

	// Modify legacy.go at line 10 and add an untracked new.go.
	if err := os.WriteFile(legacyPath, []byte("package main\n\nfunc legacy() {\n\t// old line\n}\n\n\n\n\nfunc newInLegacy() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(repo, "new.go")
	if err := os.WriteFile(newPath, []byte("package main\n\nfunc added() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	findings := []model.Finding{
		{RuleID: "OLD_FINDING", RelFile: "legacy.go", File: legacyPath, Line: 4},
		{RuleID: "NEW_IN_MODIFIED", RelFile: "legacy.go", File: legacyPath, Line: 10},
		{RuleID: "NEW_UNTRACKED", RelFile: "new.go", File: newPath, Line: 3},
	}

	got, err := FilterChangedSince(context.Background(), repo, "HEAD", findings)
	if err != nil {
		t.Fatalf("FilterChangedSince: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 findings on changed/untracked lines, got %d: %+v", len(got), got)
	}
	if got[0].RuleID != "NEW_IN_MODIFIED" || got[1].RuleID != "NEW_UNTRACKED" {
		t.Fatalf("unexpected filtered findings: %+v", got)
	}
}
