# godori (고도리)

[![Go Version](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)
[![GDG DevFest 2026](https://img.shields.io/badge/GDG_DevFest-2026-4285F4?logo=google&logoColor=white)](./slides/README.md)

[English](./README.md) | [한국어](./README.ko.md) | [日本語](./README.ja.md) | [中文](./README.zh-CN.md)

> **Go + 도리(道理)**: Go 메모리와 고루틴이 돌아가는 도리를 꿰뚫어 보는 분석 도구  
> **고도리 (3마리 새)**: ① 힙 이스케이프 · 8B 메모리 블록 ② 고루틴 누수 · OOM 위험 ③ 런타임 `pprof` · `goroutineleak` 3가지를 한 번에 잡습니다.

`godori` is a **zero-intrusion, single-binary Go 1.27 memory & goroutine analyzer** (CLI + Bubble Tea TUI + Antigravity Agent Skill). Point it at any `go.mod` directory or live `pprof` endpoint without modifying application code to diagnose heap escapes, struct padding waste, goroutine leaks, container OOM risks, and benchmark allocations.

---

## Why `godori`?

| Capability | `go tool pprof` | `golangci-lint` / `fieldalignment` | `uber-go/goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: |
| Zero-intrusion project scan (`go.mod` dir) | - | Yes | - | **Yes** |
| 8-byte Struct Memory Block diagram (Before/After) | - | Text warning only | - | **Yes (CLI + TUI)** |
| Compiler `-gcflags="-m=2"` deduplication & classification | - | - | - | **Yes** |
| Goroutine spawn map (`go`, `wg.Go`, `errgroup.Go`) | - | Partial | Runtime only | **Yes** |
| Cloud OOM static rules (`ReadAll`, `GOMEMLIMIT`, HTTP body) | - | Partial | - | **Yes (14 rules)** |
| Go 1.27 `goroutineleak` + `MemStats` arena + OOM ETA | Manual | - | Test-only | **Yes** |
| AI-native JSON (`encoding/json/v2`) & Agent Skill | - | - | - | **Yes** |
| Lightweight CI mode (`--fast`, `-tags notui`, exit gates) | - | Yes | - | **Yes** |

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
# 1. Full project scan (escapes + 8B padding blocks + 14 static rules)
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
```

---

## Cloud & Kubernetes OOM Debugging Playbook

When debugging a Pod approaching `OOMKilled` (exit code 137):

```bash
# Forward pprof port from your Kubernetes pod
kubectl port-forward pod/my-api-7d9f8 6060:6060

# Run live diff with container memory limit, forced GC, and CI/alerting gate
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# Or watch live memory blocks, goroutine clusters, and OOM headroom in TUI
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc
```

`godori` checks:
- **Container `GOMEMLIMIT` readiness** (`OOM_MISSING_MEMLIMIT` static check across `go.mod`, `Dockerfile`, `*.yaml`, `debug.SetMemoryLimit`, `automemlimit`).
- **Heap growth rate & Estimated Time to OOM** (`--diff` + `--mem-limit`).
- **Confirmed `goroutineleak` clusters** via Go 1.27's native runtime leak detector.
- **Unbounded allocations** (`io.ReadAll`, unclosed `http.Response.Body`, unbounded global `map` caches, sub-slice backing array retention).

---

## Static Detection Rules (14 Rules)

| Severity | Rule ID | Category | Description & Recommended Fix |
| :--- | :--- | :--- | :--- |
| **HIGH** | `GOROUTINE_UNBOUNDED_LOOP` | `goroutine` | Unbounded `go` inside loop -> bound with semaphore channel or `errgroup.SetLimit` |
| **HIGH** | `GOROUTINE_NO_CANCEL` | `goroutine` | Infinite loop / channel wait without `ctx` or `done` -> select on `<-ctx.Done()` |
| **HIGH** | `GOROUTINE_MISSING_CANCEL` | `goroutine` | Discarded `context.WithCancel`/`WithTimeout` cancel -> `defer cancel()` |
| **HIGH** | `GOROUTINE_WG_ADD_IN_GO` | `goroutine` | `wg.Add(1)` inside `go func()` race -> call before `go` or use `wg.Go()` |
| **HIGH** | `MEMORY_TIME_AFTER_IN_LOOP` | `memory` | `time.After` inside loop -> reuse `time.NewTimer` with `Reset` |
| **HIGH** | `MEMORY_UNBOUNDED_READALL` | `memory` | Unbounded `io.ReadAll` -> wrap with `http.MaxBytesReader` or `io.LimitReader` |
| **HIGH** | `RESOURCE_UNCLOSED_HTTP_BODY` | `resource` | `resp.Body` not closed -> `defer resp.Body.Close()` |
| **MED** | `OOM_MISSING_MEMLIMIT` | `memory` | Containerized Go service without `GOMEMLIMIT` / `SetMemoryLimit` |
| **MED** | `MEMORY_UNBOUNDED_MAP_GROWTH` | `memory` | Global/long-lived map written without `delete`/`clear`/eviction cap |
| **MED** | `MEMORY_DEFER_IN_LOOP` | `resource` | `defer` inside loop -> extract iteration to helper function |
| **MED** | `RESOURCE_UNCLOSED_TICKER` | `resource` | `time.NewTicker` without `Stop()` -> `defer ticker.Stop()` |
| **LOW** | `MEMORY_SUBSLICE_RETENTION` | `memory` | Returning sub-slice of large `ReadAll`/`ReadFile` buffer -> `bytes.Clone` |
| **LOW** | `MEMORY_LOOP_STRING_CONCAT` | `memory` | String `+=` inside loop -> `strings.Builder` with `Grow` |
| **LOW** | `MEMORY_LOOP_SLICE_APPEND_NO_CAP` | `memory` | Zero-cap slice `append` in loop -> `make([]T, 0, n)` |

---

## Antigravity Agent Skill

The repository includes a ready-to-use Antigravity Agent Skill at [`.agents/skills/go-memory-goroutine-analyzer/`](./.agents/skills/go-memory-goroutine-analyzer/SKILL.md):

1. Runs `run-godori.sh scan <dir> --format json` (and `bench` / `pprof --diff --mem-limit`).
2. Triages confirmed `goroutineleak`, `critical` OOM risks, and `high` findings first.
3. Applies idiomatic fixes using [`references/patterns.md`](./.agents/skills/go-memory-goroutine-analyzer/references/patterns.md).
4. Re-runs `godori` and reports a Before vs After comparison.

---

## Example Projects (`examples/`)

| Example | Description | Command |
| :--- | :--- | :--- |
| `examples/leaky-app` | Single-package leaks, escapes, padding + `--serve :6060` live `pprof` | `godori scan ./examples/leaky-app` |
| `examples/http-api-service` | Multi-package web API (`cache`, `handler`, `worker`, `cmd/server`) | `godori scan ./examples/http-api-service` |
| `examples/stream-pipeline` | Library-only module with closure/boxing/fan-out bottlenecks | `godori bench ./examples/stream-pipeline` |
| `examples/clean-service` | Go 1.27 best-practice reference (`0` findings, `0` padding issues) | `godori scan ./examples/clean-service` |

---

## DevFest 2026 Presentation Slides (`slides/`)

Official GDG DevFest 2026 template presentation deck:
- **Slides & Notes**: [slides/README.md](./slides/README.md)
- **Offline Exports**: [godori-devfest-2026.pdf](./slides/godori-devfest-2026.pdf) | [godori-devfest-2026.pptx](./slides/godori-devfest-2026.pptx)

## Development & Contributing

```bash
make test         # go vet ./... && go test -race ./...
make build        # stripped ./bin/godori
make build-lite   # headless ./bin/godori-lite (-tags notui)
```

Contributions, issues, and PRs are welcome. Licensed under the [MIT License](./LICENSE).
