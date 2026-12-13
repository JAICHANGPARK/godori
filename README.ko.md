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
  <a href="./README.md">English</a> | <a href="./README.ko.md">한국어</a> | <a href="./README.ja.md">日本語</a> | <a href="./README.zh-CN.md">中文</a>
</p>

> **Go + 도리(道理)**: Go 메모리와 고루틴이 돌아가는 도리를 꿰뚫어 보는 분석 도구  
> **고도리 (3마리 새)**: ① 힙 이스케이프 · 8B 메모리 블록 ② 고루틴 누수 · OOM 위험 ③ 런타임 `pprof` · `goroutineleak` 3가지를 한 번에 잡습니다.

`godori`는 대상 프로젝트의 코드를 **단 한 줄도 수정하지 않고** `go.mod` 디렉토리(Go 1.22~1.27+)나 실시간 `pprof` 엔드포인트를 바로 분석하는 **단일 바이너리 Go 1.22+ 메모리·고루틴 분석 도구**입니다 (CLI + Bubble Tea TUI + Antigravity Agent Skill).

---

## 기존 도구 대비 차별점

| 기능 | `go tool pprof` | `golangci-lint` / `fieldalignment` | `uber-go/goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: |
| 코드 수정 없는 프로젝트 즉시 스캔 | - | 지원 | - | **지원** |
| 8바이트 Struct 메모리 블록 (Before/After) | - | 텍스트 경고만 제공 | - | **지원 (CLI + TUI)** |
| 컴파일러 `-gcflags="-m=2"` 중복 제거·분류 | - | - | - | **지원** |
| 고루틴 스폰 맵 (`go`, `wg.Go`, `errgroup.Go`) | - | 일부 | 런타임만 | **지원** |
| 클라우드 OOM 규칙 (`ReadAll`, `GOMEMLIMIT`, HTTP Body) | - | 일부 | - | **지원 (14개 규칙)** |
| Go 1.27 `goroutineleak` + `MemStats` 아레나 + OOM ETA | 수동 | - | 테스트 전용 | **지원** |
| 다국어 지원 (`--lang en/ko/zh/ja`, TUI `L` 키 전환) | - | - | - | **지원** |

---

## 검증 및 신뢰성 지표

14개 정적 규칙의 정밀도·재현율과 수정 전후(Before → After) 메모리·할당 절감 효과는 [`evals/eval_test.go`](./evals/eval_test.go)에서 자동으로 측정·검증됩니다 (`Precision = 100.0%`, `Recall = 100.0%`, `FPR = 0.0%`):

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori 검증 및 신뢰성 스코어카드" width="100%" />
</p>

```mermaid
xychart-beta
    title "godori 측정 정확도 및 최적화 절감률 (%)"
    x-axis ["Precision", "Recall", "Struct 크기", "문자열 할당", "슬라이스 할당", "클라우드 OOM"]
    y-axis "점수 / 절감률 (%)" 0 --> 100
    bar [100.0, 100.0, 33.3, 98.4, 100.0, 100.0]
```

- 전체 검증 리포트: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)
- 로컬 재현: `make verify` (리포트 및 SVG 그래프 재생성: `make verify-report`)

---

## 설치 및 빠른 시작

```bash
# 최신 버전 설치
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# 또는 소스 빌드
make build        # 전체 기능 (CLI + Bubble Tea TUI, ./bin/godori)
make build-lite   # 경량 헤드리스 CLI (-tags notui, ./bin/godori-lite)
```

```bash
# 1. 프로젝트 전체 스캔 (한국어 출력)
godori scan --lang ko /path/to/your-go-project

# 2. 초고속 CI 스캔 (~50-160ms, 컴파일러 빌드 생략)
godori scan --fast --fail-on high /path/to/your-go-project

# 3. 8바이트 메모리 블록 & 벤치마크 확인
godori padding --lang ko ./examples/leaky-app
godori bench --lang ko ./examples/stream-pipeline

