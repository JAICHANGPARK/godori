# godori (고도리)

> **Go + 도리(道理)** : Go 메모리와 고루틴이 돌아가는 도리를 꿰뚫어 보는 분석 도구  
> **고도리 (3마리 새)** : ① 힙 이스케이프 · 8B 메모리 블록 ② 고루틴 스폰 · 누수 위험 ③ 런타임 `pprof` · `goroutineleak` 3가지를 한 번에 잡습니다!

Go 1.27 기반의 **메모리 · 고루틴 통합 분석 도구 (CLI + TUI + Antigravity Agent Skill)** 입니다.  
별도의 코드 수정 없이 기존 Go 프로젝트(`go.mod` 디렉토리)를 바로 스캔해 **힙 이스케이프, Struct 패딩 & 8B 메모리 블록, 고루틴 스폰/누수 위험, 벤치마크 할당량, 실시간 `pprof` 및 Go 1.27 `goroutineleak`** 까지 한 번에 분석할 수 있습니다.

## 주요 기능

1. **프로젝트 즉시 스캔 (`scan`, `escape`, `padding`, `goroutines`)**
   - **Heap Escape Analysis**: `go build -gcflags="-m=2"` 결과를 파싱해 `interface-boxing`, `pointer-return`, `closure-capture`, `dynamic-size`, `moved-to-heap` 등으로 분류하고 소스 코드 스니펫과 함께 표시
   - **Struct Padding Analyzer**: `go/types` 기반으로 모든 Struct의 현재 바이트 크기·오프셋과 필드 재정렬 시 절감 가능한 바이트/비율 계산
   - **Goroutine & Memory Static Risks**:
     - `GOROUTINE_UNBOUNDED_LOOP`: 루프 내 제한(semaphore/errgroup) 없는 `go` 호출
     - `GOROUTINE_NO_CANCEL`: `context.Context` / `done` 신호 없는 무한 루프·블로킹 고루틴
     - `GOROUTINE_MISSING_CANCEL`: `context.WithCancel`/`WithTimeout` 반환 `cancel` 누락
     - `GOROUTINE_WG_ADD_IN_GO`: 고루틴 내부 `wg.Add` 레이스 위험
     - `MEMORY_TIME_AFTER_IN_LOOP`, `MEMORY_DEFER_IN_LOOP`, `RESOURCE_UNCLOSED_TICKER`, `MEMORY_LOOP_STRING_CONCAT`, `MEMORY_LOOP_SLICE_APPEND_NO_CAP`
     - **OOM & Retention Risks**: `MEMORY_UNBOUNDED_READALL`, `RESOURCE_UNCLOSED_HTTP_BODY`, `MEMORY_UNBOUNDED_MAP_GROWTH`, `MEMORY_SUBSLICE_RETENTION`, `OOM_MISSING_MEMLIMIT`
2. **벤치마크 & 프로파일 실행 (`bench`)**
   - `go test -bench -benchmem -memprofile` 실행 후 `alloc_space` / `alloc_objects` 상위 함수 추출
3. **실시간/오프라인 `pprof` + OOM 리스크 조기 경보 (`pprof`)**
   - `heap` + `goroutine?debug=2` 스택 클러스터링 + Go 1.27 내장 `goroutineleak` 자동 감지
   - `--diff 3s` 옵션으로 시간차 스냅샷 비교(증가하는 힙/고루틴 추적)
   - `--mem-limit 512MiB`, `--gc` 옵션으로 `GCCPUFraction`·메모리 사용률(%)·OOM 예상 도달 시간(ETA) 평가
4. **CI/배포 방지 게이트 (`--fail-on`, `--fail-on-leak`, `--max-goroutines`, `--max-heap-mb`)**
   - 임계값 초과 시 exit code `3` 반환으로 OOM/누수 위험 코드 머지 차단
4. **인터랙티브 TUI (`tui`)**
   - `Bubble Tea` + `Lip Gloss` 기반 5탭 대시보드(Overview / Escapes / Padding / Goroutines / Bench) 및 실시간 `--pprof` 모니터링 모드
5. **Antigravity Agent Skill (`.agents/skills/go-memory-goroutine-analyzer/`)**
   - AI 에이전트가 `--format json` 결과를 읽어 우선순위를 판단하고 코드 수정 후 Before/After를 검증하는 워크플로 포함

## 빌드 및 실행

```bash
# 빌드 또는 전역 설치
go build -o ./bin/godori ./cmd/godori
# 또는: go install github.com/JAICHANGPARK/godori/cmd/godori@latest

# 1) 내가 개발한 Go 프로젝트 바로 분석하기 (TUI / CLI / 파일 저장)
./bin/godori tui /path/to/your-go-project
./bin/godori scan /path/to/your-go-project --format md --out report.md

# 2) 샘플 프로젝트 전체 스캔 (Text / JSON / Markdown)
./bin/godori scan ./examples/leaky-app
./bin/godori scan ./examples/leaky-app --format json
./bin/godori scan ./examples/leaky-app --format md

# 2) 벤치마크 + pprof 메모리 프로파일
./bin/godori bench ./examples/leaky-app

# 3) 인터랙티브 TUI (프로젝트 모드)
./bin/godori tui ./examples/leaky-app

# 4) 실시간 pprof 서버 데모 + 분석
(cd examples/leaky-app && go run . --serve :6060)
# 다른 터미널에서:
./bin/godori pprof http://localhost:6060 --diff 2s
./bin/godori tui --pprof http://localhost:6060
```

## 테스트

```bash
go vet ./...
go test -race -v ./...
```

## 포함된 예제 프로젝트 (`examples/`)

| 예제 | 설명 | 실행 예시 |
| :--- | :--- | :--- |
| `examples/leaky-app` | 단일 패키지 종합 누수/이스케이프/패딩 + `--serve :6060` 라이브 `pprof` | `./bin/godori scan ./examples/leaky-app` |
| `examples/http-api-service` | 멀티 패키지(`cache`, `handler`, `worker`, `cmd/server`) 웹 API 안티패턴 | `./bin/godori scan ./examples/http-api-service` |
| `examples/stream-pipeline` | 클로저/인터페이스 박싱/슬라이스 미할당/팬아웃 고루틴 병목 예제 | `./bin/godori bench ./examples/stream-pipeline` |
| `examples/clean-service` | Go 1.27 모범 사례(`wg.Go`, 세마포어, `NewTimer`, Struct 정렬) — 0건 경고 검증 | `./bin/godori scan ./examples/clean-service` |

## 발표 자료 (`slides/`)

GDG DevFest 2026 공식 템플릿 기반으로 제작된 발표 슬라이드가 [slides/README.md](./slides/README.md)에 정리되어 있으며, 오프라인 PDF/PPTX 및 Google Slides 링크를 제공합니다.
