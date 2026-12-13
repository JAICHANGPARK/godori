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
  <a href="./README.md">English</a> | <a href="./README.ko.md">한국어</a> | <a href="./README.ja.md">日本語</a> | <a href="./README.zh-CN.md">中文</a> | <a href="./docs/FAQ.ko.md">FAQ</a>
</p>

<p align="center">
  <img src="./docs/assets/demo.ko.gif" alt="godori 인터랙티브 튜토리얼 데모" width="100%" />
</p>

> **화면별 가이드 (`godori tui`)**
> 1. **Overview (개요)**: 1초 내 전체 스캔 요약 및 심각도순(`HIGH`) OOM·누수 우선 경고
> 2. **Heap Escapes (힙 이스케이프)**: Go 컴파일러(`-gcflags="-m=2"`) 근거로 GC 부담을 늘리는 정확한 코드 라인 추적
> 3. **Memory Blocks (8B 메모리 블록)**: 8바이트 패딩(`..`) 시각화 + `f` 키로 자동 수정 Diff 미리보기 (`[/]` 스크롤)
> 4. **Goroutines & Risks (고루틴 · 위험)**: `s` 키 심각도 필터, `Enter` 키 Avoid/Prefer 수정 가이드, `L` 키 실시간 다국어 전환 (`EN` / `한국어` / `中文` / `日本語`)

> **Go + 도리(道理)**: Go 메모리와 고루틴이 돌아가는 도리를 꿰뚫어 보는 분석 도구  
> **고도리 (3마리 새)**: ① 힙 이스케이프 · 8B 메모리 블록 ② 고루틴 누수 · OOM 위험 ③ 런타임 `pprof` · `goroutineleak` 3가지를 한 번에 잡습니다.

`godori`는 대상 프로젝트의 코드를 **단 한 줄도 수정하지 않고** `go.mod` 디렉토리(Go 1.22~1.27+)나 실시간 `pprof` 엔드포인트를 바로 분석하는 **단일 바이너리 Go 1.22+ 메모리·고루틴 분석 도구**입니다 (CLI + Bubble Tea TUI + Antigravity Agent Skill).

---

## 왜 단순 AI 프롬프트 대신 `godori`인가요?

AI에게 *"내 Go 코드 메모리 릭 고쳐줘"*라고 프롬프트하는 방식은 컴파일러 사실이나 런타임 프로파일 없이 텍스트 추측에 의존합니다. `godori`는 개발자와 AI 에이전트 모두에게 **결정론적 컴파일러·런타임 근거**를 제공합니다:

| 비교 항목 | 단순 AI 프롬프트 | **`godori`** |
| :--- | :--- | :--- |
| **컴파일러·타입 근거** | 텍스트만으로 이스케이프·크기 추측 | `-gcflags="-m=2"` + `go/types` 정확한 바이트 오프셋 + 함수 간 호출 그래프 파싱 |
| **검증된 안전 자동 수정** | 테스트가 깨질 수 있는 임의 수정 | `godori fix --verify`가 주석·태그를 보존하며 AST 필드 재정렬 후 `go test` 실행 및 **실패 시 자동 롤백** |
| **런타임 · OOM 추세** | 실행 중인 Pod/힙 상태 조회 불가 | 다중 샘플 `--diff --samples 5 --gc --mem-limit` 선형 회귀 + Go 1.27 `goroutineleak` |
| **CI · 팀 거버넌스** | 실행할 때마다 결과가 달라짐 | `.godori.yaml`, `//godori:ignore` 사유 추적, `--format sarif`/`github`, 종료 코드 `3` CI 게이트 |

