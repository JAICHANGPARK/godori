package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestConfigAndInlineIgnoreSuppression(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/ignoretest\ngo 1.22\n")
	write(".godori.yaml", `
disable_rules:
  - MEMORY_SUBSLICE_RETENTION
exclude_paths:
  - ignored/
`)
	write("main.go", `package main

import (
	"io"
	"net/http"
)

// Suppressed by .godori.yaml disable_rules:
func sub(b []byte) []byte { return b[:4] }

// Suppressed by inline directive on line above:
func readOK(r *http.Request) ([]byte, error) {
	//godori:ignore MEMORY_UNBOUNDED_READALL -- bounded by upstream proxy
	return io.ReadAll(r.Body)
}

// Not suppressed:
func readBad(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

func main() {}
`)
	write("ignored/bad.go", `package ignored

import "io"
import "net/http"

func readIgnored(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}
`)

	rep, err := Scan(context.Background(), ScanOptions{TargetDir: dir, Pattern: "./...", Fast: true})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if rep.Summary.SuppressedCount != 3 {
		t.Fatalf("expected SuppressedCount=3 (disable_rules + inline + exclude_paths), got %d (findings=%+v)",
			rep.Summary.SuppressedCount, rep.Findings)
	}
	if len(rep.Findings) != 1 || rep.Findings[0].RuleID != "MEMORY_UNBOUNDED_READALL" || rep.Findings[0].RelFile != "main.go" {
		t.Fatalf("expected only 1 unsuppressed MEMORY_UNBOUNDED_READALL in main.go, got %+v", rep.Findings)
	}
}

func TestInterproceduralGoroutineAndHTTPBody(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/interproc\ngo 1.22\n")
	write("main.go", `package main

import (
	"context"
	"io"
	"net/http"
)

func badWorker(ch <-chan int) {
	for {
		<-ch
	}
}

func goodWorker(ctx context.Context, ch <-chan int) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
		}
	}
}

func startWorkers(ctx context.Context, ch <-chan int) {
	go badWorker(ch)
	go goodWorker(ctx, ch)
}

func closeHelper(r *http.Response) {
	defer r.Body.Close()
	_, _ = io.Copy(io.Discard, r.Body)
}

func leakHelper(r *http.Response) {
	_, _ = io.Copy(io.Discard, r.Body)
}

func callHTTP(url string) error {
	respOK, err := http.Get(url)
	if err != nil {
		return err
	}
	closeHelper(respOK)

	respLeak, err := http.Get(url)
	if err != nil {
		return err
	}
	leakHelper(respLeak)
	return nil
}

func main() {}
`)

	rep, err := Scan(context.Background(), ScanOptions{TargetDir: dir, Pattern: "./...", Fast: true})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	noCancelCount := 0
	unclosedCount := 0
	for _, f := range rep.Findings {
		switch f.RuleID {
		case "GOROUTINE_NO_CANCEL":
			noCancelCount++
		case "RESOURCE_UNCLOSED_HTTP_BODY":
			unclosedCount++
		}
	}
	if noCancelCount != 1 {
		t.Errorf("expected 1 interprocedural GOROUTINE_NO_CANCEL (badWorker only), got %d (%+v)", noCancelCount, rep.Findings)
	}
	if unclosedCount != 1 {
		t.Errorf("expected 1 interprocedural RESOURCE_UNCLOSED_HTTP_BODY (leakHelper only), got %d (%+v)", unclosedCount, rep.Findings)
	}
	_ = slices.ContainsFunc(rep.Findings, func(f model.Finding) bool { return f.RuleID == "GOROUTINE_NO_CANCEL" })
}
