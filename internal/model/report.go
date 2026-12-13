// Package model defines the structured report types shared across analyzers,
// formatters, CLI, and TUI.
package model

import "time"

// CodeSnippet holds a small window of source lines around a diagnostic location.
type CodeSnippet struct {
	StartLine     int      `json:"startLine"`
	HighlightLine int      `json:"highlightLine"`
	Lines         []string `json:"lines"`
}

// EscapeItem represents a single compiler-reported heap escape diagnostic.
type EscapeItem struct {
	File     string       `json:"file"`
	RelFile  string       `json:"relFile"`
	Line     int          `json:"line"`
	Col      int          `json:"col"`
	Package  string       `json:"package,omitempty"`
	Expr     string       `json:"expr"`
	Category string       `json:"category"`
	Summary  string       `json:"summary"`
	Details  []string     `json:"details,omitempty"`
	Snippet  *CodeSnippet `json:"snippet,omitzero"`
}

// FieldLayout describes a single struct field's size, alignment, and offset.
type FieldLayout struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	Align  int64  `json:"align"`
	Offset int64  `json:"offset"`
}

// MemoryBlock represents a contiguous field or padding byte range inside a struct.
type MemoryBlock struct {
	Offset int64  `json:"offset"`
	Size   int64  `json:"size"`
	Kind   string `json:"kind"` // "field" or "padding"
	Label  string `json:"label"`
	Type   string `json:"type,omitempty"`
}

// PaddingIssue describes a struct's memory layout and optional padding optimization.
type PaddingIssue struct {
	Package        string        `json:"package"`
	StructName     string        `json:"structName"`
	File           string        `json:"file"`
	RelFile        string        `json:"relFile"`
	Line           int           `json:"line"`
	CurrentSize    int64         `json:"currentSize"`
	OptimalSize    int64         `json:"optimalSize"`
	SavedBytes     int64         `json:"savedBytes"`
	SavedPercent   float64       `json:"savedPercent"`
	CurrentFields  []FieldLayout `json:"currentFields"`
	OptimalFields  []FieldLayout `json:"optimalFields,omitempty"`
	CurrentBlocks  []MemoryBlock `json:"currentBlocks,omitempty"`
	OptimalBlocks  []MemoryBlock `json:"optimalBlocks,omitempty"`
	SuggestedOrder []string      `json:"suggestedOrder"`
	Snippet        *CodeSnippet  `json:"snippet,omitzero"`
}

// GoroutineSpawn represents a `go` statement discovered in source code.
type GoroutineSpawn struct {
	Package      string       `json:"package"`
	Caller       string       `json:"caller"`
	Target       string       `json:"target"`
	File         string       `json:"file"`
	RelFile      string       `json:"relFile"`
	Line         int          `json:"line"`
	InLoop       bool         `json:"inLoop,omitzero"`
	HasContext   bool         `json:"hasContext,omitzero"`
	HasWaitGroup bool         `json:"hasWaitGroup,omitzero"`
	HasLimiter   bool         `json:"hasLimiter,omitzero"`
	Snippet      *CodeSnippet `json:"snippet,omitzero"`
}

// Finding represents a static memory, goroutine, or resource-leak risk.
type Finding struct {
	RuleID     string       `json:"ruleId"`
	Severity   string       `json:"severity"`
	Category   string       `json:"category"`
	Title      string       `json:"title"`
	Message    string       `json:"message"`
	Suggestion string       `json:"suggestion"`
	Package    string       `json:"package"`
	File       string       `json:"file"`
	RelFile    string       `json:"relFile"`
	Line       int          `json:"line"`
	Snippet    *CodeSnippet `json:"snippet,omitzero"`
}

// ScanSummary aggregates counts and totals from a project scan.
type ScanSummary struct {
	TotalEscapes         int            `json:"totalEscapes"`
	EscapesByCategory    map[string]int `json:"escapesByCategory"`
	TotalPaddingStructs  int            `json:"totalPaddingStructs"`
	TotalSavedBytes      int64          `json:"totalSavedBytes"`
	TotalGoroutineSpawns int            `json:"totalGoroutineSpawns"`
	TotalFindings        int            `json:"totalFindings"`
	SuppressedCount      int            `json:"suppressedCount,omitempty"`
	FindingsBySeverity   map[string]int `json:"findingsBySeverity"`
	AnalyzedPackages     int            `json:"analyzedPackages"`
	DurationMS           int64          `json:"durationMs"`
}

