package analyzer

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JAICHANGPARK/godori/internal/model"
	"github.com/google/pprof/profile"
)

var hexAddrRe = regexp.MustCompile(`0x[0-9a-fA-F]+`)

const maxPprofTextBytes = 64 << 20 // 64 MiB cap for text pprof dumps

// PprofOptions configures live or offline pprof analysis and OOM risk thresholds.
type PprofOptions struct {
	ForceGC       bool
	MemLimitBytes int64
}

// AnalyzeLivePprof fetches heap, goroutine, and Go 1.27 goroutineleak profiles
// from a live net/http/pprof server and returns a structured PprofReport.
func AnalyzeLivePprof(ctx context.Context, baseURL string) (*model.PprofReport, error) {
	return AnalyzeLivePprofWithOptions(ctx, baseURL, PprofOptions{})
}

// AnalyzeLivePprofWithOptions fetches live pprof profiles with optional GC forcing
// and OOM risk evaluation against MemLimitBytes.
func AnalyzeLivePprofWithOptions(ctx context.Context, baseURL string, opts PprofOptions) (*model.PprofReport, error) {
	pprofBase := normalizePprofBase(baseURL)
	client := &http.Client{Timeout: 10 * time.Second}

	report := &model.PprofReport{
		Source:      pprofBase,
		Timestamp:   time.Now(),
		StateCounts: make(map[string]int),
	}

	heapURL := pprofBase + "/heap"
	heapTextURL := pprofBase + "/heap?debug=1"
	if opts.ForceGC {
		heapURL = pprofBase + "/heap?gc=1"
		heapTextURL = pprofBase + "/heap?debug=1&gc=1"
	}

	var (
		wg            sync.WaitGroup
		heapData      []byte
		heapErr       error
		heapTextData  []byte
		heapTextErr   error
		goroutineData []byte
		goroutineErr  error
		leakData      []byte
		leakStatus    int
		leakErr       error
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		heapData, _, heapErr = fetchURL(ctx, client, heapURL)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		heapTextData, _, heapTextErr = fetchURL(ctx, client, heapTextURL)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		goroutineData, _, goroutineErr = fetchURL(ctx, client, pprofBase+"/goroutine?debug=2")
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		leakData, leakStatus, leakErr = fetchURL(ctx, client, pprofBase+"/goroutineleak?debug=2")
	}()

	wg.Wait()

	if heapErr != nil {
		report.Errors = append(report.Errors, fmt.Sprintf("fetch heap: %v", heapErr))
	} else if len(heapData) > 0 {
		if err := populateHeapFromReader(report, bytes.NewReader(heapData)); err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("parse heap: %v", err))
		}
	}

	if heapTextErr == nil && len(heapTextData) > 0 {
		report.MemBlocks = ParseHeapMemStats(bytes.NewReader(heapTextData))
	}
	if report.MemBlocks != nil && opts.MemLimitBytes > 0 {
		report.MemBlocks.MemoryLimit = opts.MemLimitBytes
	}

	if goroutineErr != nil {
		report.Errors = append(report.Errors, fmt.Sprintf("fetch goroutine: %v", goroutineErr))
	} else if len(goroutineData) > 0 {
		clusters, stateCounts, total := ParseGoroutineDump(bytes.NewReader(goroutineData), false)
		report.GoroutineClusters = clusters
		report.StateCounts = stateCounts
		report.TotalGoroutines = total
	}

	if leakErr == nil && leakStatus == http.StatusOK {
		report.LeakProfileSupported = true
		leaks, _, _ := ParseGoroutineDump(bytes.NewReader(leakData), true)
		report.ConfirmedLeaks = leaks
	} else if leakStatus == http.StatusNotFound || leakStatus == http.StatusMethodNotAllowed {
		report.LeakProfileSupported = false
	} else if leakErr != nil {
		report.LeakProfileSupported = false
	}

	report.OOMRisk = EvaluateOOMRisk(report, opts.MemLimitBytes)
	return report, nil
}

