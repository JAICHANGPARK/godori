package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestAnalyzeStaticLeakyApp(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "leaky-app")
	report, err := Scan(context.Background(), ScanOptions{
		TargetDir: dir,
		Pattern:   "./...",
	})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	if len(report.GoroutineSpawns) == 0 {
		t.Fatal("expected goroutine spawns in leaky-app")
	}

	gotRules := make(map[string]bool)
	for _, f := range report.Findings {
		gotRules[f.RuleID] = true
	}

	expected := []string{
		"GOROUTINE_UNBOUNDED_LOOP",
		"GOROUTINE_NO_CANCEL",
		"GOROUTINE_MISSING_CANCEL",
		"GOROUTINE_WG_ADD_IN_GO",
		"MEMORY_TIME_AFTER_IN_LOOP",
		"MEMORY_DEFER_IN_LOOP",
		"RESOURCE_UNCLOSED_TICKER",
		"MEMORY_LOOP_STRING_CONCAT",
		"MEMORY_LOOP_SLICE_APPEND_NO_CAP",
	}
	for _, rule := range expected {
		if !gotRules[rule] {
			t.Errorf("expected rule %s to fire on leaky-app; got rules: %v", rule, gotRules)
		}
	}
}

func TestAnalyzeStaticDetectsWaitGroupGo(t *testing.T) {
	if !goRuntimeAtLeast(1, 25) {
		t.Skip("sync.WaitGroup.Go requires Go 1.25+")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/wggo\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(`package main

import "sync"

func unboundedWaitGroupLoop(items []int) {
	var wg sync.WaitGroup
	for _, it := range items {
		wg.Go(func() {
			_ = it
		})
	}
	wg.Wait()
}

func main() {}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := Scan(context.Background(), ScanOptions{
		TargetDir: dir,
		Pattern:   "./...",
	})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	foundWGGo := false
	for _, s := range report.GoroutineSpawns {
		if s.HasWaitGroup && strings.HasPrefix(s.Target, "wg.Go(") {
			foundWGGo = true
			break
		}
	}
	if !foundWGGo {
		t.Fatalf("expected wg.Go spawns, got %+v", report.GoroutineSpawns)
	}
	if !slices.ContainsFunc(report.Findings, func(f model.Finding) bool { return f.RuleID == "GOROUTINE_UNBOUNDED_LOOP" }) {
		t.Fatalf("expected GOROUTINE_UNBOUNDED_LOOP for unbounded wg.Go loop")
	}
}

func goRuntimeAtLeast(wantMaj, wantMin int) bool {
	ver := strings.TrimPrefix(runtime.Version(), "go")
	parts := strings.Split(ver, ".")
	if len(parts) < 2 {
		return false
	}
	maj, err1 := strconv.Atoi(parts[0])
	minStr := parts[1]
	for i, r := range minStr {
		if r < '0' || r > '9' {
			minStr = minStr[:i]
			break
		}
	}
	minV, err2 := strconv.Atoi(minStr)
	if err1 != nil || err2 != nil {
		return false
	}
	return maj > wantMaj || (maj == wantMaj && minV >= wantMin)
}

func TestOOMStaticRulesAndLimiterAccuracy(t *testing.T) {
	dir := t.TempDir()
	writeTempFile := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	writeTempFile("go.mod", "module example.com/oomtest\ngo 1.22\n")
	writeTempFile("Dockerfile", "FROM golang:1.22\nCMD [\"/app\"]\n")
	writeTempFile("main.go", `package main

import (
	"bytes"
	"io"
	"net/http"
)

type cacheStore struct {
	unbounded map[string]string
	bounded   map[string]string
}

func badReadAll(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

func goodReadAll(r *http.Request) ([]byte, error) {
	limited := io.LimitReader(r.Body, 1024)
	return io.ReadAll(limited)
}

func goodBytesReadAll(b []byte) ([]byte, error) {
	return io.ReadAll(bytes.NewReader(b))
}

func badHTTPGet(url string) (int, error) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

func goodHTTPGet(url string) (int, error) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func badSubslice(raw []byte) []byte {
	return raw[:8]
}

func goodSubslice(raw []byte) []byte {
	return bytes.Clone(raw[:8])
}

func (c *cacheStore) writeMaps(k, v string) {
	c.unbounded[k] = v
	c.bounded[k] = v
	delete(c.bounded, k)
}

func unboundedChannelLoop(items []int, out chan<- int) {
	for _, it := range items {
		go func(v int) {
			out <- v
		}(it)
	}
}

func main() {}
`)

	report, err := Scan(context.Background(), ScanOptions{TargetDir: dir, Pattern: "./..."})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(report.Errors) > 0 {
		t.Fatalf("unexpected scan errors: %v", report.Errors)
	}

	counts := make(map[string]int)
	for _, f := range report.Findings {
		counts[f.RuleID]++
	}

	wantOne := []string{
		"MEMORY_UNBOUNDED_READALL",
		"RESOURCE_UNCLOSED_HTTP_BODY",
		"MEMORY_SUBSLICE_RETENTION",
		"MEMORY_UNBOUNDED_MAP_GROWTH",
		"OOM_MISSING_MEMLIMIT",
	}
	for _, rule := range wantOne {
		if counts[rule] != 1 {
			t.Errorf("expected exactly 1 finding for %s, got %d (all=%+v)", rule, counts[rule], report.Findings)
		}
	}
	if counts["GOROUTINE_UNBOUNDED_LOOP"] != 1 {
		t.Errorf("expected 1 GOROUTINE_UNBOUNDED_LOOP finding (non-sem send), got %d", counts["GOROUTINE_UNBOUNDED_LOOP"])
	}
}

func TestContainerMemLimitSuppressedByEnvOrCode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/memok\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM golang:1.22\nENV GOMEMLIMIT=512MiB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Scan(context.Background(), ScanOptions{TargetDir: dir, Pattern: "./..."})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(rep.Findings, func(f model.Finding) bool { return f.RuleID == "OOM_MISSING_MEMLIMIT" }) {
		t.Fatalf("did not expect OOM_MISSING_MEMLIMIT when GOMEMLIMIT is in Dockerfile")
	}

	// Now remove GOMEMLIMIT from Dockerfile, but call debug.SetMemoryLimit in Go code.
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM golang:1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nimport \"runtime/debug\"\nfunc main() { debug.SetMemoryLimit(512 << 20) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = Scan(context.Background(), ScanOptions{TargetDir: dir, Pattern: "./..."})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(rep.Findings, func(f model.Finding) bool { return f.RuleID == "OOM_MISSING_MEMLIMIT" }) {
		t.Fatalf("did not expect OOM_MISSING_MEMLIMIT when debug.SetMemoryLimit is called")
	}
}