| 기능 | `go tool pprof` | `golangci-lint` / `fieldalignment` | `uber-go/goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: |
| 코드 수정 없는 프로젝트 스캔 (`go.mod`) | - | 지원 | - | **지원** |
| 8바이트 구조체 메모리 블록 다이어그램 (전/후) | - | 텍스트 경고만 | - | **지원 (CLI + TUI)** |
| 컴파일러 `-gcflags="-m=2"` 중복 제거·분류 | - | - | - | **지원** |
| 고루틴 생성 맵 (`go`, `wg.Go`, `errgroup.Go`) | - | 일부 | 런타임 전용 | **지원** |
| 클라우드 OOM·CVE 규칙 (`ReadAll`, 압축 폭탄, `GOMEMLIMIT`, HTTP/SQL/Regex/Docker) | - | 일부 | - | **지원 (20개 규칙)** |
| Go 1.27 `goroutineleak` + `MemStats` 아레나 + OOM ETA | 수동 | - | 테스트 전용 | **지원** |
| AI 네이티브 JSON (`encoding/json`) & 에이전트 스킬 | - | - | - | **지원** |
| 경량 CI 모드 (`--fast`, `-tags notui`, 실패 게이트) | - | 지원 | - | **지원** |

---

## 검증 및 신뢰성 (`make verify`)

20개 정적 규칙의 정밀도·재현율과 수정 전후(Before → After) 메모리·할당 절감 효과는 [`evals/eval_test.go`](./evals/eval_test.go)에서 자동으로 측정·검증됩니다 (`Precision = 100.0%`, `Recall = 100.0%`, `FPR = 0.0%`):

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori 검증 및 신뢰성 스코어카드" width="100%" />
</p>

```mermaid
xychart-beta
    title "godori 실측 정확도 및 최적화 절감률 (%)"
    x-axis ["정밀도(Precision)", "재현율(Recall)", "구조체 크기", "문자열 할당", "슬라이스 할당", "클라우드 OOM"]
    y-axis "점수 / 절감률 (%)" 0 --> 100
    bar [100.0, 100.0, 33.3, 98.4, 100.0, 100.0]
```

- 전체 검증 리포트: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)
- 로컬 재현: `make verify` (차트·리포트 재생성: `make verify-report`)

---

## 출력 미리보기

### 1. 8바이트 구조체 메모리 블록 (`godori padding`)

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

### 2. 클라우드 OOM 위험 · 런타임 아레나 · 블록 크기 분포 (`godori pprof --diff --mem-limit`)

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

## 설치 방법

```bash
# 최신 CLI + TUI 설치
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# 또는 소스에서 빌드
make build        # 전체 CLI + Bubble Tea TUI (./bin/godori)
make build-lite   # TUI 의존성 없는 경량 헤드리스 CLI (./bin/godori-lite)
make install      # $GOPATH/bin에 바이너리 설치
```

---

## 빠른 시작 & CLI 레퍼런스

```bash
# 1. 전체 프로젝트 스캔 (컴파일러 이스케이프 + 8B 패딩 블록 + 20개 정적 규칙)
godori scan /path/to/your-go-project

# 2. 초고속 CI / pre-commit 스캔 (컴파일러 빌드 생략, ~50-80ms)
godori scan /path/to/your-go-project --fast --fail-on high

# 3. Markdown 또는 JSON 리포트 파일 저장
godori scan ./examples/leaky-app --format md --out report.md
godori scan ./examples/leaky-app --format json

# 4. 8B 구조체 메모리 블록 및 벤치마크 분석
godori padding ./examples/leaky-app
godori bench ./examples/stream-pipeline

# 5. 인터랙티브 5탭 Bubble Tea TUI 실행 (`L` 키로 EN / 한국어 / 中文 / 日本語 전환)
godori tui ./examples/leaky-app
godori scan --fast --lang ko ./examples/leaky-app

# 6. 제로 설정 팀 온보딩 & PR 증분/베이스라인 CI
godori init --ci
godori scan . --fast --write-baseline .godori-baseline.json
godori scan . --fast --baseline .godori-baseline.json --changed-since origin/main --format github --fail-on high
```

### `go test` 누수 가드 (`pkg/leakguard`)

테스트 코드에 제로 의존성 고루틴 누수·라이브 힙 상한 검증을 바로 추가할 수 있습니다:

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

## 클라우드 · Kubernetes OOM 장애 대응 플레이북

운영 중인 Pod에서 `OOMKilled` (`exit code 137`) 징후가 보일 때:

```bash
# 1. Kubernetes Pod의 pprof 포트 포워딩
kubectl port-forward pod/my-api-7d9f8 6060:6060

