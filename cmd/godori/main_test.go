package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCmdInitCreatesConfigAndCIWorkflow(t *testing.T) {
	dir := t.TempDir()

	if err := cmdInit([]string{dir}); err != nil {
		t.Fatalf("cmdInit basic: %v", err)
	}
	cfgPath := filepath.Join(dir, ".godori.yaml")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read .godori.yaml: %v", err)
	}
	if !strings.Contains(string(data), "fail_on: high") {
		t.Fatalf("unexpected .godori.yaml:\n%s", data)
	}

	// Second run without --force should fail to avoid clobbering user config.
	if err := cmdInit([]string{dir}); err == nil {
		t.Fatalf("expected error when .godori.yaml already exists without --force")
	}

	// With --force --ci, should overwrite .godori.yaml and create .github/workflows/godori.yml.
	if err := cmdInit([]string{"--ci", "--force", dir}); err != nil {
		t.Fatalf("cmdInit --ci --force: %v", err)
	}
	wfPath := filepath.Join(dir, ".github", "workflows", "godori.yml")
	wfData, err := os.ReadFile(wfPath)
	if err != nil {
		t.Fatalf("read workflow: %v", err)
	}
	if !strings.Contains(string(wfData), "--changed-since") || !strings.Contains(string(wfData), "--format github") {
		t.Fatalf("unexpected workflow content:\n%s", wfData)
	}
}
