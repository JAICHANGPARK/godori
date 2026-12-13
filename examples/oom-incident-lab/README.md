# OOM & Leak Incident Lab (`examples/oom-incident-lab`)

실제 장애(OOMKilled `exit 137`, 무제한 캐시 릭, 고루틴 누수 폭증, 서브슬라이스 백킹 배열 릭, HTTP Body 미닫기, GC 스래싱)를 직접 재현하고 `godori`로 정적 차단·실시간 모니터링·수정 검증까지 수행하는 실습 예제입니다.

---

## 1. 배포 전 정적 게이트 (`godori scan`)

```bash
# 1) 전체 OOM·누수·패딩·이스케이프 리스크 확인
godori scan ./examples/oom-incident-lab

# 2) CI 차단 게이트 (high 심각도 탐지 시 exit code 3 반환)
godori scan ./examples/oom-incident-lab --fast --fail-on high
```

탐지되는 주요 규칙:
- `OOM_MISSING_MEMLIMIT`: `Dockerfile`에 `GOMEMLIMIT` / `debug.SetMemoryLimit` 누락
- `MEMORY_UNBOUNDED_READALL`: `ReadAllBody`의 무제한 `io.ReadAll(r.Body)`
- `RESOURCE_UNCLOSED_HTTP_BODY`: `FetchUpstreamUnclosed`의 `resp.Body.Close()` 누락
- `MEMORY_UNBOUNDED_MAP_GROWTH`: `LeakStore.Put`의 무제한 맵 증가
- `MEMORY_SUBSLICE_RETENTION`: `ExtractHeader`의 `raw[:32]` 백킹 배열 고정
- `GOROUTINE_UNBOUNDED_LOOP` & `GOROUTINE_NO_CANCEL`: `SpawnLeakedGoroutines`
- `GOROUTINE_MISSING_CANCEL`: `StartLeakedTimeout`의 `cancel` 누락

---

## 2. 실시간 장애 재현 & 모니터링 (`godori pprof` / `tui`)

터미널 1에서 장애 실험실 서버를 실행합니다:

```bash
cd examples/oom-incident-lab

# 수동 트리거 모드:
go run . --addr :6060

# 또는 자동 백그라운드 누수 시나리오 (heap | goroutine | subslice | all):
go run . --addr :6060 --scenario=all
```

터미널 2에서 장애 트리거를 호출하고 `godori`로 모니터링합니다:

```bash
# 힙 릭 (요청당 2MB 무제한 맵 적재)
curl "http://localhost:6060/incident/cache-leak?mb=2"

# 서브슬라이스 릭 (32B만 보관하지만 4MB 백킹 배열 전체가 GC되지 않음)
curl "http://localhost:6060/incident/subslice?mb=4"

# 고루틴 릭 (영원히 블로킹되는 고루틴 20개 생성)
curl "http://localhost:6060/incident/goroutine-leak?n=20"

# HTTP Response Body 미닫기 + context.WithTimeout cancel 누락
curl "http://localhost:6060/incident/http-leak"

# GC Thrashing 유발 (GCCPUFraction 급등)
curl "http://localhost:6060/incident/gc-thrash?rounds=300"

# 대용량 단일 요청 OOM 스파이크
head -c 8388608 /dev/zero | curl -X POST --data-binary @- http://localhost:6060/incident/readall
```

실시간 감지 및 OOM ETA 확인:

```bash
# 3초 간격 Diff + 강제 GC + 64MiB 한도 기준 OOM 위험도/ETA 계산 + 누수 시 exit 3
godori pprof http://localhost:6060 --diff 3s --gc --mem-limit 64MiB --fail-on-leak

# 인터랙티브 라이브 TUI 모니터링
godori tui --pprof http://localhost:6060 --mem-limit 64MiB --gc
```

---

## 3. 컨테이너 `OOMKilled (exit 137)` 재현 (Docker)

```bash
cd examples/oom-incident-lab
docker build -t godori-oom-lab .

# GOMEMLIMIT 없이 64MB 메모리 제한으로 실행 → 빠르게 OOMKilled (exit 137) 발생
docker run --rm --memory=64m -p 6060:6060 godori-oom-lab --addr :6060 --scenario=heap
```

---

## 4. `godori-oom-leak-guard` 스킬로 수정 & Before/After 검증

`godori-oom-leak-guard` 스킬을 사용해 위 안티패턴(`io.LimitReader`, `defer resp.Body.Close()`, `bytes.Clone`, 맵 크기 상한/`clear`, `errgroup.SetLimit` + `ctx.Done()`, `GOMEMLIMIT`)을 적용한 뒤 다시 `godori scan ./examples/oom-incident-lab --fast --fail-on high`로 통과 여부를 확인합니다.
