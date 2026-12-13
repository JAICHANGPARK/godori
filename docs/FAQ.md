# godori Frequently Asked Questions (FAQ)

[한국어 (`FAQ.ko.md`)](./FAQ.ko.md) | [English README](../README.md) | [Verification Scorecard (`VERIFICATION.md`)](./VERIFICATION.md)

---

## Table of Contents

1. [Why Use `godori`?](#1-why-use-godori)
2. [How `godori` Differs from Plain AI Prompts](#2-how-godori-differs-from-plain-ai-prompts)
3. [Real-World Adoption, Legacy Repos, and CI](#3-real-world-adoption-legacy-repos-and-ci)
4. [Go Version Support & Production Operations](#4-go-version-support--production-operations)
5. [Test Guards (`pkg/leakguard`) & Hands-On Examples](#5-test-guards-pkgleakguard--hands-on-examples)

---

## 1. Why Use `godori`?

### Q1. Go has a garbage collector — why do memory leaks and OOM kills (`exit 137`) still happen?

Go's GC only reclaims unreachable heap objects. In production, services still hit OOM when references remain reachable or RSS exceeds container limits:

- **Goroutine leaks**: A goroutine blocked without `context.Context` cancellation or a done channel stays alive forever along with its stack and referenced objects.
- **Unbounded buffers and data structures**: Unbounded `io.ReadAll`, decompression bombs (`gzip`/`zlib`/`flate`/`bzip2`/`tar`/`zip` into `io.Copy` without `io.LimitReader`, CWE-409), unbounded global `map`s without eviction, returning subslices of large backing arrays, and `sync.Pool.Put` without `Cap()`/`cap()` checks (Go #23199).
- **Missing resource close & timeouts**: Unclosed `http.Response.Body` / `*sql.Rows` / `time.Ticker`, zero-timeout `http.Get` / `http.ListenAndServe` / `&http.Client{}` / `&http.Server{}` (CWE-400), and dynamic `regexp.Compile` (CVE-2022-24921).
- **Container & build misconfigurations**: Missing `GOMEMLIMIT` / `debug.SetMemoryLimit` in containerized services, or building production Docker images with `go build -race` (ThreadSanitizer shadow memory inflates RSS 5x–10x outside Go's GC).

`godori` unifies static diagnosis (compiler escape analysis + 8B struct padding + **20 OOM/leak/CVE rules**), runtime analysis (`pprof --diff`, Go 1.27 `goroutineleak`, `bench`), and verified struct alignment (`fix --verify`) in a **single zero-intrusion binary**.

### Q2. How does `godori` compare with `go vet`, `golangci-lint`, `go tool pprof`, and `goleak`?

| Capability | `go vet` | `golangci-lint` | `go tool pprof` | `goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: | :---: |
| Compiler heap escapes (`-gcflags=-m=2`) categorized | - | - | - | - | **Yes** |
| 8B struct padding blocks + verified auto-fix (`fix --verify`) | - | Read-only (partial) | - | - | **Yes** |
| Cloud OOM & CVE static rules (20 rules, CWE-mapped) | - | Partial | - | - | **Yes (20 rules)** |
| Go-version-aware guidelines (`list` / `explain`) | - | - | - | - | **Yes (22 rules)** |
| Live/offline `pprof` + `GOMEMLIMIT` OOM ETA | - | - | Manual | - | **Yes (`--diff`)** |
| Go 1.27 native `goroutineleak` integration (`--fail-on-leak`) | - | - | Raw profile | - | **Yes** |
| `go test` goroutine + live-heap guards (`pkg/leakguard`) | - | - | - | Goroutines only | **Goroutines + Heap** |
| PR diff (`--changed-since`) & GitHub inline annotations | - | Partial | - | - | **Yes** |

`godori` complements general-purpose linters as a focused **memory, goroutine, and OOM prevention layer**.

---

## 2. How `godori` Differs from Plain AI Prompts

### Q3. Why not just ask an LLM "fix memory leaks in this Go code"?

Plain AI prompts rely on guesswork, whereas `godori` (and its [`godori-oom-leak-guard` skill](../skills/godori-oom-leak-guard/SKILL.md)) grounds every finding and fix in **compiler diagnostics, `go/types` AST analysis, and `pprof` runtime data**.

| Dimension | Plain LLM Prompt | **`godori` + `godori-oom-leak-guard`** |
| :--- | :--- | :--- |
| **Diagnostic basis** | Pattern guessing (prone to misses/hallucinations) | Go compiler `-gcflags=-m=2`, `go/types` AST/type checker, `runtime/pprof` |
| **Accuracy & determinism** | Varies by prompt and model | Deterministic (`Precision = 100.0%`, `Recall = 100.0%`, `FPR = 0.0%`) |
| **Safe auto-fix** | Can break builds or tests | `fix --dry-run` preview + `fix --verify` (`go test` rollback on failure) |
| **Go version awareness** | May suggest unavailable stdlib APIs | Auto-detects `go.mod` (`1.22`–`1.27+`) and filters applicable rules |
| **CI enforcement** | Cannot run as a deterministic build gate | `--fail-on high`, `--fail-on-leak`, SARIF, and `--format github` |
| **Before/After proof** | Qualitative explanation only | Quantified findings, struct bytes, `allocs/op`, and `pprof --diff` |

### Q4. How does it integrate with AI coding agents?

Installing the `godori-oom-leak-guard` skill in Antigravity, Claude Code, Codex, Cursor, or Gemini CLI instructs the agent to run `godori scan`, `explain`, `fix --verify`, and `pprof` before and after editing Go code:

```bash
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard
```

---

## 3. Real-World Adoption, Legacy Repos, and CI

### Q5. My legacy repo has existing issues — how can I adopt `godori` gradually without blocking all PRs?

Use **PR diff filtering** and **baseline snapshots** so CI only fails on newly introduced risks:

1. **Bootstrap config and GitHub Actions in one command**:
   ```bash
   godori init --ci
   ```
   This generates `.godori.yaml` and a PR-ready `.github/workflows/godori.yml`.
2. **Record a baseline for legacy findings**:
   ```bash
   # Fingerprints use RuleID + file + trimmed source line, surviving line shifts above
   godori scan . --fast --write-baseline .godori-baseline.json

   # Enforce only new findings not in the baseline
   godori scan . --fast --baseline .godori-baseline.json --fail-on high
   ```
3. **Scan only PR-changed lines with inline GitHub PR annotations**:
   ```bash
   godori scan . --fast --changed-since origin/main --format github --fail-on high
   ```

### Q6. How do I suppress intentional exceptions or generated files?

- **Project config (`.godori.yaml`)**: Configure `exclude_paths`, `disable_rules`, and `fail_on`.
- **Inline comment**: Add an inline suppression with justification:
  ```go
  //godori:ignore OOM_HTTP_NO_TIMEOUT -- internal healthcheck uses custom dialer timeout
  ```

### Q7. How are false-positive rates and reliability measured?

[`evals/eval_test.go`](../evals/eval_test.go) runs automated verification (`make verify-report`) across a **20-rule labeled Positive/Negative corpus**, a **clean control (`examples/clean-service` with 0 findings)**, **`godori` self-dogfooding (0 HIGH findings, 0 B padding waste)**, and **Before/After benchmarks**.

- Full scorecard: [`docs/VERIFICATION.md`](./VERIFICATION.md)
- Latest accuracy: `Precision = 100.0%` | `Recall = 100.0%` | `FPR = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)

### Q8. Can `godori fix` break my structs or tests?

`godori fix` only reorders struct fields to eliminate alignment padding—it never alters logic. Use:
- `godori fix --dry-run` to preview the Unified Diff and byte savings first.
- `godori fix --verify` to run `go test` automatically after patching and roll back if any test fails.

---

## 4. Go Version Support & Production Operations

### Q9. Does `godori` work on Go 1.22–1.26, or does it require Go 1.27?

**Go 1.22+** is supported for all static scans, escape analysis, padding fixes, `bench`, `pprof`, and `pkg/leakguard` (`go 1.22.0` in `go.mod`).

- `godori list` and `explain` inspect your `go.mod` to show only rules/APIs valid for your Go version (e.g., `wg.Go` for Go 1.25+, `goroutineleak` profile for Go 1.27+).
- When running on Go 1.27+, `godori pprof` additionally integrates with `/debug/pprof/goroutineleak` to surface confirmed unreachable-goroutine clusters.

### Q10. What is the difference between `godori` and `godori-lite`?

- **`godori`** (`make build`): Full CLI + interactive Bubble Tea TUI (`godori tui`).
- **`godori-lite`** (`make build-lite`, `-tags notui`): Headless CLI binary without TUI dependencies—ideal for Docker images, CI runners, and servers.

### Q11. Can I debug live Kubernetes Pods or post-crash pprof dumps?

Yes—both live endpoints and offline dump files are supported:

```bash
# 1) Live Kubernetes Pod (forced GC + GOMEMLIMIT OOM ETA + fail-on-leak gate)
kubectl port-forward pod/my-api-7d9f8 6060:6060
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# 2) Continuous watch + auto-dump before OOMKilled
godori pprof http://localhost:6060 --watch --interval 5s --mem-limit 512MiB --dump-dir ./dumps

# 3) Offline pre-OOM heap/goroutine dumps
godori pprof --heap heap.pprof --goroutine goroutine.txt --mem-limit 512MiB
```

For in-process pre-OOM flight recording (even when nobody is watching `pprof`), embed [`pkg/watchdog`](../pkg/watchdog/watchdog.go) in `main()` to auto-dump `heap-*.pprof` and `goroutine-*.txt` on sustained heap leaks, GC thrashing, or watermark breaches.

---

## 5. Test Guards (`pkg/leakguard`) & Hands-On Examples

### Q12. How can I catch goroutine leaks and heap growth directly inside `go test`?

Import [`pkg/leakguard`](../pkg/leakguard/leakguard.go) for zero-dependency test assertions:

```go
package worker_test

import (
	"testing"

	"github.com/JAICHANGPARK/godori/pkg/leakguard"
)

func TestBatchProcessor(t *testing.T) {
	leakguard.VerifyNoGoroutineLeak(t)
	leakguard.VerifyHeapBound(t, 4<<20, func() {
		runBatchJob()
	})
}
```

### Q13. Where can I try real OOM and leak scenarios hands-on?

Explore the 5 example projects under `examples/`:

- [`examples/oom-incident-lab`](../examples/oom-incident-lab/README.md): Reproduces unbounded `ReadAll`, decompression bombs, unclosed `*sql.Rows`, missing HTTP timeouts, oversized `sync.Pool.Put`, dynamic regex compilation, GC thrashing, and goroutine leaks.
- `examples/leaky-app`: Combined leaks + `--serve :6060` live `pprof` target.
- `examples/http-api-service`: Multi-package web API service scan example.
- `examples/stream-pipeline`: Library-only closure/boxing/fan-out allocation hotspots.
- `examples/clean-service`: Best-practice reference (**0 findings**, **0 B padding waste**).
