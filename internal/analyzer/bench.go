package analyzer

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JAICHANGPARK/godori/internal/model"
	"github.com/google/pprof/profile"
)

// BenchOptions configures a benchmark + memory profile execution.
type BenchOptions struct {
	TargetDir    string
	Pattern      string
	BenchPattern string
	BenchTime    string
}

// RunBench executes `go test -bench` with `-benchmem` and `-memprofile`,
// returning parsed benchmark metrics and top allocating functions.
func RunBench(ctx context.Context, opts BenchOptions) (*model.BenchReport, error) {
	start := time.Now()
	targetDir := opts.TargetDir
	if targetDir == "" {
		targetDir = "."
	}
	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, fmt.Errorf("resolve target dir: %w", err)
	}
	pattern := cmp.Or(opts.Pattern, "./...")
	benchPat := cmp.Or(opts.BenchPattern, ".")
	benchTime := cmp.Or(opts.BenchTime, "300ms")

	tmpDir, err := os.MkdirTemp("", "godori-bench-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	report := &model.BenchReport{
		TargetDir:    absDir,
		Pattern:      pattern,
		BenchPattern: benchPat,
	}

	pkgTargets, listErr := listTestPackages(ctx, absDir, pattern)
	if listErr != nil || len(pkgTargets) == 0 {
		pkgTargets = []string{pattern}
	}

	var rawAll strings.Builder
	var profiles []*profile.Profile
	for idx, pkgPat := range pkgTargets {
		memProfPath := filepath.Join(tmpDir, fmt.Sprintf("mem-%d.pprof", idx))
		cmd := exec.CommandContext(
			ctx,
			"go", "test",
			"-run=^$",
			"-bench="+benchPat,
			"-benchmem",
			"-benchtime="+benchTime,
			"-memprofile="+memProfPath,
			pkgPat,
		)
		cmd.Dir = absDir

		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out

		if runErr := cmd.Run(); runErr != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("go test -bench (%s) failed: %v", pkgPat, runErr))
		}
		rawAll.WriteString(out.String())
		report.Benchmarks = append(report.Benchmarks, parseBenchOutput(out.String())...)

		if f, openErr := os.Open(memProfPath); openErr == nil {
			if prof, parseErr := profile.Parse(f); parseErr == nil {
				profiles = append(profiles, prof)
			} else {
				report.Errors = append(report.Errors, fmt.Sprintf("parse %s: %v", filepath.Base(memProfPath), parseErr))
			}
			_ = f.Close()
		}
	}

	report.RawOutput = rawAll.String()
	if len(profiles) > 0 {
		merged, mergeErr := profile.Merge(profiles)
		if mergeErr != nil {
			merged = profiles[0]
		}
		report.TopAllocSpace, report.TopAllocObjects = extractTopAllocators(merged, 15)
		idxObj, idxSpace := findSampleIndices(merged, "alloc_objects", "alloc_space")
		if idxSpace < 0 && len(merged.SampleType) > 0 {
			idxSpace = len(merged.SampleType) - 1
		}
		report.SizeClasses = extractSizeClassBuckets(merged, idxSpace, idxObj)
	}

	report.DurationMS = time.Since(start).Milliseconds()
	return report, nil
}

func listTestPackages(ctx context.Context, absDir, pattern string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-f", `{{if or (gt (len .TestGoFiles) 0) (gt (len .XTestGoFiles) 0)}}{{.ImportPath}}{{end}}`, pattern)
	cmd.Dir = absDir
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	var pkgs []string
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			pkgs = append(pkgs, line)
		}
	}
	return pkgs, nil
}

func parseBenchOutput(raw string) []model.BenchItem {
	var items []model.BenchItem
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		iters, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		item := model.BenchItem{
			Name:       fields[0],
			Iterations: iters,
		}
		for i := 2; i+1 < len(fields); i += 2 {
			valStr, unit := fields[i], fields[i+1]
			switch unit {
			case "ns/op":
				if v, err := strconv.ParseFloat(valStr, 64); err == nil {
					item.NsPerOp = v
				}
			case "B/op":
				if v, err := strconv.ParseInt(valStr, 10, 64); err == nil {
					item.BytesPerOp = v
				}
			case "allocs/op":
				if v, err := strconv.ParseInt(valStr, 10, 64); err == nil {
					item.AllocsPerOp = v
				}
			}
		}
		items = append(items, item)
	}
	return items
}

