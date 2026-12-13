# Changelog

All notable changes to `godori` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v0.1.0] - 2026-12-13

### Added
- **Static & Compiler Analysis (`scan`, `escape`, `padding`, `goroutines`)**
  - Compiler escape analysis (`-gcflags="-m=2"`) with deduplication and categorization (`interface-boxing`, `pointer-return`, `closure-capture`, `dynamic-size`, `moved-to-heap`).
  - `go/types`-based struct padding analyzer with 8-byte memory block diagrams (Before/After) and exact byte/percentage savings.
  - 14 static OOM, memory-retention, goroutine, and resource-leak rules:
    - OOM & Retention: `MEMORY_UNBOUNDED_READALL`, `RESOURCE_UNCLOSED_HTTP_BODY`, `MEMORY_UNBOUNDED_MAP_GROWTH`, `MEMORY_SUBSLICE_RETENTION`, `OOM_MISSING_MEMLIMIT`, `MEMORY_TIME_AFTER_IN_LOOP`, `MEMORY_DEFER_IN_LOOP`, `RESOURCE_UNCLOSED_TICKER`, `MEMORY_LOOP_STRING_CONCAT`, `MEMORY_LOOP_SLICE_APPEND_NO_CAP`.
    - Goroutines & Concurrency: `GOROUTINE_UNBOUNDED_LOOP`, `GOROUTINE_NO_CANCEL`, `GOROUTINE_MISSING_CANCEL`, `GOROUTINE_WG_ADD_IN_GO` (including Go 1.25+ `wg.Go` and `errgroup.SetLimit` tracking).
- **Runtime `pprof` & OOM Early Warning (`pprof`, `bench`)**
  - Live & offline `pprof` analysis with goroutine stack clustering, `MemStats` arena bars (`HeapAlloc`, `HeapInuse`, `HeapIdle`, `Sys`, `GCCPUFraction`), and heap object size-class distribution.
  - Automatic Go 1.27 `/debug/pprof/goroutineleak` detection with graceful fallback on Go 1.22–1.26.
  - `--diff`, `--gc`, and `--mem-limit` flags for heap growth rate and Estimated Time to OOM (ETA) assessment.
  - CI prevention exit gates (`--fail-on`, `--fail-on-leak`, `--max-goroutines`, `--max-heap-mb` returning exit code `3`).
- **Interactive TUI, Fast Mode & Multi-Language i18n**
  - 5-tab Bubble Tea TUI (`Overview`, `Escapes`, `Padding`, `Goroutines`, `Bench`) and real-time `--pprof` monitor with OOM risk alerts.
  - `--fast` static-only scan mode and `-tags notui` headless lightweight build (`make build-lite`).
  - EN / 한국어 / 中文 / 日本語 support (`--lang en|ko|zh|ja` and live `L` toggle in TUI).
- **AI Agent Skill (`godori-oom-leak-guard`)**
  - Standalone skill at `skills/godori-oom-leak-guard/` (mirrored to `.agents/skills/godori-oom-leak-guard/`) with `run-tool.sh` / `run-tool.ps1` auto-installing wrappers.
  - Go-version-aware `godori list` and `godori explain` CLI subcommands.
- **Examples, Verification Suite & Go 1.22+ Compatibility**
  - Broadened module and dependency support to **Go 1.22+** (Go 1.22–1.27+).
  - Added 5 example modules (`leaky-app`, `http-api-service`, `stream-pipeline`, `clean-service`, and runnable `oom-incident-lab` with HTTP incident triggers + Docker `exit 137` reproduction).
  - Deterministic `evals/` suite (`Precision = 100.0%`, `Recall = 100.0%`, `FPR = 0.0%`), `docs/VERIFICATION.md`, and auto-generated `docs/assets/reliability-scorecard.svg`.
