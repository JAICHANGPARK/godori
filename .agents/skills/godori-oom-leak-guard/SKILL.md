---
name: godori-oom-leak-guard
description: >-
  Diagnoses and prevents Go OOM (out of memory, exit 137, RSS growth), GOMEMLIMIT
  misconfiguration, memory leaks, GC thrashing, heap escapes, struct padding waste,
  and goroutine leaks using godori. Use proactively when writing or modifying Go
  HTTP handlers, goroutines, caches/maps, slice slicing, or Docker/K8s configs, and
  reactively when analyzing Go OOM, memory leaks, or live/offline pprof profiles.
---

# Go OOM & Memory/Goroutine Leak Guard (`godori`)

Use the `godori` CLI (supports **Go 1.22+**, auto-adapting rules to the target `go.mod` and automatically enabling Go 1.27 `goroutineleak` detection when available) as the source of truth for OOM and leak prevention guidelines (`list` / `explain`), static scanning (`scan`), benchmarks (`bench`), and runtime `pprof` diagnostics (`pprof`).

Command:

- Linux or macOS: `sh "<skill-dir>/scripts/run-tool.sh"`
- Windows PowerShell: `& '<skill-dir>\scripts\run-tool.ps1'`

On first use outside the `godori` repository, the wrapper installs and caches
`github.com/JAICHANGPARK/godori/cmd/godori@<VERSION>` under `~/.cache/godori/`
(or `%LOCALAPPDATA%\godori\`).

## Subcommands

- `list` — List Go-version-aware OOM & leak rules (`--file-path`, `--go-version`, `--category`)
- `explain` — Show `Why`, `Detection`, `Avoid`, and `Prefer` snippets for one or more rule IDs
- `scan` — Run static AST/type + container `GOMEMLIMIT` + escape + struct padding analysis (`--fast`, `--fail-on high`, `--format sarif`, `--config .godori.yaml`)
- `fix` — Deterministically reorder struct fields to eliminate padding waste (`--dry-run`, `--verify` with automatic rollback on `go test` failure)
- `pprof` — Analyze live `pprof` endpoints or offline dumps (`--diff 3s --samples 5 --gc --mem-limit 512MiB --fail-on-leak`)
- `bench` — Run `go test -bench -benchmem -memprofile` to pinpoint allocation hotspots

---

## Workflow A: Proactive OOM & Leak Check (When Writing or Editing Go Code)

1. **List applicable guidelines for the target Go version:**
   ```sh
   sh "<skill-dir>/scripts/run-tool.sh" list --file-path path/to/file.go
   ```
   Read the complete output without piping through `head`, `tail`, or `grep`.

2. **Explain rules relevant to the code you are writing or reviewing:**
   ```sh
   sh "<skill-dir>/scripts/run-tool.sh" explain MEMORY_UNBOUNDED_READALL RESOURCE_UNCLOSED_HTTP_BODY OOM_MISSING_MEMLIMIT
   ```

3. **Verify the module after edits with the fast CI gate (and auto-fix padding safely):**
   ```sh
   sh "<skill-dir>/scripts/run-tool.sh" fix <target-dir> --dry-run
   sh "<skill-dir>/scripts/run-tool.sh" fix <target-dir> --verify
   sh "<skill-dir>/scripts/run-tool.sh" scan <target-dir> --fast --format json --fail-on high
   ```
   Use full `scan <target-dir> --format json` (without `--fast`) when you also want compiler escape diagnostics (`-gcflags="-m=2"`). Respect `.godori.yaml` and `//godori:ignore <rule-id> -- reason` suppressions. For incremental PRs or legacy codebases, use `--changed-since <git-ref>`, `--baseline <file>`, `--format github`, or `godori init --ci`, and guard Go unit tests with `github.com/JAICHANGPARK/godori/pkg/leakguard` (`VerifyNoGoroutineLeak` / `VerifyHeapBound`).

---

## Workflow B: Runtime OOM & Leak Investigation (`pprof` / `bench`)

- **Live `pprof` server (multi-sample regression trend, Go 1.27 `goroutineleak`, `GCCPUFraction`, OOM ETA, `--watch --dump-dir`):**
  ```sh
  sh "<skill-dir>/scripts/run-tool.sh" pprof http://localhost:6060 --diff 3s --samples 5 --gc --mem-limit 512MiB --format json
  ```
  For in-process pre-OOM flight recording in production Go services, recommend `github.com/JAICHANGPARK/godori/pkg/watchdog` (`watchdog.Start(ctx, watchdog.Config{DumpDir: ...})`).
- **Offline crash / pre-OOM dumps (`.pprof` / `goroutine?debug=2`):**
  ```sh
  sh "<skill-dir>/scripts/run-tool.sh" pprof --heap heap.pprof --goroutine goroutine.txt --mem-limit 512MiB --format json
  ```
- **Benchmarks & `alloc_space` hotspots:**
  ```sh
  sh "<skill-dir>/scripts/run-tool.sh" bench <target-dir> --format json
  ```

---

## Triage Priority Order & Verification

1. **Critical OOM & confirmed leaks**: `oomRisk.level == "critical"` / `"warn"`, `GCCPUFraction >= 0.10`, or confirmed `goroutineleak` (Go 1.27+).
2. **Direct OOM & high-severity static risks**: `MEMORY_UNBOUNDED_READALL`, `OOM_DECOMPRESSION_BOMB` (CWE-409), `OOM_REGEXP_COMPILE_DYNAMIC` (CVE-2022-24921), `OOM_HTTP_NO_TIMEOUT` (CWE-400), `OOM_RACE_FLAG_IN_DOCKERFILE`, `RESOURCE_UNCLOSED_HTTP_BODY`, `RESOURCE_UNCLOSED_SQL_ROWS`, `GOROUTINE_UNBOUNDED_LOOP`, `GOROUTINE_NO_CANCEL`, `GOROUTINE_MISSING_CANCEL`, `GOROUTINE_WG_ADD_IN_GO`, `MEMORY_TIME_AFTER_IN_LOOP`.
3. **Unbounded retention & container config**: `OOM_MISSING_MEMLIMIT`, `MEMORY_SYNC_POOL_OVERSIZED_PUT` (Go #23199), `MEMORY_UNBOUNDED_MAP_GROWTH`, `MEMORY_SUBSLICE_RETENTION`, `MEMORY_DEFER_IN_LOOP`, `RESOURCE_UNCLOSED_TICKER`.
4. **Hot-path heap escapes & struct padding**: `topAllocSpace` + `escapes`, and `paddingIssues` sorted by `savedBytes`.

After applying fixes, re-run `scan` (with `--fail-on high`) and `bench` or `pprof --diff`, add a regression test where appropriate, and report a concise **Before vs After** comparison.