func extractTopAllocators(prof *profile.Profile, limit int) (topSpace []model.ProfileFunc, topObjects []model.ProfileFunc) {
	if prof == nil {
		return nil, nil
	}
	idxObj, idxSpace := findSampleIndices(prof, "alloc_objects", "alloc_space")
	if idxSpace < 0 && len(prof.SampleType) > 0 {
		idxSpace = len(prof.SampleType) - 1
	}
	if idxObj < 0 && len(prof.SampleType) > 0 {
		idxObj = 0
	}

	byFunc := aggregateProfileFuncs(prof, idxSpace, idxObj)
	list := make([]model.ProfileFunc, 0, len(byFunc))
	for _, fn := range byFunc {
		list = append(list, *fn)
	}

	bySpace := slices.Clone(list)
	slices.SortFunc(bySpace, func(a, b model.ProfileFunc) int {
		if c := cmp.Compare(b.CumBytes, a.CumBytes); c != 0 {
			return c
		}
		return cmp.Compare(b.FlatBytes, a.FlatBytes)
	})
	if len(bySpace) > limit {
		bySpace = bySpace[:limit]
	}

	byObjects := slices.Clone(list)
	slices.SortFunc(byObjects, func(a, b model.ProfileFunc) int {
		if c := cmp.Compare(b.CumObjects, a.CumObjects); c != 0 {
			return c
		}
		return cmp.Compare(b.FlatObjects, a.FlatObjects)
	})
	if len(byObjects) > limit {
		byObjects = byObjects[:limit]
	}

	return bySpace, byObjects
}

func findSampleIndices(prof *profile.Profile, nameA, nameB string) (int, int) {
	idxA, idxB := -1, -1
	for i, st := range prof.SampleType {
		switch st.Type {
		case nameA:
			idxA = i
		case nameB:
			idxB = i
		}
	}
	return idxA, idxB
}

func aggregateProfileFuncs(prof *profile.Profile, idxBytes, idxObjs int) map[string]*model.ProfileFunc {
	byFunc := make(map[string]*model.ProfileFunc)
	for _, s := range prof.Sample {
		var bytesVal, objsVal int64
		if idxBytes >= 0 && idxBytes < len(s.Value) {
			bytesVal = s.Value[idxBytes]
		}
		if idxObjs >= 0 && idxObjs < len(s.Value) {
			objsVal = s.Value[idxObjs]
		}
		if bytesVal == 0 && objsVal == 0 {
			continue
		}

		seenInSample := make(map[string]bool)
		isLeaf := true
		for _, loc := range s.Location {
			for _, line := range loc.Line {
				if line.Function == nil {
					continue
				}
				fnName := line.Function.Name
				entry, ok := byFunc[fnName]
				if !ok {
					entry = &model.ProfileFunc{
						Function: fnName,
						File:     line.Function.Filename,
						Line:     int(line.Line),
					}
					byFunc[fnName] = entry
				}
				if isLeaf {
					entry.FlatBytes += bytesVal
					entry.FlatObjects += objsVal
					isLeaf = false
				}
				if !seenInSample[fnName] {
					seenInSample[fnName] = true
					entry.CumBytes += bytesVal
					entry.CumObjects += objsVal
				}
			}
		}
	}
	return byFunc
}

func extractSizeClassBuckets(prof *profile.Profile, idxBytes, idxObjs int) []model.SizeClassBucket {
	if prof == nil {
		return nil
	}
	buckets := []model.SizeClassBucket{
		{Class: "<=64B (tiny/small)"},
		{Class: "65B-4KB (medium)"},
		{Class: "4KB-32KB (large)"},
		{Class: ">32KB (huge span)"},
	}

	var totalBytes int64
	for _, s := range prof.Sample {
		var bVal, oVal int64
		if idxBytes >= 0 && idxBytes < len(s.Value) {
			bVal = s.Value[idxBytes]
		}
		if idxObjs >= 0 && idxObjs < len(s.Value) {
			oVal = s.Value[idxObjs]
		}
		if bVal <= 0 {
			continue
		}
		if oVal <= 0 {
			oVal = 1
		}
		avgSize := bVal / oVal
		var idx int
		switch {
		case avgSize <= 64:
			idx = 0
		case avgSize <= 4096:
			idx = 1
		case avgSize <= 32768:
			idx = 2
		default:
			idx = 3
		}
		buckets[idx].Bytes += bVal
		buckets[idx].Objects += oVal
		totalBytes += bVal
	}

	if totalBytes == 0 {
		return nil
	}
	for i := range buckets {
		buckets[i].SharePercent = float64(buckets[i].Bytes) * 100.0 / float64(totalBytes)
	}
	return buckets
}
