package main

import (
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

	if err := cmdScan(t.Context(), []string{leakyDir, "--format", "json", "--out", outPath}); err != nil {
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

	err := cmdScan(t.Context(), []string{leakyDir, "--format", "json", "--out", outPath, "--fail-on", "high"})
	ee, ok := errors.AsType[*exitError](err)
	if !ok || ee.code != 3 {
		t.Fatalf("expected exitError code 3 on leaky-app, got %v", err)
	}

	if err := cmdScan(t.Context(), []string{cleanDir, "--format", "json", "--out", outPath, "--fail-on", "high"}); err != nil {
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
	err := cmdPprof(t.Context(), []string{srv.URL, "--format", "json", "--out", outPath, "--mem-limit", "512MiB", "--max-goroutines", "1"})
	ee, ok := errors.AsType[*exitError](err)
	if !ok || ee.code != 3 {
		t.Fatalf("expected exitError code 3 when goroutines > 1, got %v", err)
	}
}
