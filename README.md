<p align="center">
  <img src="./docs/assets/banner.png" alt="godori banner" width="100%" />
</p>

<p align="center">
  <img src="./docs/assets/icon.png" alt="godori icon" width="96" />
</p>

<h1 align="center">godori (고도리)</h1>

<p align="center">
  <a href="https://github.com/JAICHANGPARK/godori/actions/workflows/ci.yml"><img src="https://github.com/JAICHANGPARK/godori/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white" alt="Go Version" /></a>
  <a href="https://pkg.go.dev/github.com/JAICHANGPARK/godori"><img src="https://pkg.go.dev/badge/github.com/JAICHANGPARK/godori.svg" alt="Go Reference" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT" /></a>
  <a href="./slides/README.md"><img src="https://img.shields.io/badge/GDG_DevFest-2026-4285F4?logo=google&logoColor=white" alt="GDG DevFest 2026" /></a>
</p>

<p align="center">
  <a href="./README.md">English</a> | <a href="./README.ko.md">한국어</a> | <a href="./README.ja.md">日本語</a> | <a href="./README.zh-CN.md">中文</a> | <a href="./docs/FAQ.md">FAQ</a>
</p>

<p align="center">
  <img src="./docs/assets/demo.gif" alt="godori interactive tutorial demo" width="100%" />
</p>

> **What's inside the TUI (`godori tui`)**
> 1. **Overview**: Instant <1s project summary & highest-severity OOM/leak alerts.
> 2. **Heap Escapes**: Compiler-verified (`-gcflags="-m=2"`) lines creating extra GC pressure.
> 3. **Memory Blocks**: 8-byte CPU word layout showing wasted padding (`..`) + press `f` for live auto-fix diff preview (`[/]` to scroll).
> 4. **Goroutines & Risks**: Press `s` to filter by severity, `Enter` for Avoid/Prefer Go fixes, and `L` to toggle `EN` / `한국어` / `中文` / `日本語` live.

> **Go + 도리(道理)**: Go 메모리와 고루틴이 돌아가는 도리를 꿰뚫어 보는 분석 도구  
> **고도리 (3마리 새)**: ① 힙 이스케이프 · 8B 메모리 블록 ② 고루틴 누수 · OOM 위험 ③ 런타임 `pprof` · `goroutineleak` 3가지를 한 번에 잡습니다.

`godori` is a **zero-intrusion, single-binary Go 1.22+ memory & goroutine analyzer** (CLI + Bubble Tea TUI + Antigravity Agent Skill). Point it at any `go.mod` directory (Go 1.22 through 1.27+) or live `pprof` endpoint without modifying application code to diagnose heap escapes, struct padding waste, goroutine leaks, container OOM risks, and benchmark allocations.

---

## Why `godori` (and Why Not Just Prompt an LLM)?

Asking an AI *"fix my Go memory leaks"* guesses from text without compiler facts, runtime profiles, or rollback safety. `godori` grounds both engineers and AI agents in **deterministic compiler/runtime evidence**:

| Capability | Plain AI Prompting | **`godori`** |
| :--- | :--- | :--- |
| **Compiler & Type Truth** | Guesses escapes & sizes from text | Parses `-gcflags="-m=2"` + `go/types` exact byte offsets + interprocedural call graphs |
| **Safe Verified Auto-Fix** | Freeform edits that can break tests | `godori fix --verify` reorders AST fields preserving comments/tags, runs `go test`, and **auto-rolls back** on failure |
| **Runtime & OOM Trend** | Cannot inspect live pods/heaps | Multi-sample `--diff --samples 5 --gc --mem-limit` linear regression + Go 1.27 `goroutineleak` |
| **CI & Team Governance** | Non-deterministic per run | `.godori.yaml`, `//godori:ignore` audit trail, `--format sarif` for GitHub Code Scanning, exit code `3` gates |

