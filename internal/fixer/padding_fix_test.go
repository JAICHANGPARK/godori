package fixer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func TestFixPaddingDryRunApplyVerifyAndRollback(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/fixtest\ngo 1.22\n")
	origSrc := `package fixtest

// BadEvent has wasted alignment padding.
type BadEvent struct {
	Active    bool   ` + "`json:\"active\"`" + ` // active flag
	ID        int64  ` + "`json:\"id\"`" + `
	Flag      bool   ` + "`json:\"flag\"`" + `
	Timestamp int64  ` + "`json:\"timestamp\"`" + `
	Code      byte   ` + "`json:\"code\"`" + `
	Payload   []byte ` + "`json:\"payload\"`" + `
	Retry     bool   ` + "`json:\"retry\"`" + `
}
`
	write("event.go", origSrc)
	write("event_test.go", `package fixtest

import (
	"testing"
	"unsafe"
)

func TestEventSize(t *testing.T) {
	ev := BadEvent{Active: true, ID: 7, Code: 'A'}
	if !ev.Active || ev.ID != 7 {
		t.Fatal("unexpected field values")
	}
	if unsafe.Sizeof(ev) != 48 {
		t.Fatalf("expected 48B after alignment fix, got %dB", unsafe.Sizeof(ev))
	}
}
`)

	// 1) DryRun does not modify event.go
	dryRep, err := FixPadding(context.Background(), FixOptions{TargetDir: dir, DryRun: true})
	if err != nil {
		t.Fatalf("DryRun FixPadding failed: %v", err)
	}
	if len(dryRep.AppliedFixes) != 1 || dryRep.TotalSavedBytes != 24 {
		t.Fatalf("expected 1 fix saving 24B, got %+v", dryRep)
	}
	afterDry, _ := os.ReadFile(filepath.Join(dir, "event.go"))
	if string(afterDry) != origSrc {
		t.Fatal("DryRun modified event.go")
	}

	// 2) Apply + Verify passes go test ./...
	applyRep, err := FixPadding(context.Background(), FixOptions{TargetDir: dir, Verify: true})
	if err != nil {
		t.Fatalf("Apply+Verify FixPadding failed: %v", err)
	}
	if !applyRep.Verified || applyRep.TotalSavedBytes != 24 {
		t.Fatalf("expected Verified=true and SavedBytes=24, got %+v", applyRep)
	}
	updatedSrc, _ := os.ReadFile(filepath.Join(dir, "event.go"))
	if !strings.Contains(string(updatedSrc), "`json:\"active\"`") || !strings.Contains(string(updatedSrc), "// active flag") {
		t.Fatalf("expected struct tags and inline comments preserved, got:\n%s", string(updatedSrc))
	}

	// 3) Rollback when verification fails
	write("event.go", origSrc)
	write("event_test.go", `package fixtest

import "testing"

func TestAlwaysFails(t *testing.T) {
	t.Fatal("intentional failure to verify rollback")
}
`)
	if _, err := FixPadding(context.Background(), FixOptions{TargetDir: dir, Verify: true}); err == nil {
		t.Fatal("expected error when verification test fails")
	}
	rolledBack, _ := os.ReadFile(filepath.Join(dir, "event.go"))
	if string(rolledBack) != origSrc {
		t.Fatalf("expected automatic rollback to restore original event.go, got:\n%s", string(rolledBack))
	}

	_ = unsafe.Sizeof(0)
}