// ScanReport is the full static + compiler analysis report for a Go project.
type ScanReport struct {
	TargetDir       string           `json:"targetDir"`
	Pattern         string           `json:"pattern"`
	GoVersion       string           `json:"goVersion"`
	Timestamp       time.Time        `json:"timestamp"`
	Summary         ScanSummary      `json:"summary"`
	Escapes         []EscapeItem     `json:"escapes"`
	PaddingIssues   []PaddingIssue   `json:"paddingIssues"`
	StructLayouts   []PaddingIssue   `json:"structLayouts,omitempty"`
	GoroutineSpawns []GoroutineSpawn `json:"goroutineSpawns"`
	Findings        []Finding        `json:"findings"`
	Errors          []string         `json:"errors,omitempty"`
}

// BenchItem represents a single `go test -bench` measurement.
type BenchItem struct {
	Name        string  `json:"name"`
	Iterations  int64   `json:"iterations"`
	NsPerOp     float64 `json:"nsPerOp"`
	BytesPerOp  int64   `json:"bytesPerOp"`
	AllocsPerOp int64   `json:"allocsPerOp"`
}

// ProfileFunc summarizes memory statistics for a function from a pprof profile.
type ProfileFunc struct {
	Function    string `json:"function"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitzero"`
	FlatBytes   int64  `json:"flatBytes,omitzero"`
	CumBytes    int64  `json:"cumBytes,omitzero"`
	FlatObjects int64  `json:"flatObjects,omitzero"`
	CumObjects  int64  `json:"cumObjects,omitzero"`
}

// SizeClassBucket groups heap object allocations by Go size-class range.
type SizeClassBucket struct {
	Class        string  `json:"class"`
	Bytes        int64   `json:"bytes"`
	Objects      int64   `json:"objects"`
	SharePercent float64 `json:"sharePercent"`
}

// RuntimeMemBlocks summarizes Go runtime heap and arena block statistics from MemStats.
type RuntimeMemBlocks struct {
	HeapAlloc     uint64  `json:"heapAlloc"`
	HeapInuse     uint64  `json:"heapInuse"`
	HeapIdle      uint64  `json:"heapIdle"`
	HeapReleased  uint64  `json:"heapReleased"`
	HeapSys       uint64  `json:"heapSys"`
	Sys           uint64  `json:"sys,omitzero"`
	StackInuse    uint64  `json:"stackInuse"`
	MSpanInuse    uint64  `json:"mspanInuse"`
	MCacheInuse   uint64  `json:"mcacheInuse"`
	NextGC        uint64  `json:"nextGc"`
	NumGC         uint32  `json:"numGc"`
	GCCPUFraction float64 `json:"gcCpuFraction,omitzero"`
	PauseTotalNs  uint64  `json:"pauseTotalNs,omitzero"`
	MemoryLimit   int64   `json:"memoryLimit,omitzero"`
}

// BenchReport holds benchmark results and parsed `-memprofile` hotspots.
type BenchReport struct {
	TargetDir       string            `json:"targetDir"`
	Pattern         string            `json:"pattern"`
	BenchPattern    string            `json:"benchPattern"`
	DurationMS      int64             `json:"durationMs"`
	Benchmarks      []BenchItem       `json:"benchmarks"`
	SizeClasses     []SizeClassBucket `json:"sizeClasses,omitempty"`
	TopAllocSpace   []ProfileFunc     `json:"topAllocSpace"`
	TopAllocObjects []ProfileFunc     `json:"topAllocObjects"`
	RawOutput       string            `json:"rawOutput,omitempty"`
	Errors          []string          `json:"errors,omitempty"`
}

