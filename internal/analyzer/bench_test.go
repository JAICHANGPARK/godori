package analyzer

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRunBenchLeakyApp(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "leaky-app")
	rep, err := RunBench(context.Background(), BenchOptions{
		TargetDir:    dir,
		Pattern:      "./...",
		BenchPattern: ".",
		BenchTime:    "100ms",
	})
	if err != nil {
		t.Fatalf("RunBench failed: %v", err)
	}
	if len(rep.Errors) > 0 {
		t.Fatalf("unexpected bench errors: %v\nraw:\n%s", rep.Errors, rep.RawOutput)
	}
	if len(rep.Benchmarks) < 2 {
		t.Fatalf("expected at least 2 benchmarks, got %d", len(rep.Benchmarks))
	}
	if len(rep.TopAllocSpace) == 0 {
		t.Fatalf("expected TopAllocSpace from memprofile, got 0")
	}
}
