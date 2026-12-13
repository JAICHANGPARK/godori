package evals

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/JAICHANGPARK/godori/internal/analyzer"
	"github.com/JAICHANGPARK/godori/internal/guidelines"
	"github.com/JAICHANGPARK/godori/internal/model"
)

type ruleFixture struct {
	RuleID     string
	PosFiles   map[string]string
	NegFiles   map[string]string
}

type ruleMetrics struct {
	RuleID    string
	TP        int
	FP        int
	FN        int
	TN        int
	Precision float64
	Recall    float64
	F1        float64
	FPR       float64
}

type accuracySummary struct {
	Rows      []ruleMetrics
	TotalTP   int
	TotalFP   int
	TotalFN   int
	TotalTN   int
	Precision float64
	Recall    float64
	F1        float64
	FPR       float64
}

func allRuleFixtures() []ruleFixture {
	return []ruleFixture{
		{
			RuleID: "MEMORY_UNBOUNDED_READALL",
			PosFiles: map[string]string{
				"main.go": `package main

import (
	"io"
	"net/http"
)

func readBody(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"io"
	"net/http"
)

func readBody(r *http.Request) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r.Body, 1024))
}
`,
			},
		},
		{
			RuleID: "RESOURCE_UNCLOSED_HTTP_BODY",
			PosFiles: map[string]string{
				"main.go": `package main

import "net/http"

func fetchStatus(u string) (int, error) {
	resp, err := http.Get(u)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"net/http"
	"time"
)

func fetchStatus(u string) (int, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
`,
			},
		},
		{
			RuleID: "GOROUTINE_UNBOUNDED_LOOP",
			PosFiles: map[string]string{
				"main.go": `package main

func fanOut(items []int) {
	for _, x := range items {
		go func(v int) {
			_ = v
		}(x)
	}
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "context"

func fanOut(ctx context.Context, items []int) {
	sem := make(chan struct{}, 4)
	for _, x := range items {
		sem <- struct{}{}
		go func(v int) {
			defer func() { <-sem }()
			select {
			case <-ctx.Done():
				return
			default:
				_ = v
			}
		}(x)
	}
}
`,
			},
		},
		{
			RuleID: "GOROUTINE_NO_CANCEL",
			PosFiles: map[string]string{
				"main.go": `package main

func waitForever(ch <-chan int) {
	go func() {
		<-ch
	}()
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "context"

func waitWithCancel(ctx context.Context, ch <-chan int) {
	go func() {
		select {
		case <-ctx.Done():
		case <-ch:
		}
	}()
}
`,
			},
		},
		{
			RuleID: "GOROUTINE_MISSING_CANCEL",
			PosFiles: map[string]string{
				"main.go": `package main

import (
	"context"
	"time"
)

func startTimeout(parent context.Context) context.Context {
	ctx, _ := context.WithTimeout(parent, time.Second)
	return ctx
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"context"
	"time"
)

func startTimeout(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	return ctx.Err()
}
`,
			},
		},
		{
			RuleID: "GOROUTINE_WG_ADD_IN_GO",
			PosFiles: map[string]string{
				"main.go": `package main

import "sync"

func badWG() {
	var wg sync.WaitGroup
	go func() {
		wg.Add(1)
		defer wg.Done()
	}()
	wg.Wait()
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "sync"

func goodWG() {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
	}()
	wg.Wait()
}
`,
			},
		},
		{
			RuleID: "MEMORY_TIME_AFTER_IN_LOOP",
			PosFiles: map[string]string{
				"main.go": `package main

import (
	"context"
	"time"
)

func poll(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
			return
		}
	}
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"context"
	"time"
)

func poll(ctx context.Context) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			return
		}
	}
}
`,
			},
		},
		{
			RuleID: "OOM_MISSING_MEMLIMIT",
			PosFiles: map[string]string{
				"Dockerfile": "FROM golang:1.22\nCMD [\"/app\"]\n",
				"main.go":    "package main\nfunc main() {}\n",
			},
			NegFiles: map[string]string{
				"Dockerfile": "FROM golang:1.22\nENV GOMEMLIMIT=512MiB\nCMD [\"/app\"]\n",
				"main.go":    "package main\nfunc main() {}\n",
			},
		},
		{
			RuleID: "MEMORY_UNBOUNDED_MAP_GROWTH",
			PosFiles: map[string]string{
				"main.go": `package main

type store struct {
	items map[string]int
}

func (s *store) put(k string, v int) {
	s.items[k] = v
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

type store struct {
	items map[string]int
}

func (s *store) put(k string, v int) {
	if len(s.items) > 100 {
		delete(s.items, k)
	}
	s.items[k] = v
}
`,
			},
		},
		{
			RuleID: "MEMORY_SUBSLICE_RETENTION",
			PosFiles: map[string]string{
				"main.go": `package main

func header(raw []byte) []byte {
	return raw[:8]
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "bytes"

func header(raw []byte) []byte {
	return bytes.Clone(raw[:8])
}
`,
			},
		},
		{
			RuleID: "MEMORY_DEFER_IN_LOOP",
			PosFiles: map[string]string{
				"main.go": `package main

import "os"

func readFiles(paths []string) {
	for _, p := range paths {
		f, err := os.Open(p)
		if err == nil {
			defer f.Close()
		}
	}
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "os"

func readOne(p string) {
	f, err := os.Open(p)
	if err == nil {
		defer f.Close()
	}
}

func readFiles(paths []string) {
	for _, p := range paths {
		readOne(p)
	}
}
`,
			},
		},
		{
			RuleID: "RESOURCE_UNCLOSED_TICKER",
			PosFiles: map[string]string{
				"main.go": `package main

import "time"

func startTick() <-chan time.Time {
	t := time.NewTicker(time.Second)
	return t.C
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "time"

func runTick() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	<-t.C
}
`,
			},
		},
		{
			RuleID: "MEMORY_LOOP_STRING_CONCAT",
			PosFiles: map[string]string{
				"main.go": `package main

func joinItems(items []string) string {
	var out string
	for _, s := range items {
		out += s
	}
	return out
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "strings"

func joinItems(items []string) string {
	var b strings.Builder
	b.Grow(64)
	for _, s := range items {
		b.WriteString(s)
	}
	return b.String()
}
`,
			},
		},
		{
			RuleID: "MEMORY_LOOP_SLICE_APPEND_NO_CAP",
			PosFiles: map[string]string{
				"main.go": `package main

func collect(n int) []int {
	var out []int
	for i := 0; i < n; i++ {
		out = append(out, i)
	}
	return out
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

func collect(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, i)
	}
	return out
}
`,
			},
		},
		{
			RuleID: "OOM_DECOMPRESSION_BOMB",
			PosFiles: map[string]string{
				"main.go": `package main

import (
	"compress/gzip"
	"io"
)

func decompress(r io.Reader, dst io.Writer) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer zr.Close()
	_, err = io.Copy(dst, zr)
	return err
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"compress/gzip"
	"io"
)

func decompress(r io.Reader, dst io.Writer) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer zr.Close()
	_, err = io.Copy(dst, io.LimitReader(zr, 10<<20))
	return err
}
`,
			},
		},
		{
			RuleID: "RESOURCE_UNCLOSED_SQL_ROWS",
			PosFiles: map[string]string{
				"main.go": `package main

import (
	"context"
	"database/sql"
)

func countRows(ctx context.Context, db *sql.DB) (int, error) {
	rows, err := db.QueryContext(ctx, "SELECT 1")
	if err != nil {
		return 0, err
	}
	n := 0
	for rows.Next() {
		n++
	}
	return n, rows.Err()
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"context"
	"database/sql"
)

func countRows(ctx context.Context, db *sql.DB) (int, error) {
	rows, err := db.QueryContext(ctx, "SELECT 1")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n, rows.Err()
}
`,
			},
		},
		{
			RuleID: "OOM_HTTP_NO_TIMEOUT",
			PosFiles: map[string]string{
				"main.go": `package main

import "net/http"

func fetch(u string) error {
	resp, err := http.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"net/http"
	"time"
)

func fetch(u string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
`,
			},
		},
		{
			RuleID: "MEMORY_SYNC_POOL_OVERSIZED_PUT",
			PosFiles: map[string]string{
				"main.go": `package main

import (
	"bytes"
	"sync"
)

var pool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func writeBuf(data []byte) int {
	buf := pool.Get().(*bytes.Buffer)
	buf.Reset()
	buf.Write(data)
	n := buf.Len()
	buf.Reset()
	pool.Put(buf)
	return n
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import (
	"bytes"
	"sync"
)

var pool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func writeBuf(data []byte) int {
	buf := pool.Get().(*bytes.Buffer)
	buf.Reset()
	buf.Write(data)
	n := buf.Len()
	if buf.Cap() <= 64<<10 {
		buf.Reset()
		pool.Put(buf)
	}
	return n
}
`,
			},
		},
		{
			RuleID: "OOM_REGEXP_COMPILE_DYNAMIC",
			PosFiles: map[string]string{
				"main.go": `package main

import "regexp"

func matchUser(pat, s string) (bool, error) {
	re, err := regexp.Compile(pat)
	if err != nil {
		return false, err
	}
	return re.MatchString(s), nil
}
`,
			},
			NegFiles: map[string]string{
				"main.go": `package main

import "regexp"

var safeRe = regexp.MustCompile("^[a-z0-9]+$")

func matchUser(s string) bool {
	return safeRe.MatchString(s)
}
`,
			},
		},
		{
			RuleID: "OOM_RACE_FLAG_IN_DOCKERFILE",
			PosFiles: map[string]string{
				"Dockerfile": "FROM golang:1.22\nENV GOMEMLIMIT=512MiB\nRUN go build -race -o /app ./...\n",
				"main.go":    "package main\nfunc main() {}\n",
			},
			NegFiles: map[string]string{
				"Dockerfile": "FROM golang:1.22\nENV GOMEMLIMIT=512MiB\nRUN go build -o /app ./...\n",
				"main.go":    "package main\nfunc main() {}\n",
			},
		},
	}
}

