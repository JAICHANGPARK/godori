package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const starterGodoriYAML = `# godori configuration (OOM, memory leak, and goroutine guard)
# Docs: https://github.com/JAICHANGPARK/godori

# Fail CI when findings meet this severity: high | medium | low
fail_on: high

# Exclude generated or vendor paths (glob patterns supported)
exclude_paths:
  - vendor/**
  - mock/**
  - "**/*_pb.go"

# Disable specific rules project-wide if needed:
# disable_rules:
#   - MEMORY_LOOP_STRING_CONCAT
`

const starterGitHubWorkflow = `name: godori Memory & OOM Guard

on:
  pull_request:
  push:
    branches: [main, master]

jobs:
  godori:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Install godori
        run: go install github.com/JAICHANGPARK/godori/cmd/godori@latest
      - name: Run godori PR Guard
        run: |
          if [ "${{ github.event_name }}" = "pull_request" ]; then
            godori scan . --fast --changed-since "origin/${{ github.base_ref }}" --format github --fail-on high
          else
            godori scan . --fast --format github --fail-on high
          fi
`

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	withCI := fs.Bool("ci", false, "also generate .github/workflows/godori.yml for GitHub Actions PR annotations")
	force := fs.Bool("force", false, "overwrite existing config/workflow files if present")
	if err := parseFlagsPermissive(fs, args); err != nil {
		return err
	}

	dir := argOrDot(fs.Args())
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve directory: %w", err)
	}

	cfgPath := filepath.Join(absDir, ".godori.yaml")
	if err := writeInitFile(cfgPath, starterGodoriYAML, *force); err != nil {
		return err
	}
	fmt.Printf("created %s\n", cfgPath)

	if *withCI {
		wfPath := filepath.Join(absDir, ".github", "workflows", "godori.yml")
		if err := writeInitFile(wfPath, starterGitHubWorkflow, *force); err != nil {
			return err
		}
		fmt.Printf("created %s\n", wfPath)
	}
	return nil
}

func writeInitFile(path, content string, force bool) error {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s already exists (pass --force to overwrite)", path)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