| Capability | `go tool pprof` | `golangci-lint` / `fieldalignment` | `uber-go/goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: |
| Zero-intrusion project scan (`go.mod` dir) | - | Yes | - | **Yes** |
| 8-byte Struct Memory Block diagram (Before/After) | - | Text warning only | - | **Yes (CLI + TUI)** |
| Compiler `-gcflags="-m=2"` deduplication & classification | - | - | - | **Yes** |
| Goroutine spawn map (`go`, `wg.Go`, `errgroup.Go`) | - | Partial | Runtime only | **Yes** |
| Cloud OOM & CVE static rules (`ReadAll`, decompression bombs, `GOMEMLIMIT`, HTTP/SQL/Regex/Docker) | - | Partial | - | **Yes (20 rules)** |
| Go 1.27 `goroutineleak` + `MemStats` arena + OOM ETA | Manual | - | Test-only | **Yes** |
| AI-native JSON (`encoding/json`) & Agent Skill | - | - | - | **Yes** |
| Lightweight CI mode (`--fast`, `-tags notui`, exit gates) | - | Yes | - | **Yes** |

---

## Verification & Reliability

Every rule, scan benchmark, and Before/After optimization is continuously measured by [`evals/eval_test.go`](./evals/eval_test.go) (`Precision = 100.0%`, `Recall = 100.0%`, `FPR = 0.0%` across all 20 static rules):

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori Verification and Reliability Scorecard" width="100%" />
</p>

```mermaid
xychart-beta
    title "godori Measured Accuracy & Optimization Impact (%)"
    x-axis ["Precision", "Recall", "Struct Size", "String Allocs", "Slice Allocs", "Cloud OOM"]
    y-axis "Score / Reduction (%)" 0 --> 100
    bar [100.0, 100.0, 33.3, 98.4, 100.0, 100.0]
```

- Full reproducible scorecard: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)
- Reproduce locally: `make verify` (or regenerate chart & scorecard with `make verify-report`)

---

## Visual Output Previews

### 1. 8-Byte Struct Memory Blocks (`godori padding`)

```text
BadEvent                     memory.go:10  72B -> 48B (save 24B / 33.3%)
Current Memory Blocks:
  0x00 | [F0][..][..][..][..][..][..][..] | Active(1B) + 7B pad
  0x08 | [F1][F1][F1][F1][F1][F1][F1][F1] | ID(8B)
  0x10 | [F2][..][..][..][..][..][..][..] | Flag(1B) + 7B pad
  0x18 | [F3][F3][F3][F3][F3][F3][F3][F3] | Timestamp(8B)
  0x20 | [F4][..][..][..][..][..][..][..] | Code(1B) + 7B pad
Optimal Memory Blocks:
  0x28 | [F3][F4][F5][F6][..][..][..][..] | Active(1B) + Flag(1B) + Code(1B) + Retry(1B) + 4B pad
```

### 2. Cloud OOM Risk, Runtime Arena & Size Classes (`godori pprof --diff --mem-limit`)

```text
Confirmed goroutineleak groups: 3 [chan receive (leaked)] main.spawnLeakedGoroutine.func1()

=== Go Runtime Memory Blocks (MemStats) ===
  HeapSys [████████████▓▓▓▓░░░░░░░░░░░░░░] 7.8 MB
  Legend: █ HeapAlloc  ▓ SpanOverhead  ░ HeapIdle
  HeapAlloc: 3.6 MB | HeapInuse: 4.9 MB | HeapIdle: 2.9 MB | NumGC: 4

=== Heap Object Block Size Classes ===
  <=64B (tiny/small)   ███████████░░░░░░░░░░░░░  48.7%  299.01 MB (9462057 objs)
  65B-4KB (medium)     ████████████░░░░░░░░░░░░  51.2%  314.04 MB (2561327 objs)
```

---

## Installation

```bash
# Install latest CLI + TUI
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# Or build from source
make build        # Full CLI + Bubble Tea TUI (./bin/godori)
make build-lite   # Headless lightweight CLI without TUI deps (./bin/godori-lite)
make install      # Install stripped binary to $GOPATH/bin
```

---

## Quick Start & CLI Reference

```bash
# 1. Full project scan (escapes + 8B padding blocks + 20 static rules)
godori scan /path/to/your-go-project

