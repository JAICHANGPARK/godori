# Go Memory, OOM & Goroutine Remediation Patterns

## 1. Goroutine & Resource Leaks

- **`GOROUTINE_UNBOUNDED_LOOP`**: Bound concurrency using a buffered semaphore channel (`sem := make(chan struct{}, maxWorkers)`), a fixed worker pool, or `golang.org/x/sync/errgroup` with `g.SetLimit(n)`.
- **`GOROUTINE_NO_CANCEL`**: Pass `ctx context.Context` (or a `done <-chan struct{}`) and select on `<-ctx.Done()` in loops and channel waits.
- **`GOROUTINE_MISSING_CANCEL`**: Always `defer cancel()` immediately after `context.WithCancel` / `WithTimeout` / `WithDeadline`.
- **`GOROUTINE_WG_ADD_IN_GO`**: Call `wg.Add(1)` before `go func()`, or use Go 1.25+ `wg.Go(func() { ... })`.
- **`MEMORY_TIME_AFTER_IN_LOOP`**: Replace `time.After(d)` inside `for`/`select` loops with a single `timer := time.NewTimer(d); defer timer.Stop()` and `timer.Reset(d)`.
- **`MEMORY_DEFER_IN_LOOP`**: Extract the loop iteration body into a helper function so `defer` runs at the end of each iteration.
- **`RESOURCE_UNCLOSED_TICKER`**: Call `defer ticker.Stop()` immediately after `time.NewTicker(d)`.
- **`RESOURCE_UNCLOSED_HTTP_BODY`**: Call `defer resp.Body.Close()` immediately after checking `if err != nil` on `http.Get` / `client.Do`.

## 2. OOM & Memory Retention Risks

- **`MEMORY_UNBOUNDED_READALL`**: Never pass raw `req.Body` or `resp.Body` to `io.ReadAll`. Wrap with `io.LimitReader(r, maxBytes)` / `http.MaxBytesReader(w, r.Body, maxBytes)` or stream via `io.Copy` / `json.NewDecoder`.
- **`MEMORY_UNBOUNDED_MAP_GROWTH`**: Add a max-size/LRU eviction policy, TTL cleanup with `delete`/`clear`/`maps.DeleteFunc`, or periodic map replacement so long-lived maps cannot grow until OOM.
- **`MEMORY_SUBSLICE_RETENTION`**: Copy the small subslice before returning or storing it (`bytes.Clone(b[:n])`, `slices.Clone(s[:n])`, or `copy`) so the large backing array can be garbage collected.
- **`OOM_MISSING_MEMLIMIT`**: Set `ENV GOMEMLIMIT=<80-90% of container limit>` in `Dockerfile`, or call `runtime/debug.SetMemoryLimit` (or `go.uber.org/automemlimit`) at startup so the GC runs aggressively before the kernel OOM killer (exit 137) strikes.

## 3. Heap Escapes & Allocations

- **`interface-boxing`**: Avoid passing concrete values to `any`/`interface{}` on hot paths; use typed helpers or generics.
- **`pointer-return`**: Return small structs by value instead of `*T` when mutation/sharing is not required.
- **`closure-capture`**: Avoid capturing mutable locals in returned closures on hot paths; pass parameters explicitly or use a small struct method.
- **`dynamic-size` / `MEMORY_LOOP_SLICE_APPEND_NO_CAP`**: Preallocate slices with `make([]T, 0, n)` or reuse buffers via `sync.Pool`.
- **`MEMORY_LOOP_STRING_CONCAT`**: Replace `s += ...` in loops with `strings.Builder` (and `b.Grow(...)`).

## 4. Struct Padding

Sort struct fields from largest alignment to smallest alignment (`int64`/pointers/slices/strings -> `int32`/`float32` -> `int16` -> `bool`/`byte`) and place zero-sized fields (`struct{}`, `[0]T`) first.

## 5. Go 1.27 `goroutineleak` & CI Prevention Gates

- **Live `goroutineleak`**: Go 1.27's `runtime/pprof` includes `/debug/pprof/goroutineleak?debug=2`, identifying unreachable blocked goroutines. Prefer `confirmedLeaks` from `godori pprof` over guessing from wait durations alone.
- **CI Gates**: Enforce `godori scan . --fail-on high` on PRs and `godori pprof <url> --diff 5s --gc --mem-limit 512MiB --fail-on-leak --max-goroutines 500` in staging/load tests (exit code `3` on policy violation).
- **Regression Tests**: On Go 1.27+, verify fixed concurrent code under `pprof.Lookup("goroutineleak")` or `testing/synctest` so leaked goroutines fail `go test`.