# 2. 컨테이너 메모리 한도(--mem-limit) + 강제 GC(--gc) + 누수 게이트(--fail-on-leak)
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# 3. 상시 감시 & OOM 직전 힙·고루틴 덤프 자동 저장(--watch --dump-dir)
godori pprof http://localhost:6060 --watch --interval 5s --mem-limit 512MiB --dump-dir ./dumps

# 4. 실시간 TUI 모니터링
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc
```

프로덕션 서비스 내부에서 Pod가 `OOMKilled` 되기 전에 자동으로 덤프를 남기려면 [`pkg/watchdog`](./pkg/watchdog/watchdog.go)를 `main()`에 추가하세요:

```go
wd := watchdog.Start(ctx, watchdog.Config{DumpDir: "/var/log/godori-dumps"})
defer wd.Stop()
```

`godori`가 자동 점검하는 항목:
- **컨테이너 `GOMEMLIMIT` 설정 여부** (`go.mod`, `Dockerfile`, `*.yaml`, `debug.SetMemoryLimit`, `automemlimit` 검사 — `OOM_MISSING_MEMLIMIT`)
- **힙 증가 속도 및 OOM 도달 예상 시간(ETA)** (`--diff` + `--mem-limit`)
- **확정 `goroutineleak` 클러스터** (Go 1.27 네이티브 런타임 누수 탐지기 연동)
- **무제한 할당 및 리소스 누수** (`io.ReadAll`, 압축 폭탄, 미닫힌 `http.Response.Body`/`*sql.Rows`, 전역 `map` 캐시, `subslice` 참조 유지)

---

## 정적 탐지 규칙 (20 Rules)

| 심각도 | Rule ID | 카테고리 | 탐지 내용 및 권장 수정 |
| :--- | :--- | :--- | :--- |
| **HIGH** | `GOROUTINE_UNBOUNDED_LOOP` | `goroutine` | 루프 내 무제한 `go` 생성 -> 세마포어 채널 또는 `errgroup.SetLimit`으로 제한 |
| **HIGH** | `GOROUTINE_NO_CANCEL` | `goroutine` | `ctx`/`done` 없는 무한 루프 또는 채널 대기 -> `<-ctx.Done()` select 처리 |
| **HIGH** | `GOROUTINE_MISSING_CANCEL` | `goroutine` | `context.WithCancel`/`WithTimeout`의 `cancel` 미호출 -> 즉시 `defer cancel()` |
| **HIGH** | `GOROUTINE_WG_ADD_IN_GO` | `goroutine` | `go func()` 내부에서 `wg.Add(1)` 호출 경쟁 조건 -> `go` 이전 호출 또는 `wg.Go()` |
| **HIGH** | `MEMORY_TIME_AFTER_IN_LOOP` | `memory` | 루프 내 `time.After` 호출 -> `time.NewTimer` 생성 후 `Reset` 재사용 |
| **HIGH** | `MEMORY_UNBOUNDED_READALL` | `memory` | 무제한 `io.ReadAll` -> `http.MaxBytesReader` 또는 `io.LimitReader`로 상한 지정 |
| **HIGH** | `OOM_DECOMPRESSION_BOMB` | `memory` | `gzip`/`zlib`/`flate`/`bzip2`/`tar`/`zip` 리더를 `io.LimitReader` 없이 `io.Copy` 전달 (CWE-409) |
| **HIGH** | `OOM_REGEXP_COMPILE_DYNAMIC` | `memory` | 동적 입력 또는 루프 내 `regexp.Compile`/`MustCompile` 호출 (CVE-2022-24921, CWE-400) |
| **HIGH** | `OOM_HTTP_NO_TIMEOUT` | `goroutine` | `http.Get`/`ListenAndServe`/`DefaultClient` 및 타임아웃 없는 `Client`/`Server` (CWE-400) |
| **HIGH** | `OOM_RACE_FLAG_IN_DOCKERFILE` | `memory` | 프로덕션 `Dockerfile`에서 `go build -race` 빌드 (RSS 5~10배 증가, exit 137) |
| **HIGH** | `RESOURCE_UNCLOSED_HTTP_BODY` | `resource` | `resp.Body` 미닫힘 -> `defer resp.Body.Close()` |
| **HIGH** | `RESOURCE_UNCLOSED_SQL_ROWS` | `resource` | `*sql.Rows` 미닫힘 -> `defer rows.Close()` (CWE-400) |
| **MED** | `OOM_MISSING_MEMLIMIT` | `memory` | 컨테이너화된 Go 서비스에 `GOMEMLIMIT` / `SetMemoryLimit` 누락 |
| **MED** | `MEMORY_SYNC_POOL_OVERSIZED_PUT` | `memory` | `Cap()`/`cap()` 상한 검사 없이 `*bytes.Buffer`/`*strings.Builder`/`[]byte`를 `sync.Pool.Put` 반환 |
| **MED** | `MEMORY_UNBOUNDED_MAP_GROWTH` | `memory` | `delete`/`clear`/크기 제한 없이 계속 증가하는 전역·장기 `map` |
| **MED** | `MEMORY_DEFER_IN_LOOP` | `resource` | 루프 내부 `defer` 호출 -> 반복 본문을 헬퍼 함수로 분리 |
| **MED** | `RESOURCE_UNCLOSED_TICKER` | `resource` | `time.NewTicker` 생성 후 `Stop()` 누락 -> `defer ticker.Stop()` |
| **MED** | `MEMORY_SUBSLICE_RETENTION` | `memory` | 큰 `ReadAll`/`ReadFile` 버퍼의 sub-slice 반환 -> `bytes.Clone` 복사 |
| **LOW** | `MEMORY_LOOP_STRING_CONCAT` | `memory` | 루프 내 문자열 `+=` 연결 -> `strings.Builder` + `Grow` |
| **LOW** | `MEMORY_LOOP_SLICE_APPEND_NO_CAP` | `memory` | 루프 내 초기 용량 0 슬라이스 `append` -> `make([]T, 0, n)` |

---

## AI 에이전트 스킬 (`godori-oom-leak-guard`)

`JetBrains/go-modern-guidelines`처럼 Go 버전을 자동 인식하는 독립 배포형 스킬([`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md), 미러: [`.agents/skills/godori-oom-leak-guard/`](./.agents/skills/godori-oom-leak-guard/SKILL.md))을 제공합니다 (`run-tool.sh` / `run-tool.ps1` 자동 설치 래퍼 포함).