// AnalyzeOfflinePprof parses local heap (.pprof) and/or goroutine (?debug=2 text) files.
func AnalyzeOfflinePprof(heapPath, goroutinePath string) (*model.PprofReport, error) {
	if heapPath == "" && goroutinePath == "" {
		return nil, fmt.Errorf("at least one of heapPath or goroutinePath is required")
	}

	source := cmp.Or(heapPath, goroutinePath)
	if heapPath != "" && goroutinePath != "" {
		source = heapPath + " + " + goroutinePath
	}

	report := &model.PprofReport{
		Source:      source,
		Timestamp:   time.Now(),
		StateCounts: make(map[string]int),
	}

	if heapPath != "" {
		f, err := os.Open(heapPath)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("open heap file: %v", err))
		} else {
			defer f.Close()
			if err := populateHeapFromReader(report, f); err != nil {
				report.Errors = append(report.Errors, fmt.Sprintf("parse heap file: %v", err))
			}
		}
	}

	if goroutinePath != "" {
		f, err := os.Open(goroutinePath)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("open goroutine file: %v", err))
		} else {
			defer f.Close()
			clusters, stateCounts, total := ParseGoroutineDump(f, false)
			report.GoroutineClusters = clusters
			report.StateCounts = stateCounts
			report.TotalGoroutines = total
		}
	}

	return report, nil
}

// DiffLivePprof takes two snapshots separated by interval and computes growing heap & goroutine deltas.
func DiffLivePprof(ctx context.Context, baseURL string, interval time.Duration) (*model.PprofDiffReport, error) {
	return DiffLivePprofWithOptions(ctx, baseURL, interval, PprofOptions{})
}

// DiffLivePprofWithOptions takes two snapshots separated by interval and computes
// growing heap & goroutine deltas plus OOM risk assessment.
func DiffLivePprofWithOptions(ctx context.Context, baseURL string, interval time.Duration, opts PprofOptions) (*model.PprofDiffReport, error) {
	if interval <= 0 {
		interval = 2 * time.Second
	}

	before, err := AnalyzeLivePprofWithOptions(ctx, baseURL, opts)
	if err != nil {
		return nil, err
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(interval):
	}

	after, err := AnalyzeLivePprofWithOptions(ctx, baseURL, opts)
	if err != nil {
		return nil, err
	}

	return ComputePprofDiffWithLimit(before, after, interval, opts.MemLimitBytes), nil
}