# 2. Ultra-fast CI / pre-commit scan (skips compiler build, ~50-80ms)
godori scan /path/to/your-go-project --fast --fail-on high

# 3. Export Markdown or JSON report to file
godori scan ./examples/leaky-app --format md --out report.md
godori scan ./examples/leaky-app --format json

# 4. Inspect 8-byte struct memory blocks & benchmarks
godori padding ./examples/leaky-app
godori bench ./examples/stream-pipeline

# 5. Launch interactive 5-tab Bubble Tea TUI (press `L` to cycle EN / 한국어 / 中文 / 日本語)
godori tui ./examples/leaky-app
godori scan --fast --lang ko ./examples/leaky-app

# 6. Zero-config team onboarding & incremental PR/Baseline CI
godori init --ci
godori scan . --fast --write-baseline .godori-baseline.json
godori scan . --fast --baseline .godori-baseline.json --changed-since origin/main --format github --fail-on high
```

### Go Test Integration (`pkg/leakguard`)

Add zero-dependency goroutine leak and live-heap assertions directly to your `go test` suite:

```go
import "github.com/JAICHANGPARK/godori/pkg/leakguard"

func TestWorkerShutdown(t *testing.T) {
	leakguard.VerifyNoGoroutineLeak(t)
	leakguard.VerifyHeapBound(t, 4<<20, func() {
		runBatchJob()
	})
}
```

---

## Cloud & Kubernetes OOM Debugging Playbook

When debugging a Pod approaching `OOMKilled` (exit code 137):

```bash
# Forward pprof port from your Kubernetes pod
kubectl port-forward pod/my-api-7d9f8 6060:6060

# Run live diff with container memory limit, forced GC, and CI/alerting gate
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# Or continuously watch and auto-dump heap/goroutine profiles before OOMKilled
godori pprof http://localhost:6060 --watch --interval 5s --mem-limit 512MiB --dump-dir ./dumps