# 4. 인터랙티브 TUI 실행 (`L` 키로 EN / 한국어 / 中文 / 日本語 실시간 전환)
godori tui --lang ko ./examples/leaky-app
```

---

## 클라우드 · Kubernetes OOM 디버깅

```bash
# Kubernetes Pod 포트 포워딩
kubectl port-forward pod/my-api-7d9f8 6060:6060

# 컨테이너 메모리 한도 기준 실시간 Diff + 강제 GC + OOM 위험 게이트
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak --lang ko

# 실시간 TUI 모니터링
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc --lang ko
```

- **`OOM_MISSING_MEMLIMIT`**: `go.mod`, `Dockerfile`, `*.yaml`, `debug.SetMemoryLimit`을 검사해 컨테이너 환경에서 `GOMEMLIMIT` 누락 경고
- **OOM 도달 예상 시간 (ETA)**: `--diff` + `--mem-limit` 조합으로 현재 힙 증가 속도 기준 OOM까지 남은 시간 계산
- **클라우드 누수 정적 규칙**: `MEMORY_UNBOUNDED_READALL`, `RESOURCE_UNCLOSED_HTTP_BODY`, `MEMORY_UNBOUNDED_MAP_GROWTH`, `MEMORY_SUBSLICE_RETENTION`

---

## AI 에이전트 스킬 (`godori-oom-leak-guard`)

`JetBrains/go-modern-guidelines`처럼 Go 버전을 자동 인식하는 독립 배포형 스킬([`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md))을 제공합니다 (`run-tool.sh` / `run-tool.ps1` 자동 설치 래퍼 포함).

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
3. **코드 수정 전후 검증**: `godori scan <dir> --fast --format json --fail-on high` (및 `pprof --diff --mem-limit`)

---

## 예제 프로젝트 (`examples/`) & 발표 자료 (`slides/`)

- `examples/leaky-app`: 종합 누수/이스케이프/패딩 + `--serve :6060` 라이브 `pprof`
- `examples/http-api-service`: 멀티 패키지 웹 API (`cache`, `handler`, `worker`, `cmd/server`)
- `examples/oom-incident-lab`: 실제 HTTP·Docker(`exit 137`) OOM, 고루틴 릭, GC 스래싱 재현 실습 ([가이드](./examples/oom-incident-lab/README.md))
- `examples/stream-pipeline`: 라이브러리 전용 모듈 (클로저/박싱/팬아웃 병목)
- `examples/clean-service`: Go 1.27 모범 사례 (경고 **0건**, 패딩 **0건** 검증)
- 발표 자료: [slides/README.md](./slides/README.md) | [PDF](./slides/godori-devfest-2026.pdf) | [PPTX](./slides/godori-devfest-2026.pptx)

---

## 검증 및 신뢰성 (`make verify`)

`godori`와 `godori-oom-leak-guard` 스킬은 `make verify` 및 GitHub Actions CI(Go 1.22 / 최신 버전)에서 결정론적으로 검증됩니다.

- **14개 정적 규칙 정확도**: `Precision = 100.0%` | `Recall = 100.0%` | `FPR(오탐률) = 0.0%` (`TP=14, FP=0, FN=0, TN=14`)
- **클린 컨트롤 & 셀프 도그푸딩**: `examples/clean-service` 경고 `0건`, `godori` 자체 스캔 HIGH 경고 `0건` 및 패딩 낭비 `0 B`
- **스킬 무결성 & 래퍼 E2E**: `skills/`와 `.agents/skills/` 미러 바이트 일치, `SKILL.md` 규칙 ID 100% 유효성, `run-tool.sh` 게이트 E2E 통과
- **수정 전후 실측 개선**: 구조체 크기 `-33.3%` (`72 B -> 48 B`), 문자열 루프 할당 `-98.4%`, 슬라이스 사전할당 `-100.0%`

전체 자동 생성 리포트는 [docs/VERIFICATION.md](./docs/VERIFICATION.md) (`make verify-report`)에서 확인할 수 있습니다.