// TrendLivePprof collects multiple pprof snapshots separated by interval and
// performs linear-regression leak trend and OOM ETA analysis.
func TrendLivePprof(ctx context.Context, baseURL string, samples int, interval time.Duration, opts PprofOptions) (*model.PprofDiffReport, error) {
	if samples <= 2 {
		return DiffLivePprofWithOptions(ctx, baseURL, interval, opts)
	}
	if interval <= 0 {
		interval = 2 * time.Second
	}

	snapshots := make([]*model.PprofReport, 0, samples)
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for i := range samples {
		snap, err := AnalyzeLivePprofWithOptions(ctx, baseURL, opts)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snap)
		if i+1 < samples {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(interval)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return ComputePprofTrend(snapshots, interval, opts.MemLimitBytes), nil
}

// ComputePprofTrend computes a diff and linear-regression OOM trend across multiple snapshots.
func ComputePprofTrend(snapshots []*model.PprofReport, interval time.Duration, memLimitBytes int64) *model.PprofDiffReport {
	if len(snapshots) == 0 {
		return nil
	}
	if len(snapshots) == 1 {
		return ComputePprofDiffWithLimit(snapshots[0], snapshots[0], interval, memLimitBytes)
	}
	totalSpan := interval * time.Duration(len(snapshots)-1)
	if totalSpan <= 0 {
		totalSpan = time.Second
	}
	diff := ComputePprofDiffWithLimit(snapshots[0], snapshots[len(snapshots)-1], totalSpan, memLimitBytes)

	// Recompute OOMRisk using multi-sample linear regression to avoid false alarms on transient spikes.
	risk := EvaluateOOMRisk(snapshots[len(snapshots)-1], memLimitBytes)
	if risk == nil {
		return diff
	}
	risk.SampleCount = len(snapshots)

	n := float64(len(snapshots))
	dtSec := interval.Seconds()
	if dtSec <= 0 {
		dtSec = 1
	}

	var sumX, sumY, sumXX, sumXY float64
	incSteps := 0
	totalSteps := len(snapshots) - 1
	var prevMem int64
	for i, s := range snapshots {
		x := float64(i) * dtSec
		mem := EffectiveMemoryBytes(s)
		y := float64(mem)
		sumX += x
		sumY += y
		sumXX += x * x
		sumXY += x * y
		if i > 0 && mem > prevMem {
			incSteps++
		}
		prevMem = mem
	}

	denom := n*sumXX - sumX*sumX
	var slope float64
	if denom > 0 {
		slope = (n*sumXY - sumX*sumY) / denom
	}
	risk.GrowthBytesPerSec = slope
	risk.MonotonicGrowth = incSteps == totalSteps && slope > 0

	switch {
	case risk.MonotonicGrowth:
		risk.TrendConfidence = "high"
	case totalSteps > 0 && float64(incSteps)/float64(totalSteps) >= 0.66 && slope > 0:
		risk.TrendConfidence = "medium"
	default:
		risk.TrendConfidence = "low"
	}

	if memLimitBytes > 0 && slope > 0 && risk.TrendConfidence != "low" && risk.CurrentUsageBytes < memLimitBytes {
		eta := float64(memLimitBytes-risk.CurrentUsageBytes) / slope
		risk.EstimatedOOMSeconds = eta
		switch {
		case eta <= 300:
			risk.Level = escalateRiskLevel(risk.Level, "critical")
			risk.Reasons = append(risk.Reasons, fmt.Sprintf("projected OOM in %.0fs (%s trend confidence across %d samples)", eta, risk.TrendConfidence, len(snapshots)))
		case eta <= 1800:
			risk.Level = escalateRiskLevel(risk.Level, "warn")
			risk.Reasons = append(risk.Reasons, fmt.Sprintf("projected OOM in %.0fs (%s trend confidence across %d samples)", eta, risk.TrendConfidence, len(snapshots)))
		}
	}

	if diff.TotalGoroutineDelta > 0 && diff.TotalInuseBytesDelta > 0 && risk.TrendConfidence != "low" {
		risk.Level = escalateRiskLevel(risk.Level, "warn")
		risk.Reasons = append(risk.Reasons, fmt.Sprintf("sustained goroutine (%+d) and heap (%+d B) growth across %d samples", diff.TotalGoroutineDelta, diff.TotalInuseBytesDelta, len(snapshots)))
	}

	diff.OOMRisk = risk
	return diff
}

// ComputePprofDiff computes heap and goroutine growth deltas between two PprofReports.
func ComputePprofDiff(before, after *model.PprofReport, interval time.Duration) *model.PprofDiffReport {
	return ComputePprofDiffWithLimit(before, after, interval, 0)
}

// ComputePprofDiffWithLimit computes heap and goroutine growth deltas and evaluates OOM risk.
func ComputePprofDiffWithLimit(before, after *model.PprofReport, interval time.Duration, memLimitBytes int64) *model.PprofDiffReport {
	diff := &model.PprofDiffReport{
		Source:               after.Source,
		IntervalSeconds:      interval.Seconds(),
		Before:               before,
		After:                after,
		TotalGoroutineDelta:  after.TotalGoroutines - before.TotalGoroutines,
		TotalInuseBytesDelta: after.TotalInuseBytes - before.TotalInuseBytes,
	}

	beforeHeap := make(map[string]model.ProfileFunc, len(before.TopInuseSpace))
	for _, fn := range before.TopInuseSpace {
		beforeHeap[fn.Function] = fn
	}
	for _, fn := range after.TopInuseSpace {
		prev := beforeHeap[fn.Function]
		delta := fn.CumBytes - prev.CumBytes
		if delta != 0 {
			diff.GrowingHeap = append(diff.GrowingHeap, model.HeapDelta{
				Function:    fn.Function,
				File:        fn.File,
				Line:        fn.Line,
				BeforeBytes: prev.CumBytes,
				AfterBytes:  fn.CumBytes,
				DeltaBytes:  delta,
			})
		}
	}
	slices.SortFunc(diff.GrowingHeap, func(a, b model.HeapDelta) int {
		return cmp.Compare(b.DeltaBytes, a.DeltaBytes)
	})

	beforeG := make(map[string]model.GoroutineCluster, len(before.GoroutineClusters))
	for _, c := range before.GoroutineClusters {
		beforeG[c.Signature] = c
	}
	for _, c := range after.GoroutineClusters {
		prev := beforeG[c.Signature]
		delta := c.Count - prev.Count
		if delta != 0 {
			diff.GrowingGoroutines = append(diff.GrowingGoroutines, model.GoroutineDelta{
				Signature:   c.Signature,
				State:       c.State,
				BeforeCount: prev.Count,
				AfterCount:  c.Count,
				DeltaCount:  delta,
				Stack:       c.Stack,
			})
		}
	}
	slices.SortFunc(diff.GrowingGoroutines, func(a, b model.GoroutineDelta) int {
		return cmp.Compare(b.DeltaCount, a.DeltaCount)
	})

	diff.OOMRisk = EvaluateDiffOOMRisk(diff, memLimitBytes)
	return diff
}

// ParseGoroutineDump parses a Go runtime `?debug=2` goroutine stack dump into
// clustered stack groups and per-state counts.
func ParseGoroutineDump(r io.Reader, markConfirmedLeak bool) (clusters []model.GoroutineCluster, stateCounts map[string]int, total int) {
	data, err := io.ReadAll(io.LimitReader(r, maxPprofTextBytes))
	if err != nil {
		return nil, map[string]int{}, 0
	}

	stateCounts = make(map[string]int)
	clusterMap := make(map[string]*model.GoroutineCluster)

	blocks := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n\n")
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		lines := strings.Split(block, "\n")
		header := strings.TrimSpace(lines[0])
		id, state, waitMin, ok := parseGoroutineHeader(header)
		if !ok {
			continue
		}

		total++
		stateCounts[state]++

		rawStack := lines[1:]
		normStack := normalizeStack(rawStack)
		sig := state + "|" + strings.Join(normStack, "\n")

		c, exists := clusterMap[sig]
		if !exists {
			c = &model.GoroutineCluster{
				Signature:       sig,
				State:           state,
				Stack:           normStack,
				IsConfirmedLeak: markConfirmedLeak,
			}
			clusterMap[sig] = c
		}
		c.Count++
		c.MaxWaitMinutes = max(c.MaxWaitMinutes, waitMin)
		if len(c.SampleIDs) < 5 {
			c.SampleIDs = append(c.SampleIDs, id)
		}
	}

	clusters = make([]model.GoroutineCluster, 0, len(clusterMap))
	for _, c := range clusterMap {
		clusters = append(clusters, *c)
	}

	slices.SortFunc(clusters, func(a, b model.GoroutineCluster) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		if c := cmp.Compare(b.MaxWaitMinutes, a.MaxWaitMinutes); c != 0 {
			return c
		}
		return cmp.Compare(a.State, b.State)
	})

	return clusters, stateCounts, total
}

