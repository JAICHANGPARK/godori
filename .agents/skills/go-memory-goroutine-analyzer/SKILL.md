---
name: go-memory-goroutine-analyzer
description: >-
  Diagnoses and prevents Go OOM (out of memory, exit 137, RSS growth), GOMEMLIMIT
  misconfiguration, memory allocations, heap escapes, struct padding waste, goroutine
  leaks, and unbounded concurrency using godori. Use when the user asks to analyze,
  monitor, or fix Go OOM, memory leaks, GC pressure, heap escapes, goroutine leaks,
  or pprof profiles (live or offline).
---

# Go Memory, OOM & Goroutine Analyzer (`godori`)

Use `godori` to turn raw Go compiler diagnostics, AST/type checks, benchmarks, and `pprof`
data into compact, line-mapped JSON or Markdown reports before proposing or applying fixes.

## Workflow

1. **Run baseline project scan**
   Execute [run-goscope.sh](./scripts/run-goscope.sh) against the target Go module directory:
   ```sh
   sh ".agents/skills/go-memory-goroutine-analyzer/scripts/run-goscope.sh" scan <target-dir> --format json
   ```

2. **Collect runtime & OOM evidence (when available)**
   - If benchmarks exist in `<target-dir>`:
     ```sh
     sh ".agents/skills/go-memory-goroutine-analyzer/scripts/run-goscope.sh" bench <target-dir> --format json
     ```
   - If a live `pprof` HTTP server URL is provided (e.g. `http://localhost:6060`):
     ```sh
     sh ".agents/skills/go-memory-goroutine-analyzer/scripts/run-goscope.sh" pprof <url> --diff 3s --gc --mem-limit 512MiB --format json
     ```
   - If offline crash/pre-OOM dumps (`.pprof` / `goroutine?debug=2`) are provided:
     ```sh
     sh ".agents/skills/go-memory-goroutine-analyzer/scripts/run-goscope.sh" pprof --heap heap.pprof --goroutine goroutine.txt --mem-limit 512MiB --format json
     ```

3. **Triage in priority order**
   1. **Critical OOM & confirmed leaks**: `oomRisk.level == "critical"` / `"warn"`, `GC CPU >= 10%`, or confirmed `goroutineleak` (Go 1.27+).
   2. **Direct OOM & high-severity static risks**: `MEMORY_UNBOUNDED_READALL`, `RESOURCE_UNCLOSED_HTTP_BODY`, `GOROUTINE_UNBOUNDED_LOOP`, `GOROUTINE_NO_CANCEL`, `GOROUTINE_MISSING_CANCEL`, `GOROUTINE_WG_ADD_IN_GO`, `MEMORY_TIME_AFTER_IN_LOOP`.
   3. **Unbounded retention & resource leaks**: `MEMORY_UNBOUNDED_MAP_GROWTH`, `MEMORY_SUBSLICE_RETENTION`, `OOM_MISSING_MEMLIMIT`, `MEMORY_DEFER_IN_LOOP`, `RESOURCE_UNCLOSED_TICKER`.
   4. **Hot-path heap escapes & allocations** (`topAllocSpace` + `escapes` matching hot functions).
   5. **Struct padding** (`paddingIssues` sorted by `savedBytes` on frequently allocated structs).

4. **Apply idiomatic fixes, add regression guardrails & verify**
   - Consult [patterns.md](./references/patterns.md) for exact remediation patterns, `GOMEMLIMIT` sizing, and leak-regression tests.
   - Re-run `scan` (with `--fail-on high` as a CI gate) and `bench` or `pprof --diff` after editing, and report a concise **Before vs After** comparison.