### 방법 1: `skills` CLI로 설치 (권장)

Antigravity, Claude Code, Codex, Cursor, Gemini CLI 등 사용할 에이전트를 선택해 설치할 수 있습니다:

```bash
# 현재 프로젝트에 설치
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard

# 또는 모든 프로젝트에서 쓰도록 전역 설치
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard -g
```

### 방법 2: 에이전트별 수동 복사 설치

| 에이전트 | 프로젝트 단위 경로 | 전역(Global) 경로 |
| :--- | :--- | :--- |
| **Antigravity** | `.agents/skills/godori-oom-leak-guard` | `~/.gemini/config/skills/godori-oom-leak-guard` |
| **Claude Code** | `.claude/skills/godori-oom-leak-guard` | `~/.claude/skills/godori-oom-leak-guard` |
| **OpenAI Codex** | `.agents/skills/godori-oom-leak-guard` | `~/.codex/skills/godori-oom-leak-guard` |
| **Cursor** | `.cursor/skills/godori-oom-leak-guard` | `~/.cursor/skills/godori-oom-leak-guard` |
| **Gemini CLI / 공용** | `.agents/skills/godori-oom-leak-guard` | `~/.agents/skills/godori-oom-leak-guard` |

```bash
git clone https://github.com/JAICHANGPARK/godori.git /tmp/godori

# 전역 설치 예시 (Antigravity / Claude Code / Codex / Cursor)
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.gemini/config/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.claude/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.codex/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.cursor/skills/
```

