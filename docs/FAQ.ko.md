# godori (고도리) 자주 묻는 질문 (FAQ)

[English (`FAQ.md`)](./FAQ.md) | [한국어 README](../README.ko.md) | [검증 리포트 (`VERIFICATION.md`)](./VERIFICATION.md)

---

## 목차

1. [왜 `godori`를 써야 하나요?](#1-왜-godori를-써야-하나요)
2. [단순 AI 프롬프트와의 차별점](#2-단순-ai-프롬프트와의-차별점)
3. [실무·레거시 프로젝트 및 CI 도입](#3-실무레거시-프로젝트-및-ci-도입)
4. [Go 버전 호환성 & 운영 환경](#4-go-버전-호환성--운영-환경)
5. [테스트 가드(`pkg/leakguard`) & 실습 예제](#5-테스트-가드pkgleakguard--실습-예제)

---

## 1. 왜 `godori`를 써야 하나요?

### Q1. Go는 가비지 컬렉터(GC)가 있는데 왜 메모리 릭이나 OOM(`exit 137`)이 발생하나요?

Go의 GC는 도달할 수 없는(unreachable) 힙 객체만 수거합니다. 실무에서는 다음 이유로 **살아 있는 참조가 유지되거나 컨테이너 한도를 넘어** OOM이 발생합니다.

- **고루틴 누수**: `context.Context` 취소나 종료 채널 없이 블로킹된 고루틴은 스택과 그 안의 모든 변수를 영구히 붙잡습니다.
- **무제한 버퍼·자료구조**: `io.ReadAll`의 무제한 읽기, 압축 폭탄(`gzip`/`zlib`/`zip` + `io.Copy`, CWE-409), 축출(eviction) 없는 전역 `map`, 대형 버퍼의 `subslice` 반환, 상한 검사 없는 `sync.Pool.Put`(Go #23199).
- **리소스·타임아웃 누락**: 닫히지 않은 `http.Response.Body` / `*sql.Rows` / `time.Ticker`, 타임아웃 없는 `http.Get`·`http.ListenAndServe`·`http.Client`/`Server`(CWE-400), 동적 `regexp.Compile`(CVE-2022-24921).
- **컨테이너/빌드 설정 오류**: 컨테이너 메모리 제한 대비 `GOMEMLIMIT` / `debug.SetMemoryLimit` 미설정, 프로덕션 `Dockerfile`에서 `go build -race` 사용(ThreadSanitizer 섀도 메모리로 RSS 5~10배 증가).

`godori`는 정적 분석(컴파일러 이스케이프 + 8B 구조체 패딩 + **20개 OOM/릭/CVE 규칙**)과 런타임(`pprof --diff`, Go 1.27 `goroutineleak`, `bench`), 자동 패딩 수정(`fix`)을 **코드 수정 없이 단일 바이너리**로 제공합니다.

### Q2. 기존 도구(`go vet`, `golangci-lint`, `pprof`, `goleak`)와 비교하면 어떤 점이 다른가요?

| 역량 | `go vet` | `golangci-lint` | `go tool pprof` | `goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: | :---: |
| 컴파일러 힙 이스케이프(`-gcflags=-m=2`) 요약·분류 | - | - | - | - | **지원** |
| 8B 구조체 패딩 블록 시각화 & 안전 자동 정렬(`fix --verify`) | - | 읽기 전용(일부) | - | - | **지원** |
| 클라우드 OOM·CVE 정적 규칙 (20개, CWE 매핑) | - | 일부 | - | - | **지원 (20개)** |
| Go 버전별(`1.22`~`1.27+`) 가이드라인 (`list` / `explain`) | - | - | - | - | **지원 (22개)** |
| 라이브/오프라인 `pprof` + `GOMEMLIMIT` 대비 OOM ETA 계산 | - | - | 수동 해석 | - | **지원 (`--diff`)** |
| Go 1.27 네이티브 `goroutineleak` 연동 & `--fail-on-leak` | - | - | 원시 프로파일 | - | **지원** |
| `go test` 고루틴·힙 증가량 가드 (`pkg/leakguard`) | - | - | - | 고루틴만 | **고루틴 + 힙** |
| PR diff(`--changed-since`) & GitHub 인라인 어노테이션 | - | 일부 | - | - | **지원** |

`godori`는 기존 린터를 대체하기보다 **메모리·고루틴·OOM 관점에 특화된 전용 진단·가드 계층**으로 함께 사용할 때 가장 효과가 큽니다.

---

## 2. 단순 AI 프롬프트와의 차별점

### Q3. AI에게 "이 코드 메모리 누수 고쳐줘"라고 직접 프롬프트하는 것과 무엇이 다른가요?

단순 프롬프트는 LLM의 추측에 의존하지만, `godori`(및 [`godori-oom-leak-guard` 스킬](../skills/godori-oom-leak-guard/SKILL.md))는 **실제 Go 컴파일러·AST/타입 체커·`pprof` 런타임 데이터**에 근거해 동작합니다.

| 비교 항목 | 단순 LLM 프롬프트 | **`godori` + `godori-oom-leak-guard`** |
| :--- | :--- | :--- |
| **진단 근거** | 텍스트 패턴 추측 (환각/누락 가능) | Go 컴파일러 `-gcflags=-m=2`, `go/types` AST/타입 분석, `runtime/pprof` 실측 |
| **정확도·재현성** | 프롬프트/모델마다 결과 변동 | 동일 입력에 100% 결정론적 출력 (`Precision = 100.0%`, `Recall = 100.0%`, `FPR = 0.0%`) |
| **수정 안전성** | 컴파일/테스트 깨질 수 있음 | `godori fix --dry-run` 미리보기 및 `--verify`(`go test` 실패 시 자동 롤백) |
| **Go 버전 인식** | 최신/구버전 API 혼용 위험 | `go.mod` 기반 자동 버전 판별 (`1.22`~`1.27+`)로 적용 가능한 규칙만 제시 |
| **CI 게이트 통합** | 터미널/CI에서 자동 차단 불가 | `--fail-on high`, `--fail-on-leak`, SARIF, `--format github` 지원 |
| **전후 효과 검증** | 체감 설명에 그침 | 수정 전후 경고 수·구조체 바이트·`allocs/op`·`pprof --diff` 수치 비교 |

### Q4. AI 코딩 에이전트에서는 어떻게 연동하나요?

Antigravity, Claude Code, Codex, Cursor, Gemini CLI 등에서 `godori-oom-leak-guard` 스킬을 설치하면 에이전트가 추측으로 코드를 고치기 전에 먼저 `godori scan` / `explain` / `fix --verify` / `pprof`를 실행하도록 강제됩니다.

```bash
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard
```

---

## 3. 실무·레거시 프로젝트 및 CI 도입

### Q5. 레거시 프로젝트에 경고가 너무 많을 텐데, 점진적으로 도입할 수 있나요?

네. **PR에서 바뀐 코드만 검사**하거나 **기존 경고를 베이스라인으로 등록**해 신규 유입분만 차단할 수 있습니다.

1. **초기 설정 파일 & GitHub Actions 워크플로 자동 생성**:
   ```bash
   godori init --ci
   ```
   `.godori.yaml`과 PR diff 기반 `.github/workflows/godori.yml`이 바로 생성됩니다.
2. **기존 기술 부채 베이스라인 스냅샷 저장 및 적용**:
   ```bash
   # 현재 레거시 경고를 베이스라인으로 저장 (코드 줄 번호가 밀려도 핑거프린트 유지)
   godori scan . --fast --write-baseline .godori-baseline.json

   # 이후 CI에서는 베이스라인에 없는 신규 경고만 검사
   godori scan . --fast --baseline .godori-baseline.json --fail-on high
   ```
3. **PR 변경 라인만 스캔 + GitHub PR 인라인 코멘트 출력**:
   ```bash
   godori scan . --fast --changed-since origin/main --format github --fail-on high
   ```

### Q6. 특정 파일이나 정당한 예외 코드는 어떻게 무시하나요?

두 가지 방법을 모두 지원합니다.

- **프로젝트 설정 (`.godori.yaml`)**: `exclude_paths`, `disable_rules`, `fail_on` 지정
- **인라인 주석**: 해당 줄 위나 같은 줄에 이유와 함께 억제 주석 추가
  ```go
  //godori:ignore OOM_HTTP_NO_TIMEOUT -- internal healthcheck uses custom dialer timeout
  ```

### Q7. 오탐(False Positive) 비율과 신뢰성은 어떻게 검증하나요?

[`evals/eval_test.go`](../evals/eval_test.go)가 매 검증(`make verify-report`)마다 **20개 정적 규칙의 Positive/Negative 코퍼스**, **클린 컨트롤(`examples/clean-service` 경고 0건)**, **`godori` 자체 셀프 도그푸딩(HIGH 0건, 패딩 낭비 0 B)**, **수정 전후 실측 개선율**을 자동 검증합니다.

- 최신 실측 스코어카드: [`docs/VERIFICATION.md`](./VERIFICATION.md)
- 현재 정확도 지표: `Precision = 100.0%` | `Recall = 100.0%` | `FPR = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)

### Q8. `godori fix`가 내 코드를 망가뜨릴 위험은 없나요?

`godori fix`는 **구조체 필드 선언 순서만 정렬**해 패딩 바이트를 줄이며, 비즈니스 로직은 건드리지 않습니다. 또한 안전장치가 두 겹으로 적용됩니다.

- `godori fix --dry-run`: 파일을 수정하지 않고 Unified Diff와 절감 바이트만 미리 확인
- `godori fix --verify`: 수정 적용 후 `go test`를 자동 실행하고, 테스트가 실패하면 **원본 파일로 자동 롤백**

---

## 4. Go 버전 호환성 & 운영 환경

### Q9. Go 1.22~1.26 프로젝트에서도 사용할 수 있나요? Go 1.27이 꼭 필요한가요?

**Go 1.22 이상**이면 모든 정적 스캔, 이스케이프 분석, 패딩 수정, `bench`, `pprof`, `pkg/leakguard` 기능을 사용할 수 있습니다(`go.mod` 기준 `go 1.22.0`).

- `godori list` / `explain`은 대상 프로젝트의 `go.mod` 버전을 자동 감지해 해당 버전에서 사용 가능한 권장 패턴만 보여줍니다(예: `wg.Go`는 Go 1.25+, `goroutineleak` 프로파일은 Go 1.27+).
- Go 1.27 환경에서는 `/debug/pprof/goroutineleak` 실험적 런타임 탐지기와 연동해 **확정 고루틴 누수 클러스터**까지 자동 감지합니다.

### Q10. `godori`와 `godori-lite`의 차이는 무엇인가요?

- **`godori`** (`make build`): CLI 전체 기능 + 인터랙티브 Bubble Tea TUI(`godori tui`) 포함
- **`godori-lite`** (`make build-lite`, `-tags notui`): TUI 의존성을 제외한 경량 헤드리스 CLI 바이너리 — Docker 이미지, GitHub Actions CI 러너, 사내 서버에 적합

### Q11. 운영 중인 Kubernetes Pod이나 장애 후 덤프 파일도 분석할 수 있나요?

네. **실시간 연동**과 **오프라인 덤프 분석**을 모두 지원합니다.

```bash
# 1) 실시간 Kubernetes Pod pprof 추적 (강제 GC + 메모리 한도 대비 OOM ETA + 누수 시 실패 종료)
kubectl port-forward pod/my-api-7d9f8 6060:6060
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# 2) 상시 감시 및 OOM/누수 감지 시 자동 덤프 저장
godori pprof http://localhost:6060 --watch --interval 5s --mem-limit 512MiB --dump-dir ./dumps

# 3) 장애 직전 수집한 오프라인 덤프 파일 분석
godori pprof --heap heap.pprof --goroutine goroutine.txt --mem-limit 512MiB
```

아무도 `pprof`를 보고 있지 않을 때도 프로세스 내부에서 지속적인 힙 릭·GC 스래싱·메모리 임계치를 감시해 `heap-*.pprof`와 `goroutine-*.txt`를 자동 저장하려면 [`pkg/watchdog`](../pkg/watchdog/watchdog.go)를 `main()`에 추가하세요.

---

## 5. 테스트 가드(`pkg/leakguard`) & 실습 예제

### Q12. `go test` 안에서 고루틴 누수와 힙 증가를 직접 막으려면 어떻게 하나요?

[`pkg/leakguard`](../pkg/leakguard/leakguard.go)를 테스트에 한 줄 추가하면 외부 의존성 없이 테스트 종료 시 고루틴 누수와 라이브 힙 증가를 자동 검증합니다.

```go
package worker_test

import (
	"testing"

	"github.com/JAICHANGPARK/godori/pkg/leakguard"
)

func TestBatchProcessor(t *testing.T) {
	leakguard.VerifyNoGoroutineLeak(t)
	leakguard.VerifyHeapBound(t, 4<<20, func() {
		runBatchJob()
	})
}
```

### Q13. 직접 장애 패턴을 재현해 보고 고쳐볼 수 있는 예제가 있나요?

`examples/` 디렉토리에서 5가지 실전 시나리오를 바로 실행해 볼 수 있습니다.

- [`examples/oom-incident-lab`](../examples/oom-incident-lab/README.md): HTTP 무제한 읽기, 압축 폭탄, 미닫힌 `*sql.Rows`, 타임아웃 누락, `sync.Pool` 대형 버퍼 고정, 동적 정규식, GC 스래싱, 고루틴 릭 재현 랩
- `examples/leaky-app`: 종합 누수 + `--serve :6060` 라이브 `pprof` 체험
- `examples/http-api-service`: 멀티 패키지 웹 API 서비스 스캔 예제
- `examples/stream-pipeline`: 라이브러리 모듈의 클로저/박싱/팬아웃 할당 병목
- `examples/clean-service`: 모범 사례 적용 완료 코드 (`godori scan` 경고 **0건**, 패딩 낭비 **0 B**)
