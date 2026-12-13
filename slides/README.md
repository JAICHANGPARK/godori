# GDG DevFest Golang Korea 2026 발표 자료 (`godori`)

공식 **[External] DevFest 2026 - Presentation Template**을 기반으로 제작한 13장 발표 슬라이드입니다.

- **Google Slides**: https://docs.google.com/presentation/d/1ZM6XzIejBj2PCBJ05fXTvCKSDxP2ldcCWUJDGe6weQQ/edit
- **GitHub QR 이미지**: [qr-godori.png](./qr-godori.png) (`https://github.com/JAICHANGPARK/godori`)
- **오프라인 PDF**: [godori-devfest-2026.pdf](./godori-devfest-2026.pdf)
- **오프라인 PPTX**: [godori-devfest-2026.pptx](./godori-devfest-2026.pptx)

## 슬라이드 구성 (13장)

1. **Title**: `godori (고도리): Go 1.27 메모리와 고루틴 1초 만에 분석하기`
2. **Why godori?**: Go 프로파일링의 3가지 현실적 장벽 (진입 장벽, 노이즈/오탐, 수정 단절)
3. **Section 01**: 3-Layer 분석 아키텍처
4. **Architecture**: Core Engine (Go 1.27) -> Dual-Mode Binary (CLI + TUI) -> Antigravity Agent Skill
5. **Layer 1**: 컴파일러 힙 이스케이프 분석 & 8B 메모리 블록 시각화 (`BadEvent` 72B -> 48B)
6. **Impact Callout**: Struct 필드 정렬만으로 최대 **33.3%~40%** 메모리 절감
7. **Layer 2**: 고루틴 스폰 맵(`wg.Go` / `errgroup.Go` 포함) & 정적 위험 탐지
8. **Section 02**: Go 1.27 런타임 진단 & TUI
9. **Layer 3**: 실시간 `pprof` + Go 1.27 `goroutineleak` + `MemStats` 아레나 & 크기 클래스 블록
10. **Verification**: 4개 Go 예제 프로젝트 교차 검증 결과 (오탐 0건, `0 B/op` 검증)
11. **Comparison & Cloud OOM**: 기존 도구(`pprof`, `golangci-lint`, `goleak`) 대비 차별점 + Kubernetes OOM ETA & `--fast` / `-tags notui` 경량 모드
12. **Agent Skill & Demo**: Antigravity Skill 워크플로 & 라이브 데모 커맨드
13. **Closing**: Thank You & Q&A