- **자동 캐시 설치**: 첫 실행 시 `run-tool.sh` (macOS/Linux) 또는 `run-tool.ps1` (Windows)가 `~/.cache/godori/` (Windows는 `%LOCALAPPDATA%\godori\`)에 `godori@<VERSION>`을 자동으로 `go install` 후 캐시합니다 (`PATH`에 `godori`가 있으면 폴백).
- **로컬 개발 모드**: `make dev-install` 실행 후 `GODORI_DEV=1`을 설정하면 로컬 수정본으로 바로 테스트할 수 있습니다.

1. **Go 버전별 OOM·릭 규칙 조회**: `godori list --file-path path/to/file.go`
2. **수정 패턴(Avoid/Prefer) 상세 확인**: `godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT`
3. **코드 수정 전후 검증**: `godori scan <dir> --fast --format json --fail-on high` (및 `pprof --diff --mem-limit` / `bench`)

---

## 예제 프로젝트 (`examples/`)

| 예제 | 설명 | 실행 명령 |
| :--- | :--- | :--- |
| `examples/leaky-app` | 종합 누수·이스케이프·패딩 + `--serve :6060` 라이브 `pprof` | `godori scan ./examples/leaky-app` |
| `examples/http-api-service` | 멀티 패키지 웹 API (`cache`, `handler`, `worker`, `cmd/server`) | `godori scan ./examples/http-api-service` |
| `examples/oom-incident-lab` | 실제 HTTP·Docker(`exit 137`) OOM, 고루틴 릭, GC 스래싱 재현 실습 ([가이드](./examples/oom-incident-lab/README.md)) | `godori scan ./examples/oom-incident-lab` |
| `examples/stream-pipeline` | 라이브러리 전용 모듈 (클로저/박싱/팬아웃 할당 병목) | `godori bench ./examples/stream-pipeline` |
| `examples/clean-service` | Go 1.27 모범 사례 (경고 **0건**, 패딩 **0건** 검증) | `godori scan ./examples/clean-service` |

---

## DevFest 2026 발표 자료 (`slides/`)

GDG DevFest 2026 공식 템플릿 발표 자료:
- **슬라이드 및 발표 노트**: [slides/README.md](./slides/README.md)
- **오프라인 내보내기**: [godori-devfest-2026.pdf](./slides/godori-devfest-2026.pdf) | [godori-devfest-2026.pptx](./slides/godori-devfest-2026.pptx)

## 검증 및 신뢰성 (`make verify`)

`godori`와 `godori-oom-leak-guard` 스킬은 `make verify` 및 GitHub Actions CI(Go 1.22 / 최신 버전)에서 결정론적으로 검증됩니다:

- **20개 정적 규칙 정확도**: `Precision = 100.0%` | `Recall = 100.0%` | `FPR(오탐률) = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)
- **클린 컨트롤 & 셀프 도그푸딩**: `examples/clean-service` 경고 `0건`, `godori` 자체 스캔 HIGH 경고 `0건` 및 패딩 낭비 `0 B`
- **스킬 무결성 & 래퍼 E2E**: `skills/`와 `.agents/skills/` 미러 바이트 일치, `SKILL.md` 규칙 ID 100% 유효성, `run-tool.sh` 게이트 E2E 통과
- **수정 전후 실측 개선**: 구조체 크기 `-33.3%` (`72 B -> 48 B`), 문자열 루프 할당 `-98.4%`, 슬라이스 사전할당 `-100.0%`

전체 자동 생성 리포트는 [docs/VERIFICATION.md](./docs/VERIFICATION.md) (`make verify-report`)에서 확인할 수 있습니다.

---

## 개발 및 기여

```bash
make test         # go vet ./... && go test -race ./...
make build        # ./bin/godori 빌드
make build-lite   # 경량 ./bin/godori-lite (-tags notui) 빌드
```

이슈 제보와 PR 기여를 환영합니다. 라이선스는 [MIT License](./LICENSE)를 따릅니다.
