package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	httppprof "net/http/pprof"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFlagsPermissive(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fmtFlag := fs.String("format", "text", "")
	testsFlag := fs.Bool("tests", false, "")

	err := parseFlagsPermissive(fs, []string{"./examples/leaky-app", "--format", "json", "--tests"})
	if err != nil {
		t.Fatalf("parseFlagsPermissive failed: %v", err)
	}
	if *fmtFlag != "json" || !*testsFlag {
		t.Fatalf("unexpected flags: format=%s tests=%v", *fmtFlag, *testsFlag)
	}
	if len(fs.Args()) != 1 || fs.Args()[0] != "./examples/leaky-app" {
		t.Fatalf("unexpected positional args: %v", fs.Args())
	}
}

func TestCmdScanWithOutFile(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "report.json")
	leakyDir := filepath.Join("..", "..", "examples", "leaky-app")

	if err := cmdScan(context.Background(), []string{leakyDir, "--format", "json", "--out", outPath}); err != nil {
		t.Fatalf("cmdScan failed: %v", err)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file failed: %v", err)
	}
	if !strings.Contains(string(data), `"totalEscapes"`) {
		t.Fatalf("expected JSON report in %s, got:\n%s", outPath, string(data))
	}
}

func TestCmdScanFailOnGate(t *testing.T) {
	leakyDir := filepath.Join("..", "..", "examples", "leaky-app")
	cleanDir := filepath.Join("..", "..", "examples", "clean-service")
	outPath := filepath.Join(t.TempDir(), "report.json")

	err := cmdScan(context.Background(), []string{leakyDir, "--format", "json", "--out", outPath, "--fail-on", "high"})
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 3 {
		t.Fatalf("expected exitError code 3 on leaky-app, got %v", err)
	}

	if err := cmdScan(context.Background(), []string{cleanDir, "--format", "json", "--out", outPath, "--fail-on", "high"}); err != nil {
		t.Fatalf("expected nil on clean-service with --fail-on high, got %v", err)
	}
}

func TestCmdPprofGate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/heap", httppprof.Handler("heap").ServeHTTP)
	mux.HandleFunc("/debug/pprof/goroutine", httppprof.Handler("goroutine").ServeHTTP)
	mux.HandleFunc("/debug/pprof/goroutineleak", httppprof.Handler("goroutineleak").ServeHTTP)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "pprof.json")
	err := cmdPprof(context.Background(), []string{srv.URL, "--format", "json", "--out", outPath, "--mem-limit", "512MiB", "--max-goroutines", "1"})
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 3 {
		t.Fatalf("expected exitError code 3 when goroutines > 1, got %v", err)
	}
}

func TestCmdListAndExplain(t *testing.T) {
	tmpDir := t.TempDir()
	listOut := filepath.Join(tmpDir, "list.json")
	if err := cmdList(context.Background(), []string{"--go-version", "1.18", "--format", "json", "--out", listOut}); err != nil {
		t.Fatalf("cmdList failed: %v", err)
	}
	listBytes, err := os.ReadFile(listOut)
	if err != nil {
		t.Fatal(err)
	}
	listText := string(listBytes)
	if !strings.Contains(listText, `"goVersion": "1.18"`) || strings.Contains(listText, "OOM_MISSING_MEMLIMIT") {
		t.Fatalf("unexpected cmdList 1.18 output:\n%s", listText)
	}

	explainOut := filepath.Join(tmpDir, "explain.txt")
	if err := cmdExplain(context.Background(), []string{"--out", explainOut, "MEMORY_UNBOUNDED_READALL", "OOM_MISSING_MEMLIMIT"}); err != nil {
		t.Fatalf("cmdExplain failed: %v", err)
	}
	explainBytes, err := os.ReadFile(explainOut)
	if err != nil {
		t.Fatal(err)
	}
	explainText := string(explainBytes)
	if !strings.Contains(explainText, "# MEMORY_UNBOUNDED_READALL") || !strings.Contains(explainText, "Prefer:") {
		t.Fatalf("unexpected cmdExplain output:\n%s", explainText)
	}

	if err := cmdExplain(context.Background(), []string{"UNKNOWN_RULE"}); err == nil {
		t.Fatal("expected error for unknown rule in cmdExplain")
	}
}
