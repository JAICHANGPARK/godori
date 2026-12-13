# godori Verification Scorecard

- **Go Toolchain**: `go1.27.5` (`darwin/arm64`)
- **Reproduce**: `make verify`

## 1. 20-Rule Static Accuracy (Labeled Positive/Negative Corpus)

**Aggregate**: `Precision = 100.0%` | `Recall = 100.0%` | `F1 = 100.0%` | `False Positive Rate (FPR) = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)

| Rule ID | TP | FP | FN | TN | Precision | Recall | FPR |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `MEMORY_UNBOUNDED_READALL` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `RESOURCE_UNCLOSED_HTTP_BODY` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `GOROUTINE_UNBOUNDED_LOOP` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `GOROUTINE_NO_CANCEL` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `GOROUTINE_MISSING_CANCEL` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `GOROUTINE_WG_ADD_IN_GO` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_TIME_AFTER_IN_LOOP` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `OOM_MISSING_MEMLIMIT` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_UNBOUNDED_MAP_GROWTH` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_SUBSLICE_RETENTION` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_DEFER_IN_LOOP` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `RESOURCE_UNCLOSED_TICKER` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_LOOP_STRING_CONCAT` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_LOOP_SLICE_APPEND_NO_CAP` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `OOM_DECOMPRESSION_BOMB` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `RESOURCE_UNCLOSED_SQL_ROWS` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `OOM_HTTP_NO_TIMEOUT` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `MEMORY_SYNC_POOL_OVERSIZED_PUT` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `OOM_REGEXP_COMPILE_DYNAMIC` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |
| `OOM_RACE_FLAG_IN_DOCKERFILE` | 1 | 0 | 0 | 1 | 100.0% | 100.0% | 0.0% |

## 2. Example Projects & Self-Dogfooding (`godori scan --fast`)

| Target | Packages | Findings | High | Med | Low | Padding Saved | Scan Time |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `examples/leaky-app` | 1 | 12 | 8 | 2 | 2 | 24 B | 474 ms |
| `examples/http-api-service` | 4 | 15 | 10 | 4 | 1 | 24 B | 452 ms |
| `examples/oom-incident-lab` | 1 | 13 | 9 | 4 | 0 | 16 B | 438 ms |
| `examples/stream-pipeline` | 1 | 3 | 2 | 0 | 1 | 32 B | 263 ms |
| `examples/clean-service` | 1 | 0 | 0 | 0 | 0 | 0 B | 237 ms |
| `godori (self-dogfood)` | 11 | 24 | 0 | 5 | 19 | 0 B | 579 ms |

## 3. Agent Skill (`godori-oom-leak-guard`) Integrity & E2E

- `skills/godori-oom-leak-guard` and `.agents/skills/godori-oom-leak-guard` are verified byte-for-byte identical.
- Every rule ID referenced in `SKILL.md` resolves via `guidelines.Explain` and all 20 static rules exist in `guidelines.List("1.27", "")`.
- Wrapper script `run-tool.sh` verified end-to-end (`list`, `explain`, `scan --fail-on high` exit 0 on `clean-service`, non-zero on `leaky-app`).

## 4. Before vs After Measured Fix Impact

| Optimization | Before | After | Measured Delta |
| :--- | :--- | :--- | :--- |
| Struct field alignment (`BadEvent` -> `GoodEvent`) | 72 B | 48 B | **-33.3% (-24 B)** |
| Loop string concat (`+=` -> `strings.Builder` + `Grow`) | 63 allocs/op | 1 allocs/op | **-98.4%** |
| Loop slice append (`var out []int` -> `make([]int, 0, 512)`) | 7 allocs/op | 0 allocs/op | **-100.0%** |
| Cloud OOM handler (`ReadAll` + `resp.Body` + `Timeout` + `GOMEMLIMIT`) | 4 findings (H:3, M:1) | 0 findings | **-100.0%** |