func parseGoroutineHeader(header string) (id int, state string, waitMin int, ok bool) {
	// Example: "goroutine 12 [chan receive, 3 minutes]:" or "goroutine 1 [running]:"
	rest, isG := strings.CutPrefix(header, "goroutine ")
	if !isG {
		return 0, "", 0, false
	}
	idStr, bracketPart, hasBracket := strings.Cut(rest, " [")
	if !hasBracket {
		return 0, "", 0, false
	}
	parsedID, err := strconv.Atoi(strings.TrimSpace(idStr))
	if err != nil {
		return 0, "", 0, false
	}
	inside, _, hasClose := strings.Cut(bracketPart, "]")
	if !hasClose {
		return 0, "", 0, false
	}

	statePart, waitPart, hasWait := strings.Cut(inside, ",")
	state = strings.TrimSpace(statePart)
	if hasWait {
		waitPart = strings.TrimSpace(waitPart)
		if numStr, _, okMin := strings.Cut(waitPart, " minute"); okMin {
			if m, err := strconv.Atoi(strings.TrimSpace(numStr)); err == nil {
				waitMin = m
			}
		}
	}
	return parsedID, state, waitMin, true
}

func normalizeStack(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" {
			continue
		}
		// Replace volatile pointer/argument hex addresses while preserving function & file:line.
		norm := hexAddrRe.ReplaceAllString(trimmed, "0x...")
		out = append(out, norm)
	}
	return out
}