func scanTempModule(t *testing.T, files map[string]string) *model.ScanReport {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/evalfixture\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	rep, err := analyzer.Scan(context.Background(), analyzer.ScanOptions{
		TargetDir: dir,
		Pattern:   "./...",
		Fast:      true,
	})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(rep.Errors) > 0 {
		t.Fatalf("Scan returned errors: %v", rep.Errors)
	}
	return rep
}

func calcRate(num, den int) float64 {
	if den == 0 {
		return 0
	}
	return float64(num) * 100.0 / float64(den)
}

func runRuleAccuracySuite(t *testing.T) accuracySummary {
	t.Helper()
	fixtures := allRuleFixtures()
	summary := accuracySummary{
		Rows: make([]ruleMetrics, 0, len(fixtures)),
	}

	for _, fx := range fixtures {
		m := ruleMetrics{RuleID: fx.RuleID}

		posRep := scanTempModule(t, fx.PosFiles)
		posMatched := slices.ContainsFunc(posRep.Findings, func(f model.Finding) bool {
			return f.RuleID == fx.RuleID
		})
		if posMatched {
			m.TP = 1
		} else {
			m.FN = 1
			t.Errorf("rule %s missed Positive fixture (findings=%+v)", fx.RuleID, posRep.Findings)
		}

		negRep := scanTempModule(t, fx.NegFiles)
		if len(negRep.Findings) == 0 {
			m.TN = 1
		} else {
			m.FP = len(negRep.Findings)
			t.Errorf("rule %s produced false positives on Negative fixture: %+v", fx.RuleID, negRep.Findings)
		}

		m.Precision = calcRate(m.TP, m.TP+m.FP)
		m.Recall = calcRate(m.TP, m.TP+m.FN)
		if m.Precision+m.Recall > 0 {
			m.F1 = 2 * m.Precision * m.Recall / (m.Precision + m.Recall)
		}
		m.FPR = calcRate(m.FP, m.FP+m.TN)

		summary.Rows = append(summary.Rows, m)
		summary.TotalTP += m.TP
		summary.TotalFP += m.FP
		summary.TotalFN += m.FN
		summary.TotalTN += m.TN
	}

	summary.Precision = calcRate(summary.TotalTP, summary.TotalTP+summary.TotalFP)
	summary.Recall = calcRate(summary.TotalTP, summary.TotalTP+summary.TotalFN)
	if summary.Precision+summary.Recall > 0 {
		summary.F1 = 2 * summary.Precision * summary.Recall / (summary.Precision + summary.Recall)
	}
	summary.FPR = calcRate(summary.TotalFP, summary.TotalFP+summary.TotalTN)
	return summary
}