// GoroutineCluster groups goroutines sharing a normalized stack trace and state.
type GoroutineCluster struct {
	Signature       string   `json:"signature"`
	State           string   `json:"state"`
	Count           int      `json:"count"`
	MaxWaitMinutes  int      `json:"maxWaitMinutes,omitzero"`
	SampleIDs       []int    `json:"sampleIds,omitempty"`
	Stack           []string `json:"stack"`
	IsConfirmedLeak bool     `json:"isConfirmedLeak,omitzero"`
}

// OOMRiskAssessment summarizes runtime OOM risk, memory limit headroom, and GC pressure.
type OOMRiskAssessment struct {
	Level               string   `json:"level"` // "ok", "warn", "critical"
	MemoryLimitBytes    int64    `json:"memoryLimitBytes,omitzero"`
	CurrentUsageBytes   int64    `json:"currentUsageBytes"`
	UsagePercent        float64  `json:"usagePercent,omitzero"`
	GCCPUFraction       float64  `json:"gcCpuFraction,omitzero"`
	GrowthBytesPerSec   float64  `json:"growthBytesPerSec,omitzero"`
	EstimatedOOMSeconds float64  `json:"estimatedOomSeconds,omitzero"`
	SampleCount         int      `json:"sampleCount,omitempty"`
	MonotonicGrowth     bool     `json:"monotonicGrowth,omitempty"`
	TrendConfidence     string   `json:"trendConfidence,omitempty"`
	Reasons             []string `json:"reasons,omitempty"`
}

// PprofReport summarizes live or offline heap, goroutine, and goroutineleak profiles.
type PprofReport struct {
	Source               string             `json:"source"`
	Timestamp            time.Time          `json:"timestamp"`
	TotalGoroutines      int                `json:"totalGoroutines"`
	StateCounts          map[string]int     `json:"stateCounts"`
	GoroutineClusters    []GoroutineCluster `json:"goroutineClusters"`
	LeakProfileSupported bool               `json:"leakProfileSupported"`
	ConfirmedLeaks       []GoroutineCluster `json:"confirmedLeaks"`
	MemBlocks            *RuntimeMemBlocks  `json:"memBlocks,omitzero"`
	SizeClasses          []SizeClassBucket  `json:"sizeClasses,omitempty"`
	TopInuseSpace        []ProfileFunc      `json:"topInuseSpace"`
	TopAllocSpace        []ProfileFunc      `json:"topAllocSpace"`
	TotalInuseBytes      int64              `json:"totalInuseBytes"`
	TotalAllocBytes      int64              `json:"totalAllocBytes"`
	OOMRisk              *OOMRiskAssessment `json:"oomRisk,omitzero"`
	Errors               []string           `json:"errors,omitempty"`
}

// HeapDelta records the change in in-use heap bytes for a function between two snapshots.
type HeapDelta struct {
	Function    string `json:"function"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitzero"`
	BeforeBytes int64  `json:"beforeBytes"`
	AfterBytes  int64  `json:"afterBytes"`
	DeltaBytes  int64  `json:"deltaBytes"`
}

// GoroutineDelta records the change in count for a goroutine cluster between two snapshots.
type GoroutineDelta struct {
	Signature   string   `json:"signature"`
	State       string   `json:"state"`
	BeforeCount int      `json:"beforeCount"`
	AfterCount  int      `json:"afterCount"`
	DeltaCount  int      `json:"deltaCount"`
	Stack       []string `json:"stack"`
}

// PprofDiffReport compares two pprof snapshots separated by an interval.
type PprofDiffReport struct {
	Source               string             `json:"source"`
	IntervalSeconds      float64            `json:"intervalSeconds"`
	Before               *PprofReport       `json:"before"`
	After                *PprofReport       `json:"after"`
	TotalGoroutineDelta  int                `json:"totalGoroutineDelta"`
	TotalInuseBytesDelta int64              `json:"totalInuseBytesDelta"`
	GrowingHeap          []HeapDelta        `json:"growingHeap"`
	GrowingGoroutines    []GoroutineDelta   `json:"growingGoroutines"`
	OOMRisk              *OOMRiskAssessment `json:"oomRisk,omitzero"`
}
