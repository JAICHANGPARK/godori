package guidelines

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResolveGoVersion(t *testing.T) {
	if got := ResolveGoVersion("", "go1.24.3"); got != "1.24" {
		t.Fatalf("ResolveGoVersion override = %q, want 1.24", got)
	}

	tmp := t.TempDir()
	sub := filepath.Join(tmp, "internal", "svc")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/app\n\ngo 1.22.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(sub, "handler.go")
	if err := os.WriteFile(targetFile, []byte("package svc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := ResolveGoVersion(targetFile, ""); got != "1.22" {
		t.Fatalf("ResolveGoVersion from nested file = %q, want 1.22", got)
	}
}

func TestListByVersionAndCategory(t *testing.T) {
	items118 := List("1.18", "")
	for _, g := range items118 {
		if g.ID == "OOM_MISSING_MEMLIMIT" || g.ID == "RUNTIME_GOROUTINELEAK_PROFILE" {
			t.Fatalf("did not expect %s for Go 1.18", g.ID)
		}
	}

	items127 := List("1.27", "")
	if len(items127) != 16 {
		t.Fatalf("expected 16 guidelines for Go 1.27, got %d", len(items127))
	}

	oomOnly := List("1.27", "oom")
	if len(oomOnly) == 0 {
		t.Fatal("expected non-empty oom category")
	}
	for _, g := range oomOnly {
		if g.Category != "oom" {
			t.Fatalf("expected oom category, got %q (%s)", g.Category, g.ID)
		}
	}
	if !slices.ContainsFunc(oomOnly, func(g Guideline) bool { return g.ID == "MEMORY_UNBOUNDED_READALL" }) {
		t.Fatal("expected MEMORY_UNBOUNDED_READALL in oom category")
	}
}

func TestExplain(t *testing.T) {
	items, err := Explain([]string{"memory_unbounded_readall", "OOM_MISSING_MEMLIMIT"})
	if err != nil {
		t.Fatalf("Explain failed: %v", err)
	}
	if len(items) != 2 || items[0].ID != "MEMORY_UNBOUNDED_READALL" || items[1].ID != "OOM_MISSING_MEMLIMIT" {
		t.Fatalf("unexpected Explain output: %+v", items)
	}

	if _, err := Explain(nil); err == nil {
		t.Fatal("expected error for empty Explain args")
	}
	if _, err := Explain([]string{"NO_SUCH_RULE"}); err == nil {
		t.Fatal("expected error for unknown guideline ID")
	}
}