func TestStaticRuleAccuracy(t *testing.T) {
	summary := runRuleAccuracySuite(t)
	t.Logf("Static %d-Rule Accuracy: TP=%d FP=%d FN=%d TN=%d Precision=%.1f%% Recall=%.1f%% F1=%.1f%% FPR=%.1f%%",
		len(summary.Rows), summary.TotalTP, summary.TotalFP, summary.TotalFN, summary.TotalTN,
		summary.Precision, summary.Recall, summary.F1, summary.FPR)
	if summary.Precision != 100 || summary.Recall != 100 || summary.FPR != 0 {
		t.Fatalf("expected Precision=100%%, Recall=100%%, FPR=0%%, got Precision=%.1f%% Recall=%.1f%% FPR=%.1f%%",
			summary.Precision, summary.Recall, summary.FPR)
	}
}

type projectScanRow struct {
	Name          string
	Packages      int
	Findings      int
	High          int
	Medium        int
	Low           int
	PaddingSavedB int64
	DurationMS    int64
}

func collectProjectScans(t *testing.T) []projectScanRow {
	t.Helper()
	repoRoot := filepath.Clean("..")
	targets := []struct {
		name string
		dir  string
	}{
		{"examples/leaky-app", filepath.Join(repoRoot, "examples", "leaky-app")},
		{"examples/http-api-service", filepath.Join(repoRoot, "examples", "http-api-service")},
		{"examples/oom-incident-lab", filepath.Join(repoRoot, "examples", "oom-incident-lab")},
		{"examples/stream-pipeline", filepath.Join(repoRoot, "examples", "stream-pipeline")},
		{"examples/clean-service", filepath.Join(repoRoot, "examples", "clean-service")},
		{"godori (self-dogfood)", repoRoot},
	}

	rows := make([]projectScanRow, 0, len(targets))
	for _, tgt := range targets {
		rep, err := analyzer.Scan(context.Background(), analyzer.ScanOptions{
			TargetDir: tgt.dir,
			Pattern:   "./...",
			Fast:      true,
		})
		if err != nil {
			t.Fatalf("Scan(%s) failed: %v", tgt.name, err)
		}
		if len(rep.Errors) > 0 {
			t.Fatalf("Scan(%s) returned errors: %v", tgt.name, rep.Errors)
		}

		row := projectScanRow{
			Name:          tgt.name,
			Packages:      rep.Summary.AnalyzedPackages,
			Findings:      rep.Summary.TotalFindings,
			High:          rep.Summary.FindingsBySeverity["high"],
			Medium:        rep.Summary.FindingsBySeverity["medium"],
			Low:           rep.Summary.FindingsBySeverity["low"],
			PaddingSavedB: rep.Summary.TotalSavedBytes,
			DurationMS:    rep.Summary.DurationMS,
		}
		rows = append(rows, row)

		switch tgt.name {
		case "examples/clean-service":
			if row.Findings != 0 || row.PaddingSavedB != 0 {
				t.Errorf("clean-service expected 0 findings and 0 padding bytes, got findings=%d padding=%dB",
					row.Findings, row.PaddingSavedB)
			}
		case "godori (self-dogfood)":
			if row.High != 0 || row.PaddingSavedB != 0 {
				t.Errorf("godori self-dogfood expected 0 HIGH findings and 0 padding bytes, got high=%d padding=%dB",
					row.High, row.PaddingSavedB)
			}
		default:
			if row.Findings == 0 || row.PaddingSavedB == 0 {
				t.Errorf("%s expected non-zero findings and padding savings, got findings=%d padding=%dB",
					tgt.name, row.Findings, row.PaddingSavedB)
			}
		}
	}
	return rows
}