func populateHeapFromReader(report *model.PprofReport, r io.Reader) error {
	prof, err := profile.Parse(r)
	if err != nil {
		return err
	}

	idxInuseObj, idxInuseSpace := findSampleIndices(prof, "inuse_objects", "inuse_space")
	idxAllocObj, idxAllocSpace := findSampleIndices(prof, "alloc_objects", "alloc_space")

	var totalInuse, totalAlloc int64
	for _, s := range prof.Sample {
		if idxInuseSpace >= 0 && idxInuseSpace < len(s.Value) {
			totalInuse += s.Value[idxInuseSpace]
		}
		if idxAllocSpace >= 0 && idxAllocSpace < len(s.Value) {
			totalAlloc += s.Value[idxAllocSpace]
		}
	}
	report.TotalInuseBytes = totalInuse
	report.TotalAllocBytes = totalAlloc

	if idxInuseSpace >= 0 {
		byFunc := aggregateProfileFuncs(prof, idxInuseSpace, idxInuseObj)
		report.TopInuseSpace = sortProfileFuncsByCumBytes(byFunc, 15)
		report.SizeClasses = extractSizeClassBuckets(prof, idxInuseSpace, idxInuseObj)
	}
	if idxAllocSpace >= 0 {
		byFunc := aggregateProfileFuncs(prof, idxAllocSpace, idxAllocObj)
		report.TopAllocSpace = sortProfileFuncsByCumBytes(byFunc, 15)
		if len(report.SizeClasses) == 0 {
			report.SizeClasses = extractSizeClassBuckets(prof, idxAllocSpace, idxAllocObj)
		}
	}
	return nil
}

// ParseHeapMemStats parses `# runtime.MemStats` footer lines from `/debug/pprof/heap?debug=1`.
func ParseHeapMemStats(r io.Reader) *model.RuntimeMemBlocks {
	data, err := io.ReadAll(io.LimitReader(r, maxPprofTextBytes))
	if err != nil {
		return nil
	}
	var m model.RuntimeMemBlocks
	found := false
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		afterHash, ok := strings.CutPrefix(trimmed, "# ")
		if !ok {
			continue
		}
		key, valStr, hasEq := strings.Cut(afterHash, "=")
		if !hasEq {
			continue
		}
		key = strings.TrimSpace(key)
		valStr = strings.TrimSpace(valStr)
		if key == "GCCPUFraction" {
			if fval, err := strconv.ParseFloat(valStr, 64); err == nil {
				m.GCCPUFraction = fval
				found = true
			}
			continue
		}
		val, err := strconv.ParseUint(valStr, 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "HeapAlloc":
			m.HeapAlloc = val
			found = true
		case "HeapInuse":
			m.HeapInuse = val
			found = true
		case "HeapIdle":
			m.HeapIdle = val
			found = true
		case "HeapReleased":
			m.HeapReleased = val
			found = true
		case "HeapSys":
			m.HeapSys = val
			found = true
		case "Sys":
			m.Sys = val
			found = true
		case "StackInuse":
			m.StackInuse = val
			found = true
		case "MSpanInuse":
			m.MSpanInuse = val
			found = true
		case "MCacheInuse":
			m.MCacheInuse = val
			found = true
		case "NextGC":
			m.NextGC = val
			found = true
		case "NumGC":
			m.NumGC = uint32(val)
			found = true
		case "PauseTotalNs":
			m.PauseTotalNs = val
			found = true
		}
	}
	if !found {
		return nil
	}
	return &m
}