# Or watch live memory blocks, goroutine clusters, and OOM headroom in TUI
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc
```

For zero-gap **in-process pre-OOM flight recording** in production services, embed [`pkg/watchdog`](./pkg/watchdog/watchdog.go):

```go
wd := watchdog.Start(ctx, watchdog.Config{DumpDir: "/var/log/godori-dumps"})
defer wd.Stop()
```

`godori` checks:
- **Container `GOMEMLIMIT` readiness** (`OOM_MISSING_MEMLIMIT` static check across `go.mod`, `Dockerfile`, `*.yaml`, `debug.SetMemoryLimit`, `automemlimit`).
- **Heap growth rate & Estimated Time to OOM** (`--diff` + `--mem-limit`).
- **Confirmed `goroutineleak` clusters** via Go 1.27's native runtime leak detector.
- **Unbounded allocations** (`io.ReadAll`, unclosed `http.Response.Body`, unbounded global `map` caches, sub-slice backing array retention).

---

## Static Detection Rules (20 Rules)

| Severity | Rule ID | Category | Description & Recommended Fix |
| :--- | :--- | :--- | :--- |
| **HIGH** | `GOROUTINE_UNBOUNDED_LOOP` | `goroutine` | Unbounded `go` inside loop -> bound with semaphore channel or `errgroup.SetLimit` |
| **HIGH** | `GOROUTINE_NO_CANCEL` | `goroutine` | Infinite loop / channel wait without `ctx` or `done` -> select on `<-ctx.Done()` |
| **HIGH** | `GOROUTINE_MISSING_CANCEL` | `goroutine` | Discarded `context.WithCancel`/`WithTimeout` cancel -> `defer cancel()` |
| **HIGH** | `GOROUTINE_WG_ADD_IN_GO` | `goroutine` | `wg.Add(1)` inside `go func()` race -> call before `go` or use `wg.Go()` |
| **HIGH** | `MEMORY_TIME_AFTER_IN_LOOP` | `memory` | `time.After` inside loop -> reuse `time.NewTimer` with `Reset` |
| **HIGH** | `MEMORY_UNBOUNDED_READALL` | `memory` | Unbounded `io.ReadAll` -> wrap with `http.MaxBytesReader` or `io.LimitReader` |
| **HIGH** | `OOM_DECOMPRESSION_BOMB` | `memory` | `gzip`/`zlib`/`flate`/`bzip2`/`tar`/`zip` reader in `io.Copy` without `io.LimitReader` (CWE-409) |
| **HIGH** | `OOM_REGEXP_COMPILE_DYNAMIC` | `memory` | Dynamic or in-loop `regexp.Compile`/`MustCompile` (CVE-2022-24921, CWE-400) |
| **HIGH** | `OOM_HTTP_NO_TIMEOUT` | `goroutine` | `http.Get`/`ListenAndServe`/`DefaultClient` or `Client`/`Server` missing timeouts (CWE-400) |
| **HIGH** | `OOM_RACE_FLAG_IN_DOCKERFILE` | `memory` | Production `Dockerfile` builds with `go build -race` (5x-10x RSS blowup, exit 137) |
| **HIGH** | `RESOURCE_UNCLOSED_HTTP_BODY` | `resource` | `resp.Body` not closed -> `defer resp.Body.Close()` |
| **HIGH** | `RESOURCE_UNCLOSED_SQL_ROWS` | `resource` | `*sql.Rows` not closed -> `defer rows.Close()` (CWE-400) |
| **MED** | `OOM_MISSING_MEMLIMIT` | `memory` | Containerized Go service without `GOMEMLIMIT` / `SetMemoryLimit` |
| **MED** | `MEMORY_SYNC_POOL_OVERSIZED_PUT` | `memory` | `sync.Pool.Put` on `*bytes.Buffer`/`*strings.Builder`/`[]byte` without `Cap()`/`cap()` guard |
| **MED** | `MEMORY_UNBOUNDED_MAP_GROWTH` | `memory` | Global/long-lived map written without `delete`/`clear`/eviction cap |
| **MED** | `MEMORY_DEFER_IN_LOOP` | `resource` | `defer` inside loop -> extract iteration to helper function |
| **MED** | `RESOURCE_UNCLOSED_TICKER` | `resource` | `time.NewTicker` without `Stop()` -> `defer ticker.Stop()` |
| **MED** | `MEMORY_SUBSLICE_RETENTION` | `memory` | Returning sub-slice of large `ReadAll`/`ReadFile` buffer -> `bytes.Clone` |
| **LOW** | `MEMORY_LOOP_STRING_CONCAT` | `memory` | String `+=` inside loop -> `strings.Builder` with `Grow` |
| **LOW** | `MEMORY_LOOP_SLICE_APPEND_NO_CAP` | `memory` | Zero-cap slice `append` in loop -> `make([]T, 0, n)` |

---

## Antigravity / AI Agent Skill (`godori-oom-leak-guard`)

Like `JetBrains/go-modern-guidelines`, `godori` ships a standalone, Go-version-aware Agent Skill at [`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md) (mirrored in [`.agents/skills/godori-oom-leak-guard/`](./.agents/skills/godori-oom-leak-guard/SKILL.md)) with cross-platform auto-installing wrappers (`scripts/run-tool.sh` and `scripts/run-tool.ps1`).

### Option 1: Install via `skills` CLI (Recommended)

Supports interactive agent selection across Antigravity, Claude Code, Codex, Cursor, Gemini CLI, etc.:

```bash
# Install for the current project
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard

# Or install globally across all projects
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard -g
```

### Option 2: Manual / Per-Agent Installation