func TestExamplesAndSelfDogfood(t *testing.T) {
	rows := collectProjectScans(t)
	for _, r := range rows {
		t.Logf("%-26s pkgs=%d findings=%2d (H:%d M:%d L:%d) paddingSaved=%dB time=%dms",
			r.Name, r.Packages, r.Findings, r.High, r.Medium, r.Low, r.PaddingSavedB, r.DurationMS)
	}
}

func TestSkillIntegrityAndWrapperE2E(t *testing.T) {
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("abs repoRoot: %v", err)
	}
	srcDir := filepath.Join(repoRoot, "skills", "godori-oom-leak-guard")
	mirrorDir := filepath.Join(repoRoot, ".agents", "skills", "godori-oom-leak-guard")

	syncFiles := []string{
		"SKILL.md",
		filepath.Join("scripts", "VERSION"),
		filepath.Join("scripts", "run-tool.sh"),
		filepath.Join("scripts", "run-tool.ps1"),
	}
	for _, rel := range syncFiles {
		a, err := os.ReadFile(filepath.Join(srcDir, rel))
		if err != nil {
			t.Fatalf("read %s in skills/: %v", rel, err)
		}
		b, err := os.ReadFile(filepath.Join(mirrorDir, rel))
		if err != nil {
			t.Fatalf("read %s in .agents/skills/: %v", rel, err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("skill mirror drift detected in %s between skills/ and .agents/skills/", rel)
		}
	}

	skillBytes, err := os.ReadFile(filepath.Join(srcDir, "SKILL.md"))
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	ruleIDRe := regexp.MustCompile(`\b[A-Z]+(?:_[A-Z0-9]+)+\b`)
	matches := ruleIDRe.FindAllString(string(skillBytes), -1)
	if len(matches) == 0 {
		t.Fatal("expected rule IDs referenced in SKILL.md")
	}
	seen := make(map[string]bool)
	for _, id := range matches {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, err := guidelines.Explain([]string{id}); err != nil {
			t.Errorf("rule ID %q referenced in SKILL.md does not resolve via guidelines.Explain: %v", id, err)
		}
	}

	catalog := guidelines.List("1.27", "")
	for _, fx := range allRuleFixtures() {
		if !slices.ContainsFunc(catalog, func(g guidelines.Guideline) bool { return g.ID == fx.RuleID }) {
			t.Errorf("static rule %s missing from guidelines.List(\"1.27\", \"\")", fx.RuleID)
		}
	}

	if runtime.GOOS == "windows" {
		t.Skip("POSIX wrapper E2E uses sh; skipping on Windows")
	}

	wrapper := filepath.Join(srcDir, "scripts", "run-tool.sh")
	runWrapper := func(args ...string) (string, error) {
		cmdArgs := append([]string{wrapper}, args...)
		cmd := exec.Command("sh", cmdArgs...)
		cmd.Dir = repoRoot
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	out, err := runWrapper("list", "--go-version", "1.27")
	if err != nil {
		t.Fatalf("wrapper list failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "MEMORY_UNBOUNDED_READALL") || !strings.Contains(out, "RUNTIME_GOROUTINELEAK_PROFILE") {
		t.Errorf("expected Go 1.27 guidelines in wrapper list output, got:\n%s", out)
	}

	out, err = runWrapper("explain", "MEMORY_UNBOUNDED_READALL", "OOM_MISSING_MEMLIMIT")
	if err != nil {
		t.Fatalf("wrapper explain failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Avoid:") || !strings.Contains(out, "Prefer:") {
		t.Errorf("expected Avoid:/Prefer: in wrapper explain output, got:\n%s", out)
	}

	cleanDir := filepath.Join(repoRoot, "examples", "clean-service")
	out, err = runWrapper("scan", cleanDir, "--fast", "--format", "json", "--fail-on", "high")
	if err != nil {
		t.Fatalf("wrapper scan on clean-service failed: %v\n%s", err, out)
	}

	leakyDir := filepath.Join(repoRoot, "examples", "leaky-app")
	out, err = runWrapper("scan", leakyDir, "--fast", "--format", "json", "--fail-on", "high")
	if err == nil {
		t.Fatalf("expected wrapper scan --fail-on high on leaky-app to exit non-zero, got 0\n%s", out)
	}
}

type fixImpactRow struct {
	Optimization string
	ShortLabel   string
	Before       string
	After        string
	Reduction    string
	ReductionPct float64
}

func collectBeforeAfterMetrics(t *testing.T) []fixImpactRow {
	t.Helper()

	type badEvent struct {
		Active    bool
		ID        int64
		Flag      bool
		Timestamp int64
		Code      byte
		Payload   []byte
		Retry     bool
	}
	type goodEvent struct {
		Payload   []byte
		ID        int64
		Timestamp int64
		Active    bool
		Flag      bool
		Code      byte
		Retry     bool
	}
	badSize := unsafe.Sizeof(badEvent{})
	goodSize := unsafe.Sizeof(goodEvent{})
	paddingPct := float64(badSize-goodSize) * 100.0 / float64(badSize)
	if badSize != 72 || goodSize != 48 {
		t.Fatalf("unexpected struct sizes: bad=%d good=%d", badSize, goodSize)
	}

	items := make([]string, 64)
	for i := range items {
		items[i] = "item"
	}
	badConcatAllocs := testing.AllocsPerRun(20, func() {
		var out string
		for _, s := range items {
			out += s
		}
		_ = out
	})
	goodConcatAllocs := testing.AllocsPerRun(20, func() {
		var b strings.Builder
		b.Grow(len(items) * 4)
		for _, s := range items {
			b.WriteString(s)
		}
		_ = b.String()
	})
	concatPct := (badConcatAllocs - goodConcatAllocs) * 100.0 / badConcatAllocs
	if concatPct < 80.0 {
		t.Fatalf("expected >= 80%% alloc reduction for strings.Builder, got %.1f%% (%.1f -> %.1f)",
			concatPct, badConcatAllocs, goodConcatAllocs)
	}

	const sliceN = 512
	badSliceAllocs := testing.AllocsPerRun(20, func() {
		var out []int
		for i := 0; i < sliceN; i++ {
			out = append(out, i)
		}
		_ = out
	})
	goodSliceAllocs := testing.AllocsPerRun(20, func() {
		out := make([]int, 0, sliceN)
		for i := 0; i < sliceN; i++ {
			out = append(out, i)
		}
		_ = out
	})
	slicePct := (badSliceAllocs - goodSliceAllocs) * 100.0 / badSliceAllocs
	if slicePct < 70.0 {
		t.Fatalf("expected >= 70%% alloc reduction for preallocated slice, got %.1f%% (%.1f -> %.1f)",
			slicePct, badSliceAllocs, goodSliceAllocs)
	}

	beforeRep := scanTempModule(t, map[string]string{
		"Dockerfile": "FROM golang:1.22\nCMD [\"/app\"]\n",
		"main.go": `package main

import (
	"io"
	"net/http"
)

func handle(w http.ResponseWriter, r *http.Request) ([]byte, int, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, 0, err
	}
	resp, err := http.Get("https://example.com")
	if err != nil {
		return body, 0, err
	}
	return body, resp.StatusCode, nil
}
`,
	})
	afterRep := scanTempModule(t, map[string]string{
		"Dockerfile": "FROM golang:1.22\nENV GOMEMLIMIT=512MiB\nCMD [\"/app\"]\n",
		"main.go": `package main

import (
	"io"
	"net/http"
	"time"
)

func handle(w http.ResponseWriter, r *http.Request) ([]byte, int, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return nil, 0, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("https://example.com")
	if err != nil {
		return body, 0, err
	}
	defer resp.Body.Close()
	return body, resp.StatusCode, nil
}
`,
	})
	if beforeRep.Summary.TotalFindings != 4 || afterRep.Summary.TotalFindings != 0 {
		t.Fatalf("expected OOM fixture findings 4 -> 0, got %d -> %d",
			beforeRep.Summary.TotalFindings, afterRep.Summary.TotalFindings)
	}

	return []fixImpactRow{
		{
			Optimization: "Struct field alignment (`BadEvent` -> `GoodEvent`)",
			ShortLabel:   "Struct Padding (72B -> 48B)",
			Before:       fmt.Sprintf("%d B", badSize),
			After:        fmt.Sprintf("%d B", goodSize),
			Reduction:    fmt.Sprintf("-%.1f%% (-%d B)", paddingPct, badSize-goodSize),
			ReductionPct: paddingPct,
		},
		{
			Optimization: "Loop string concat (`+=` -> `strings.Builder` + `Grow`)",
			ShortLabel:   fmt.Sprintf("String Concat (%.0f -> %.0f alloc)", badConcatAllocs, goodConcatAllocs),
			Before:       fmt.Sprintf("%.0f allocs/op", badConcatAllocs),
			After:        fmt.Sprintf("%.0f allocs/op", goodConcatAllocs),
			Reduction:    fmt.Sprintf("-%.1f%%", concatPct),
			ReductionPct: concatPct,
		},
		{
			Optimization: "Loop slice append (`var out []int` -> `make([]int, 0, 512)`)",
			ShortLabel:   fmt.Sprintf("Slice Append (%.0f -> %.0f alloc)", badSliceAllocs, goodSliceAllocs),
			Before:       fmt.Sprintf("%.0f allocs/op", badSliceAllocs),
			After:        fmt.Sprintf("%.0f allocs/op", goodSliceAllocs),
			Reduction:    fmt.Sprintf("-%.1f%%", slicePct),
			ReductionPct: slicePct,
		},
		{
			Optimization: "Cloud OOM handler (`ReadAll` + `resp.Body` + `Timeout` + `GOMEMLIMIT`)",
			ShortLabel:   "Cloud OOM Risks (4 -> 0)",
			Before:       fmt.Sprintf("%d findings (H:%d, M:%d)", beforeRep.Summary.TotalFindings, beforeRep.Summary.FindingsBySeverity["high"], beforeRep.Summary.FindingsBySeverity["medium"]),
			After:        fmt.Sprintf("%d findings", afterRep.Summary.TotalFindings),
			Reduction:    "-100.0%",
			ReductionPct: 100.0,
		},
	}
}

func TestBeforeAfterFixMetrics(t *testing.T) {
	rows := collectBeforeAfterMetrics(t)
	for _, r := range rows {
		t.Logf("%s: %s -> %s (%s)", r.Optimization, r.Before, r.After, r.Reduction)
	}
}

func TestGenerateVerificationReport(t *testing.T) {
	acc := runRuleAccuracySuite(t)
	projRows := collectProjectScans(t)
	impactRows := collectBeforeAfterMetrics(t)

	var b strings.Builder
	b.WriteString("# godori Verification Scorecard\n\n")
	b.WriteString(fmt.Sprintf("- **Go Toolchain**: `%s` (`%s/%s`)\n", runtime.Version(), runtime.GOOS, runtime.GOARCH))
	b.WriteString("- **Reproduce**: `make verify`\n\n")

	b.WriteString(fmt.Sprintf("## 1. %d-Rule Static Accuracy (Labeled Positive/Negative Corpus)\n\n", len(acc.Rows)))
	b.WriteString(fmt.Sprintf("**Aggregate**: `Precision = %.1f%%` | `Recall = %.1f%%` | `F1 = %.1f%%` | `False Positive Rate (FPR) = %.1f%%` (`TP=%d, FP=%d, FN=%d, TN=%d`)\n\n",
		acc.Precision, acc.Recall, acc.F1, acc.FPR, acc.TotalTP, acc.TotalFP, acc.TotalFN, acc.TotalTN))
	b.WriteString("| Rule ID | TP | FP | FN | TN | Precision | Recall | FPR |\n")
	b.WriteString("| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |\n")
	for _, r := range acc.Rows {
		b.WriteString(fmt.Sprintf("| `%s` | %d | %d | %d | %d | %.1f%% | %.1f%% | %.1f%% |\n",
			r.RuleID, r.TP, r.FP, r.FN, r.TN, r.Precision, r.Recall, r.FPR))
	}

	b.WriteString("\n## 2. Example Projects & Self-Dogfooding (`godori scan --fast`)\n\n")
	b.WriteString("| Target | Packages | Findings | High | Med | Low | Padding Saved | Scan Time |\n")
	b.WriteString("| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |\n")
	for _, r := range projRows {
		b.WriteString(fmt.Sprintf("| `%s` | %d | %d | %d | %d | %d | %d B | %d ms |\n",
			r.Name, r.Packages, r.Findings, r.High, r.Medium, r.Low, r.PaddingSavedB, r.DurationMS))
	}

	b.WriteString("\n## 3. Agent Skill (`godori-oom-leak-guard`) Integrity & E2E\n\n")
	b.WriteString("- `skills/godori-oom-leak-guard` and `.agents/skills/godori-oom-leak-guard` are verified byte-for-byte identical.\n")
	b.WriteString(fmt.Sprintf("- Every rule ID referenced in `SKILL.md` resolves via `guidelines.Explain` and all %d static rules exist in `guidelines.List(\"1.27\", \"\")`.\n", len(acc.Rows)))
	b.WriteString("- Wrapper script `run-tool.sh` verified end-to-end (`list`, `explain`, `scan --fail-on high` exit 0 on `clean-service`, non-zero on `leaky-app`).\n")

	b.WriteString("\n## 4. Before vs After Measured Fix Impact\n\n")
	b.WriteString("| Optimization | Before | After | Measured Delta |\n")
	b.WriteString("| :--- | :--- | :--- | :--- |\n")
	for _, r := range impactRows {
		b.WriteString(fmt.Sprintf("| %s | %s | %s | **%s** |\n",
			r.Optimization, r.Before, r.After, r.Reduction))
	}

	report := b.String()
	if !strings.Contains(report, "Precision = 100.0%") {
		t.Fatalf("unexpected report content:\n%s", report)
	}

	outPath := strings.TrimSpace(os.Getenv("GODORI_WRITE_SCORECARD"))
	if outPath != "" {
		if !filepath.IsAbs(outPath) {
			outPath = filepath.Join("..", outPath)
		}
		outPath = filepath.Clean(outPath)
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", outPath, err)
		}
		if err := os.WriteFile(outPath, []byte(report), 0o644); err != nil {
			t.Fatalf("write %s: %v", outPath, err)
		}
		t.Logf("Wrote verification scorecard to %s", outPath)
	}

	svgPath := strings.TrimSpace(os.Getenv("GODORI_WRITE_SVG"))
	if svgPath != "" {
		if !filepath.IsAbs(svgPath) {
			svgPath = filepath.Join("..", svgPath)
		}
		svgPath = filepath.Clean(svgPath)
		if err := os.MkdirAll(filepath.Dir(svgPath), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", svgPath, err)
		}
		svg := renderReliabilityScorecardSVG(acc, projRows, impactRows)
		if err := os.WriteFile(svgPath, []byte(svg), 0o644); err != nil {
			t.Fatalf("write %s: %v", svgPath, err)
		}
		t.Logf("Wrote reliability SVG chart to %s", svgPath)
	}
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func renderReliabilityScorecardSVG(acc accuracySummary, projRows []projectScanRow, impactRows []fixImpactRow) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 470" width="960" height="470" role="img" aria-label="godori Verification and Reliability Scorecard">` + "\n")
	b.WriteString(`<defs>
  <style>
    .bg { fill: #0F172A; }
    .card { fill: #1E293B; stroke: #334155; stroke-width: 1; }
    .title { font: 700 20px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #F8FAFC; }
    .subtitle { font: 400 12px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #94A3B8; }
    .kpi-label { font: 600 11px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #94A3B8; text-transform: uppercase; letter-spacing: 0.6px; }
    .kpi-val { font: 700 26px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #F8FAFC; }
    .kpi-sub { font: 400 11px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #CBD5E1; }
    .panel-title { font: 700 14px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #F1F5F9; }
    .label { font: 500 11.5px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #E2E8F0; }
    .mono { font: 600 11px ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; fill: #CBD5E1; }
    .legend { font: 500 10.5px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; fill: #94A3B8; }
    .track { fill: #0F172A; }
  </style>
</defs>
`)
	b.WriteString(`<rect class="bg" x="0" y="0" width="960" height="470" rx="14" />` + "\n")

	// Header
	b.WriteString(`<text class="title" x="28" y="38">godori &#8212; Verification &amp; Reliability Scorecard</text>` + "\n")
	b.WriteString(fmt.Sprintf(`<text class="subtitle" x="28" y="58">Auto-generated via make verify-report &#183; %s (%s/%s)</text>`+"\n",
		xmlEscape(runtime.Version()), xmlEscape(runtime.GOOS), xmlEscape(runtime.GOARCH)))

	// Self-dogfood high findings
	selfHigh := 0
	for _, r := range projRows {
		if strings.Contains(r.Name, "self-dogfood") {
			selfHigh = r.High
			break
		}
	}

	// Top Row: 4 KPI Cards
	type kpiCard struct {
		label, val, sub, accent string
	}
	kpis := []kpiCard{
		{"Precision", fmt.Sprintf("%.1f%%", acc.Precision), fmt.Sprintf("TP=%d, FP=%d", acc.TotalTP, acc.TotalFP), "#10B981"},
		{"Recall", fmt.Sprintf("%.1f%%", acc.Recall), fmt.Sprintf("%d/%d rules, FN=%d", len(acc.Rows), len(acc.Rows), acc.TotalFN), "#38BDF8"},
		{"False Positive Rate", fmt.Sprintf("%.1f%%", acc.FPR), fmt.Sprintf("TN=%d, clean-service=0", acc.TotalTN), "#A78BFA"},
		{"Self-Dogfood High", fmt.Sprintf("%d", selfHigh), "0 B padding waste", "#10B981"},
	}
	for i, k := range kpis {
		x := 24 + i*231
		b.WriteString(fmt.Sprintf(`<rect class="card" x="%d" y="76" width="219" height="84" rx="10" />`+"\n", x))
		b.WriteString(fmt.Sprintf(`<rect x="%d" y="76" width="219" height="4" rx="2" fill="%s" />`+"\n", x, k.accent))
		b.WriteString(fmt.Sprintf(`<text class="kpi-label" x="%d" y="99">%s</text>`+"\n", x+14, xmlEscape(k.label)))
		b.WriteString(fmt.Sprintf(`<text class="kpi-val" x="%d" y="131">%s</text>`+"\n", x+14, xmlEscape(k.val)))
		b.WriteString(fmt.Sprintf(`<text class="kpi-sub" x="%d" y="149">%s</text>`+"\n", x+14, xmlEscape(k.sub)))
	}

	// Bottom-Left Panel: Measured Fix Impact (Before -> After)
	b.WriteString(`<rect class="card" x="24" y="178" width="444" height="268" rx="10" />` + "\n")
	b.WriteString(`<text class="panel-title" x="42" y="206">Measured Fix Impact (Before &#8594; After)</text>` + "\n")
	impactColors := []string{"#38BDF8", "#A78BFA", "#10B981", "#10B981"}
	for i, r := range impactRows {
		y := 228 + i*54
		pct := max(0.0, min(100.0, r.ReductionPct))
		barW := int((pct / 100.0) * 320.0)
		if pct > 0 && barW < 6 {
			barW = 6
		}
		color := impactColors[i%len(impactColors)]
		b.WriteString(fmt.Sprintf(`<text class="label" x="42" y="%d">%s</text>`+"\n", y, xmlEscape(r.ShortLabel)))
		b.WriteString(fmt.Sprintf(`<rect class="track" x="42" y="%d" width="320" height="14" rx="4" />`+"\n", y+8))
		b.WriteString(fmt.Sprintf(`<rect x="42" y="%d" width="%d" height="14" rx="4" fill="%s" />`+"\n", y+8, barW, color))
		b.WriteString(fmt.Sprintf(`<text class="mono" x="372" y="%d">-%.1f%%</text>`+"\n", y+19, pct))
	}

	// Bottom-Right Panel: Project Scan Findings & Latency (--fast)
	b.WriteString(`<rect class="card" x="492" y="178" width="444" height="268" rx="10" />` + "\n")
	b.WriteString(`<text class="panel-title" x="510" y="206">Project Scan Findings &amp; Latency (--fast)</text>` + "\n")
	b.WriteString(`<rect x="510" y="217" width="9" height="9" rx="2" fill="#EF4444" /><text class="legend" x="523" y="225">High</text>` + "\n")
	b.WriteString(`<rect x="558" y="217" width="9" height="9" rx="2" fill="#F59E0B" /><text class="legend" x="571" y="225">Med</text>` + "\n")
	b.WriteString(`<rect x="604" y="217" width="9" height="9" rx="2" fill="#38BDF8" /><text class="legend" x="617" y="225">Low</text>` + "\n")
	b.WriteString(`<rect x="649" y="217" width="9" height="9" rx="2" fill="#10B981" /><text class="legend" x="662" y="225">0 FP Clean</text>` + "\n")

	maxFindings := 1
	for _, r := range projRows {
		maxFindings = max(maxFindings, r.Findings)
	}
	const barMaxW = 190.0
	for i, r := range projRows {
		y := 252 + i*33
		shortName := strings.TrimPrefix(r.Name, "examples/")
		b.WriteString(fmt.Sprintf(`<text class="label" x="510" y="%d">%s</text>`+"\n", y, xmlEscape(shortName)))
		b.WriteString(fmt.Sprintf(`<rect class="track" x="642" y="%d" width="190" height="14" rx="4" />`+"\n", y-11))
		if r.Findings == 0 {
			b.WriteString(fmt.Sprintf(`<rect x="642" y="%d" width="190" height="14" rx="4" fill="#10B981" />`+"\n", y-11))
			b.WriteString(fmt.Sprintf(`<text class="mono" x="840" y="%d">0 FP &#183; %dms</text>`+"\n", y, r.DurationMS))
			continue
		}
		curX := 642
		segs := []struct {
			cnt   int
			color string
		}{
			{r.High, "#EF4444"},
			{r.Medium, "#F59E0B"},
			{r.Low, "#38BDF8"},
		}
		for _, seg := range segs {
			if seg.cnt <= 0 {
				continue
			}
			w := int((float64(seg.cnt) / float64(maxFindings)) * barMaxW)
			if w < 4 {
				w = 4
			}
			b.WriteString(fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="14" rx="2" fill="%s" />`+"\n", curX, y-11, w, seg.color))
			curX += w
		}
		b.WriteString(fmt.Sprintf(`<text class="mono" x="840" y="%d">%d &#183; %dms</text>`+"\n", y, r.Findings, r.DurationMS))
	}

	b.WriteString(`</svg>` + "\n")
	return b.String()
}