func sortProfileFuncsByCumBytes(byFunc map[string]*model.ProfileFunc, limit int) []model.ProfileFunc {
	out := make([]model.ProfileFunc, 0, len(byFunc))
	for _, fn := range byFunc {
		out = append(out, *fn)
	}
	slices.SortFunc(out, func(a, b model.ProfileFunc) int {
		if c := cmp.Compare(b.CumBytes, a.CumBytes); c != 0 {
			return c
		}
		return cmp.Compare(b.FlatBytes, a.FlatBytes)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func normalizePprofBase(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.TrimRight(u, "/")
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "http://" + u
	}
	if !strings.HasSuffix(u, "/debug/pprof") {
		u += "/debug/pprof"
	}
	return u
}

func fetchURL(ctx context.Context, client *http.Client, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return body, resp.StatusCode, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	return body, resp.StatusCode, nil
}

// ParseByteSize parses GOMEMLIMIT-style byte sizes (e.g. "512MiB", "1.5GiB", "256MB").
func ParseByteSize(s string) (int64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, nil
	}
	upper := strings.ToUpper(trimmed)

	type unitDef struct {
		suffix string
		mult   float64
	}
	units := []unitDef{
		{"TIB", 1024 * 1024 * 1024 * 1024},
		{"TB", 1000 * 1000 * 1000 * 1000},
		{"T", 1024 * 1024 * 1024 * 1024},
		{"GIB", 1024 * 1024 * 1024},
		{"GB", 1000 * 1000 * 1000},
		{"G", 1024 * 1024 * 1024},
		{"MIB", 1024 * 1024},
		{"MB", 1000 * 1000},
		{"M", 1024 * 1024},
		{"KIB", 1024},
		{"KB", 1000},
		{"K", 1024},
		{"B", 1},
	}

	mult := 1.0
	numStr := upper
	for _, u := range units {
		if base, ok := strings.CutSuffix(upper, u.suffix); ok {
			numStr = strings.TrimSpace(base)
			mult = u.mult
			break
		}
	}

	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || val < 0 {
		return 0, fmt.Errorf("invalid byte size %q", s)
	}
	return int64(val * mult), nil
}

// EffectiveMemoryBytes returns the best available live memory footprint for OOM assessment.
func EffectiveMemoryBytes(rep *model.PprofReport) int64 {
	if rep == nil {
		return 0
	}
	if rep.MemBlocks != nil && rep.MemBlocks.HeapInuse > 0 {
		return int64(rep.MemBlocks.HeapInuse + rep.MemBlocks.StackInuse)
	}
	return rep.TotalInuseBytes
}

// EvaluateOOMRisk assesses OOM risk from a single pprof snapshot and optional memory limit.
func EvaluateOOMRisk(rep *model.PprofReport, memLimitBytes int64) *model.OOMRiskAssessment {
	if rep == nil {
		return nil
	}
	current := EffectiveMemoryBytes(rep)
	risk := &model.OOMRiskAssessment{
		Level:             "ok",
		MemoryLimitBytes:  memLimitBytes,
		CurrentUsageBytes: current,
	}

	if memLimitBytes > 0 {
		risk.UsagePercent = (float64(current) * 100.0) / float64(memLimitBytes)
		switch {
		case risk.UsagePercent >= 85.0:
			risk.Level = escalateRiskLevel(risk.Level, "critical")
			risk.Reasons = append(risk.Reasons, fmt.Sprintf("memory usage at %.1f%% of limit (>= 85%%)", risk.UsagePercent))
		case risk.UsagePercent >= 70.0:
			risk.Level = escalateRiskLevel(risk.Level, "warn")
			risk.Reasons = append(risk.Reasons, fmt.Sprintf("memory usage at %.1f%% of limit (>= 70%%)", risk.UsagePercent))
		}
	}

	if rep.MemBlocks != nil {
		risk.GCCPUFraction = rep.MemBlocks.GCCPUFraction
		switch {
		case rep.MemBlocks.GCCPUFraction >= 0.25:
			risk.Level = escalateRiskLevel(risk.Level, "critical")
			risk.Reasons = append(risk.Reasons, fmt.Sprintf("GC CPU thrashing at %.1f%% (>= 25%%)", rep.MemBlocks.GCCPUFraction*100))
		case rep.MemBlocks.GCCPUFraction >= 0.10:
			risk.Level = escalateRiskLevel(risk.Level, "warn")
			risk.Reasons = append(risk.Reasons, fmt.Sprintf("elevated GC CPU at %.1f%% (>= 10%%)", rep.MemBlocks.GCCPUFraction*100))
		}
	}

	if len(rep.ConfirmedLeaks) > 0 {
		risk.Level = escalateRiskLevel(risk.Level, "warn")
		risk.Reasons = append(risk.Reasons, fmt.Sprintf("%d confirmed goroutineleak cluster(s) retaining stacks/heap", len(rep.ConfirmedLeaks)))
	}

	return risk
}

// EvaluateDiffOOMRisk assesses OOM risk from a two-snapshot diff, including growth rate and ETA.
func EvaluateDiffOOMRisk(diff *model.PprofDiffReport, memLimitBytes int64) *model.OOMRiskAssessment {
	if diff == nil || diff.After == nil {
		return nil
	}
	risk := EvaluateOOMRisk(diff.After, memLimitBytes)
	if risk == nil {
		return nil
	}

	if diff.IntervalSeconds > 0 {
		risk.GrowthBytesPerSec = float64(diff.TotalInuseBytesDelta) / diff.IntervalSeconds
		if memLimitBytes > 0 && risk.GrowthBytesPerSec > 0 && risk.CurrentUsageBytes < memLimitBytes {
			eta := float64(memLimitBytes-risk.CurrentUsageBytes) / risk.GrowthBytesPerSec
			risk.EstimatedOOMSeconds = eta
			switch {
			case eta <= 300:
				risk.Level = escalateRiskLevel(risk.Level, "critical")
				risk.Reasons = append(risk.Reasons, fmt.Sprintf("projected OOM in %.0fs at current heap growth rate", eta))
			case eta <= 1800:
				risk.Level = escalateRiskLevel(risk.Level, "warn")
				risk.Reasons = append(risk.Reasons, fmt.Sprintf("projected OOM in %.0fs at current heap growth rate", eta))
			}
		}
	}

	if diff.TotalGoroutineDelta > 0 && diff.TotalInuseBytesDelta > 0 {
		risk.Level = escalateRiskLevel(risk.Level, "warn")
		risk.Reasons = append(risk.Reasons, fmt.Sprintf("simultaneous goroutine (%+d) and heap (%+d B) growth", diff.TotalGoroutineDelta, diff.TotalInuseBytesDelta))
	}

	return risk
}

func escalateRiskLevel(current, candidate string) string {
	rank := func(lvl string) int {
		switch lvl {
		case "critical":
			return 2
		case "warn":
			return 1
		default:
			return 0
		}
	}
	if rank(candidate) > rank(current) {
		return candidate
	}
	return current
}

// SaveLivePprofDump fetches raw /debug/pprof/heap and /debug/pprof/goroutine?debug=2
// snapshots from baseURL and saves timestamped files into dumpDir for offline analysis.
func SaveLivePprofDump(ctx context.Context, baseURL, dumpDir string, forceGC bool) (string, string, error) {
	if strings.TrimSpace(dumpDir) == "" {
		return "", "", fmt.Errorf("dump directory is empty")
	}
	if err := os.MkdirAll(dumpDir, 0o755); err != nil {
		return "", "", fmt.Errorf("create dump dir: %w", err)
	}
	base := normalizePprofBase(baseURL)
	client := &http.Client{Timeout: 10 * time.Second}

	heapURL := base + "/heap"
	if forceGC {
		heapURL += "?gc=1"
	}
	heapData, status, err := fetchURL(ctx, client, heapURL)
	if err != nil {
		return "", "", fmt.Errorf("fetch heap profile: %w", err)
	}
	if status != http.StatusOK {
		return "", "", fmt.Errorf("fetch heap profile: HTTP %d", status)
	}

	gData, gStatus, err := fetchURL(ctx, client, base+"/goroutine?debug=2")
	if err != nil {
		return "", "", fmt.Errorf("fetch goroutine profile: %w", err)
	}
	if gStatus != http.StatusOK {
		return "", "", fmt.Errorf("fetch goroutine profile: HTTP %d", gStatus)
	}

	stamp := time.Now().UTC().Format("20060102-150405.000")
	heapPath := filepath.Join(dumpDir, "heap-"+stamp+".pprof")
	gPath := filepath.Join(dumpDir, "goroutine-"+stamp+".txt")
	if err := os.WriteFile(heapPath, heapData, 0o644); err != nil {
		return "", "", fmt.Errorf("write heap dump: %w", err)
	}
	if err := os.WriteFile(gPath, gData, 0o644); err != nil {
		return heapPath, "", fmt.Errorf("write goroutine dump: %w", err)
	}
	return heapPath, gPath, nil
}
