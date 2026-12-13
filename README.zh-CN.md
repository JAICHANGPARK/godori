<p align="center">
  <img src="./docs/assets/banner.png" alt="godori banner" width="100%" />
</p>

<p align="center">
  <img src="./docs/assets/icon.png" alt="godori icon" width="96" />
</p>

<h1 align="center">godori (花牌三鸟)</h1>

<p align="center">
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white" alt="Go Version" /></a>
  <a href="https://pkg.go.dev/github.com/JAICHANGPARK/godori"><img src="https://pkg.go.dev/badge/github.com/JAICHANGPARK/godori.svg" alt="Go Reference" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT" /></a>
  <a href="./slides/README.md"><img src="https://img.shields.io/badge/GDG_DevFest-2026-4285F4?logo=google&logoColor=white" alt="GDG DevFest 2026" /></a>
</p>

<p align="center">
  <a href="./README.md">English</a> | <a href="./README.ko.md">한국어</a> | <a href="./README.ja.md">日本語</a> | <a href="./README.zh-CN.md">中文</a>
</p>

`godori` 是一款**零侵入、单二进制的 Go 1.22+ 内存与 Goroutine 分析工具** (CLI + Bubble Tea TUI + Antigravity Agent Skill)。无需修改业务代码，直接指定 `go.mod` 目录或在线 `pprof` 地址即可一次捕获三大问题:

1. **堆逃逸分析与 8B 结构体内存块可视化** (`-gcflags="-m=2"` 去重分类 + 内存对齐前后对比)
2. **Goroutine 启动地图与 14 项静态风险检测** (`go`、`wg.Go`、`errgroup.Go` 与云原生 OOM 规则)
3. **Go 1.27 `goroutineleak` + `MemStats` 内存块分布 + 容器 OOM 倒计时 (ETA)**

---

## 验证与可靠性指标

14 项静态规则准确率（`Precision = 100.0%` / `Recall = 100.0%` / `FPR = 0.0%`）及修复前后优化收益均由 [`evals/eval_test.go`](./evals/eval_test.go) 自动实测生成（本地复现: `make verify` / 详情: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)）：

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori Verification and Reliability Scorecard" width="100%" />
</p>

---

## 安装与快速开始

```bash
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# 或从源码构建
make build        # 完整版 (CLI + Bubble Tea TUI, ./bin/godori)
make build-lite   # 轻量无头版 (-tags notui, ./bin/godori-lite)
```

```bash
# 1. 全量扫描 (简体中文输出)
godori scan --lang zh /path/to/your-go-project

# 2. 超高速 CI 扫描 (跳过编译器构建)
godori scan --fast --fail-on high /path/to/your-go-project

# 3. 查看 8 字节结构体内存块与基准测试分配
godori padding --lang zh ./examples/leaky-app
godori bench --lang zh ./examples/stream-pipeline

# 4. 启动交互式 TUI (按 `L` 键实时切换 EN / 한국어 / 中文 / 日本語)
godori tui --lang zh ./examples/leaky-app
```

---

## 云原生与 Kubernetes OOM 排查

```bash
kubectl port-forward pod/my-api-7d9f8 6060:6060
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak --lang zh
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc --lang zh
```

- `OOM_MISSING_MEMLIMIT`: 检测容器化服务是否缺少 `GOMEMLIMIT` 或 `debug.SetMemoryLimit`
- 静态捕获 `MEMORY_UNBOUNDED_READALL`、`RESOURCE_UNCLOSED_HTTP_BODY`、`MEMORY_UNBOUNDED_MAP_GROWTH`、`MEMORY_SUBSLICE_RETENTION`
- 结合 `--diff` 与 `--mem-limit` 估算当前堆增长速率下的 OOM 剩余时间 (ETA)

---

## AI 智能体技能 (`godori-oom-leak-guard`)

类似 `JetBrains/go-modern-guidelines`，`godori` 提供可独立分发的 Go 版本感知智能体技能 ([`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md))，内置跨平台自动安装脚本（`run-tool.sh` / `run-tool.ps1`）：

```bash
# 方式 1: 使用 skills CLI 安装（推荐: Antigravity / Claude Code / Codex / Cursor 等）
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard -g
```

| 智能体 | 项目级路径 | 全局路径 |
| :--- | :--- | :--- |
| **Antigravity** | `.agents/skills/godori-oom-leak-guard` | `~/.gemini/config/skills/godori-oom-leak-guard` |
| **Claude Code** | `.claude/skills/godori-oom-leak-guard` | `~/.claude/skills/godori-oom-leak-guard` |
| **OpenAI Codex** | `.agents/skills/godori-oom-leak-guard` | `~/.codex/skills/godori-oom-leak-guard` |
| **Cursor** | `.cursor/skills/godori-oom-leak-guard` | `~/.cursor/skills/godori-oom-leak-guard` |
| **Gemini CLI / 通用** | `.agents/skills/godori-oom-leak-guard` | `~/.agents/skills/godori-oom-leak-guard` |

1. **按 Go 版本查询 OOM 与泄漏规则**: `godori list --file-path path/to/file.go`
2. **查看修复示例 (Avoid/Prefer)**: `godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT`
3. **修改前后快速校验**: `godori scan <dir> --fast --format json --fail-on high`