| Agent | Project-scoped Path | Global Path |
| :--- | :--- | :--- |
| **Antigravity** | `.agents/skills/godori-oom-leak-guard` | `~/.gemini/config/skills/godori-oom-leak-guard` |
| **Claude Code** | `.claude/skills/godori-oom-leak-guard` | `~/.claude/skills/godori-oom-leak-guard` |
| **OpenAI Codex** | `.agents/skills/godori-oom-leak-guard` | `~/.codex/skills/godori-oom-leak-guard` |
| **Cursor** | `.cursor/skills/godori-oom-leak-guard` | `~/.cursor/skills/godori-oom-leak-guard` |
| **Gemini CLI / Universal** | `.agents/skills/godori-oom-leak-guard` | `~/.agents/skills/godori-oom-leak-guard` |

```bash
git clone https://github.com/JAICHANGPARK/godori.git /tmp/godori

# Antigravity (global) / Claude Code (global) / Codex (global) / Cursor (global)
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.gemini/config/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.claude/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.codex/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.cursor/skills/
```

- **Auto-install wrapper**: On first use, `run-tool.sh` (macOS/Linux) or `run-tool.ps1` (Windows) automatically installs and caches `godori@<VERSION>` under `~/.cache/godori/` (or `%LOCALAPPDATA%\godori\`), falling back to `godori` on `PATH` if present.
- **Local dev mode**: Run `make dev-install` and set `GODORI_DEV=1` to test local changes through the wrapper.

1. **Discover Go-version-aware OOM & leak rules**: `godori list --file-path path/to/file.go`
2. **Inspect remediation snippets**: `godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT`
3. **Verify before/after edits**: `godori scan <dir> --fast --format json --fail-on high` (plus `pprof --diff --mem-limit` / `bench`)

---

## Example Projects (`examples/`)

| Example | Description | Command |
| :--- | :--- | :--- |
| `examples/leaky-app` | Single-package leaks, escapes, padding + `--serve :6060` live `pprof` | `godori scan ./examples/leaky-app` |
| `examples/http-api-service` | Multi-package web API (`cache`, `handler`, `worker`, `cmd/server`) | `godori scan ./examples/http-api-service` |
| `examples/oom-incident-lab` | Runnable HTTP + Docker (`exit 137`) OOM, goroutine leak & GC thrash lab | `godori scan ./examples/oom-incident-lab` |
| `examples/stream-pipeline` | Library-only module with closure/boxing/fan-out bottlenecks | `godori bench ./examples/stream-pipeline` |
| `examples/clean-service` | Go 1.27 best-practice reference (`0` findings, `0` padding issues) | `godori scan ./examples/clean-service` |

---

## DevFest 2026 Presentation Slides (`slides/`)

Official GDG DevFest 2026 template presentation deck:
- **Slides & Notes**: [slides/README.md](./slides/README.md)
- **Offline Exports**: [godori-devfest-2026.pdf](./slides/godori-devfest-2026.pdf) | [godori-devfest-2026.pptx](./slides/godori-devfest-2026.pptx)

## Verification & Reliability

`godori` and the `godori-oom-leak-guard` skill are verified deterministically via `make verify` (GitHub Actions CI on Go 1.22 & latest):

- **20-Rule Static Accuracy**: `Precision = 100.0%` | `Recall = 100.0%` | `FPR = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)
- **Clean Control & Self-Dogfooding**: `0` findings on `examples/clean-service`; `0` HIGH findings and `0 B` padding waste on `godori` itself
- **Skill Integrity & E2E**: byte-identical `skills/` & `.agents/skills/` mirrors, 100% `SKILL.md` rule ID coverage, and `run-tool.sh` gate verification
- **Measured Fix Impact**: `-33.3%` struct size (`72 B -> 48 B`), `-98.4%` loop concat allocs, `-100.0%` preallocated slice allocs

See the full auto-generated scorecard at [docs/VERIFICATION.md](./docs/VERIFICATION.md) (`make verify-report`).

---

## Development & Contributing

```bash
make test         # go vet ./... && go test -race ./...
make build        # stripped ./bin/godori
make build-lite   # headless ./bin/godori-lite (-tags notui)
```

Contributions, issues, and PRs are welcome. Licensed under the [MIT License](./LICENSE).
