package analyzer

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanAllExampleProjects(t *testing.T) {
	cases := []struct {
		name               string
		dir                string
		minPackages        int
		wantPaddingStructs []string
		wantRules          []string
		wantZeroFindings   bool
		wantZeroPadding    bool
		minSpawns          int
	}{
		{
			name:               "leaky-app",
			dir:                filepath.Join("..", "..", "examples", "leaky-app"),
			minPackages:        1,
			wantPaddingStructs: []string{"BadEvent"},
			wantRules: []string{
				"GOROUTINE_UNBOUNDED_LOOP",
				"GOROUTINE_NO_CANCEL",
				"GOROUTINE_MISSING_CANCEL",
				"GOROUTINE_WG_ADD_IN_GO",
				"MEMORY_TIME_AFTER_IN_LOOP",
				"MEMORY_DEFER_IN_LOOP",
				"RESOURCE_UNCLOSED_TICKER",
				"MEMORY_LOOP_STRING_CONCAT",
				"MEMORY_LOOP_SLICE_APPEND_NO_CAP",
			},
			minSpawns: 1,
		},
		{
			name:               "http-api-service",
			dir:                filepath.Join("..", "..", "examples", "http-api-service"),
			minPackages:        3,
			wantPaddingStructs: []string{"CacheEntry"},
			wantRules: []string{
				"GOROUTINE_NO_CANCEL",
				"RESOURCE_UNCLOSED_TICKER",
				"MEMORY_LOOP_STRING_CONCAT",
				"MEMORY_DEFER_IN_LOOP",
				"GOROUTINE_MISSING_CANCEL",
				"GOROUTINE_UNBOUNDED_LOOP",
				"MEMORY_TIME_AFTER_IN_LOOP",
				"GOROUTINE_WG_ADD_IN_GO",
				"MEMORY_UNBOUNDED_READALL",
				"RESOURCE_UNCLOSED_HTTP_BODY",
				"MEMORY_SUBSLICE_RETENTION",
				"MEMORY_UNBOUNDED_MAP_GROWTH",
			},
			minSpawns: 3,
		},
		{
			name:               "stream-pipeline",
			dir:                filepath.Join("..", "..", "examples", "stream-pipeline"),
			minPackages:        1,
			wantPaddingStructs: []string{"Record", "MetricSample"},
			wantRules: []string{
				"GOROUTINE_UNBOUNDED_LOOP",
				"GOROUTINE_NO_CANCEL",
				"MEMORY_LOOP_SLICE_APPEND_NO_CAP",
			},
			minSpawns: 2,
		},
		{
			name:             "clean-service",
			dir:              filepath.Join("..", "..", "examples", "clean-service"),
			minPackages:      1,
			wantZeroFindings: true,
			wantZeroPadding:  true,
			minSpawns:        1,
		},
		{
			name:               "oom-incident-lab",
			dir:                filepath.Join("..", "..", "examples", "oom-incident-lab"),
			minPackages:        1,
			wantPaddingStructs: []string{"IncidentRecord"},
			wantRules: []string{
				"OOM_MISSING_MEMLIMIT",
				"MEMORY_UNBOUNDED_READALL",
				"RESOURCE_UNCLOSED_HTTP_BODY",
				"MEMORY_UNBOUNDED_MAP_GROWTH",
				"MEMORY_SUBSLICE_RETENTION",
				"GOROUTINE_UNBOUNDED_LOOP",
				"GOROUTINE_NO_CANCEL",
				"GOROUTINE_MISSING_CANCEL",
				"OOM_DECOMPRESSION_BOMB",
				"RESOURCE_UNCLOSED_SQL_ROWS",
				"OOM_HTTP_NO_TIMEOUT",
				"MEMORY_SYNC_POOL_OVERSIZED_PUT",
				"OOM_REGEXP_COMPILE_DYNAMIC",
			},
			minSpawns: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := Scan(context.Background(), ScanOptions{
				TargetDir: tc.dir,
				Pattern:   "./...",
			})
			if err != nil {
				t.Fatalf("Scan(%s) failed: %v", tc.name, err)
			}
			if len(rep.Errors) > 0 {
				t.Fatalf("Scan(%s) returned errors: %v", tc.name, rep.Errors)
			}
			if rep.Summary.AnalyzedPackages < tc.minPackages {
				t.Errorf("expected >= %d packages, got %d", tc.minPackages, rep.Summary.AnalyzedPackages)
			}
			if len(rep.GoroutineSpawns) < tc.minSpawns {
				t.Errorf("expected >= %d goroutine spawns, got %d", tc.minSpawns, len(rep.GoroutineSpawns))
			}

			if tc.wantZeroPadding && len(rep.PaddingIssues) != 0 {
				t.Errorf("expected 0 padding issues, got %+v", rep.PaddingIssues)
			}
			var gotPadding []string
			for _, p := range rep.PaddingIssues {
				gotPadding = append(gotPadding, p.StructName)
			}
			for _, want := range tc.wantPaddingStructs {
				if !slices.Contains(gotPadding, want) {
					t.Errorf("expected padding struct %s, got %v", want, gotPadding)
				}
			}

			if tc.wantZeroFindings && len(rep.Findings) != 0 {
				t.Errorf("expected 0 findings on %s, got %+v", tc.name, rep.Findings)
			}
			gotRules := make(map[string]bool)
			for _, f := range rep.Findings {
				gotRules[f.RuleID] = true
			}
			for _, rule := range tc.wantRules {
				if !gotRules[rule] {
					t.Errorf("expected rule %s on %s; got %v", rule, tc.name, gotRules)
				}
			}
		})
	}
}

func TestBenchAllExampleProjects(t *testing.T) {
	dirs := []string{
		filepath.Join("..", "..", "examples", "http-api-service"),
		filepath.Join("..", "..", "examples", "stream-pipeline"),
		filepath.Join("..", "..", "examples", "clean-service"),
		filepath.Join("..", "..", "examples", "oom-incident-lab"),
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			rep, err := RunBench(context.Background(), BenchOptions{
				TargetDir:    dir,
				Pattern:      "./...",
				BenchPattern: ".",
				BenchTime:    "80ms",
			})
			if err != nil {
				t.Fatalf("RunBench(%s) failed: %v", dir, err)
			}
			if len(rep.Errors) > 0 {
				t.Fatalf("RunBench(%s) errors: %v\n%s", dir, rep.Errors, rep.RawOutput)
			}
			if len(rep.Benchmarks) == 0 {
				t.Fatalf("expected benchmarks in %s", dir)
			}
			if len(rep.TopAllocSpace) == 0 {
				t.Fatalf("expected TopAllocSpace in %s", dir)
			}
		})
	}
}
