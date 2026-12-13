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
  <a href="./README.md">English</a> | <a href="./README.ko.md">한국어</a> | <a href="./README.ja.md">日本語</a> | <a href="./README.zh-CN.md">中文</a> | <a href="./docs/FAQ.md">FAQ</a>
</p>

<p align="center">
  <img src="./docs/assets/demo.zh-CN.gif" alt="godori 交互式教程演示" width="100%" />
</p>

> **TUI 界面导览 (`godori tui`)**
> 1. **Overview**：1 秒内完成项目总览与高危（`HIGH`）OOM/泄漏优先告警
> 2. **Heap Escapes**：基于 Go 编译器（`-gcflags="-m=2"`）实证定位增加 GC 压力的代码行
> 3. **Memory Blocks**：8B 内存块可视化对比填充（`..`）与按 `f` 实时预览自动修复 Diff（`[/]` 滚动）
> 4. **Goroutines & Risks**：按 `s` 筛选风险级别、`Enter` 展开 Avoid/Prefer 修复示例、`L` 实时切换多语言（`EN` / `한국어` / `中文` / `日本語`）

> **Go + 道理 (Dori)**: 洞察 Go 内存与 Goroutine 运行道理的分析工具  
> **三大能力**: ① 堆逃逸 · 8B 内存块对齐 ② Goroutine 泄漏 · OOM 风险 ③ 运行时 `pprof` · `goroutineleak` 一站式诊断。

`godori` 是一款 **零侵入、单二进制的 Go 1.22+ 内存与 Goroutine 分析工具**（CLI + Bubble Tea TUI + Antigravity Agent Skill）。无需修改业务代码，直接指向任意 `go.mod` 项目（Go 1.22–1.27+）或实时 `pprof` 接口，即可诊断堆逃逸、结构体对齐填充浪费、Goroutine 泄漏、容器 OOM 风险与基准测试内存分配。

---

## 为什么选择 `godori`，而不是只向 AI 提问？

直接让 AI *“修复我的 Go 内存泄漏”* 只能依赖文本猜测，缺乏编译器事实、运行时 Profile 与回滚保障。`godori` 为开发者与 AI 智能体提供**确定性的编译器与运行时依据**：

| 对比维度 | 普通 AI 提示词 | **`godori`** |
| :--- | :--- | :--- |
| **编译器与类型依据** | 靠文本猜测逃逸与大小 | 解析 `-gcflags="-m=2"` + `go/types` 精确字节偏移 + 跨函数调用图 |
| **经过验证的安全自动修复** | 自由编辑可能破坏测试 | `godori fix --verify` 在保留注释与 Tag 下重排 AST 字段并运行 `go test`，**失败自动回滚** |
| **运行时与 OOM 趋势** | 无法检查运行中 Pod / 堆 | 多采样 `--diff --samples 5 --gc --mem-limit` 线性回归 + Go 1.27 `goroutineleak` |
| **CI 与团队治理** | 每次运行结果不稳定 | `.godori.yaml`、`//godori:ignore` 审计记录、`--format sarif`/`github`、退出码 `3` 门禁 |

| 能力 | `go tool pprof` | `golangci-lint` / `fieldalignment` | `uber-go/goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: |
| 零侵入项目扫描 (`go.mod` 目录) | - | 支持 | - | **支持** |
| 8 字节结构体内存块图 (修复前后) | - | 仅文本告警 | - | **支持 (CLI + TUI)** |
| `-gcflags="-m=2"` 堆逃逸去重分类 | - | - | - | **支持** |
| Goroutine 启动地图 (`go`, `wg.Go`, `errgroup.Go`) | - | 部分 | 仅运行时 | **支持** |
| 云原生 OOM 与 CVE 规则 (`ReadAll`, 解压炸弹, `GOMEMLIMIT`, HTTP/SQL/Regex/Docker) | - | 部分 | - | **支持 (20 条规则)** |
| Go 1.27 `goroutineleak` + `MemStats` 内存区 + OOM ETA | 手动 | - | 仅单测 | **支持** |
| AI 原生 JSON (`encoding/json`) 与智能体技能 | - | - | - | **支持** |
| 轻量 CI 模式 (`--fast`, `-tags notui`, 退出码门禁) | - | 支持 | - | **支持** |

---

## 验证与可靠性

20 项静态规则准确率（`Precision = 100.0%` / `Recall = 100.0%` / `FPR = 0.0%`）及修复前后优化收益均由 [`evals/eval_test.go`](./evals/eval_test.go) 自动实测生成：

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori Verification and Reliability Scorecard" width="100%" />
</p>

```mermaid
xychart-beta
    title "godori 实测准确率与优化降幅 (%)"
    x-axis ["精确率(Precision)", "召回率(Recall)", "结构体大小", "字符串分配", "切片分配", "云端 OOM"]
    y-axis "得分 / 降幅 (%)" 0 --> 100
    bar [100.0, 100.0, 33.3, 98.4, 100.0, 100.0]
```

- 完整验证报告: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)
- 本地复现: `make verify`（重新生成图表与报告: `make verify-report`）

---

## 可视化输出预览

### 1. 8 字节结构体内存块 (`godori padding`)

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

### 2. 云端 OOM 风险、运行时内存区与块大小分布 (`godori pprof --diff --mem-limit`)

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

## 安装

```bash
# 安装最新 CLI + TUI
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# 或从源码构建
make build        # 完整 CLI + Bubble Tea TUI (./bin/godori)
make build-lite   # 无 TUI 依赖的轻量无头 CLI (./bin/godori-lite)
make install      # 安装至 $GOPATH/bin
```

---

## 快速开始与 CLI 参考

```bash
# 1. 全项目扫描（堆逃逸 + 8B 填充块 + 20 项静态规则）
godori scan /path/to/your-go-project

# 2. 超快 CI / pre-commit 扫描（跳过编译器构建，约 50-80ms）
godori scan /path/to/your-go-project --fast --fail-on high

# 3. 导出 Markdown 或 JSON 报告
godori scan ./examples/leaky-app --format md --out report.md
godori scan ./examples/leaky-app --format json

# 4. 检查 8B 结构体内存块与基准测试分配
godori padding ./examples/leaky-app
godori bench ./examples/stream-pipeline

# 5. 启动 5 标签页交互式 Bubble Tea TUI（按 `L` 切换 EN / 한국어 / 中文 / 日本語）
godori tui ./examples/leaky-app
godori scan --fast --lang zh ./examples/leaky-app

# 6. 零配置团队接入与 PR 增量 / 基线 CI
godori init --ci
godori scan . --fast --write-baseline .godori-baseline.json
godori scan . --fast --baseline .godori-baseline.json --changed-since origin/main --format github --fail-on high
```

### `go test` 泄漏防护 (`pkg/leakguard`)

在 `go test` 中直接添加零依赖的 Goroutine 泄漏与活跃堆上限断言：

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

## 云原生与 Kubernetes OOM 排障手册

当 Pod 出现 `OOMKilled`（退出码 137）风险时：

```bash
# 转发 Kubernetes Pod 的 pprof 端口
kubectl port-forward pod/my-api-7d9f8 6060:6060

# 结合容器内存上限(--mem-limit) + 强制 GC(--gc) + 泄漏门禁(--fail-on-leak)
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# 使用 TUI 实时监控内存块、Goroutine 簇与 OOM 余量
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc
```

`godori` 自动检查：
- **容器 `GOMEMLIMIT` 就绪状态** (`go.mod`, `Dockerfile`, `*.yaml`, `debug.SetMemoryLimit`, `automemlimit` — `OOM_MISSING_MEMLIMIT`)
- **堆增长速率与 OOM 预计耗时 (ETA)** (`--diff` + `--mem-limit`)
- **已确认的 `goroutineleak` 簇**（接入 Go 1.27 原生运行时泄漏检测器）
- **无界内存分配与资源泄漏** (`io.ReadAll`、解压炸弹、未关闭的 `http.Response.Body`/`*sql.Rows`、全局 `map`、子切片内存保留)

---

## 静态检测规则 (20 Rules)

| 严重级别 | Rule ID | 分类 | 检测内容与推荐修复 |
| :--- | :--- | :--- | :--- |
| **HIGH** | `GOROUTINE_UNBOUNDED_LOOP` | `goroutine` | 循环内无界启动 `go` -> 使用信号量通道或 `errgroup.SetLimit` 限流 |
| **HIGH** | `GOROUTINE_NO_CANCEL` | `goroutine` | 缺乏 `ctx`/`done` 的死循环或通道阻塞 -> 在 `select` 中监听 `<-ctx.Done()` |
| **HIGH** | `GOROUTINE_MISSING_CANCEL` | `goroutine` | 丢弃 `context.WithCancel`/`WithTimeout` 返回的 `cancel` -> 立即 `defer cancel()` |
| **HIGH** | `GOROUTINE_WG_ADD_IN_GO` | `goroutine` | 在 `go func()` 内部调用 `wg.Add(1)` 导致竞态 -> 移至 `go` 前或使用 `wg.Go()` |
| **HIGH** | `MEMORY_TIME_AFTER_IN_LOOP` | `memory` | 循环内调用 `time.After` -> 复用 `time.NewTimer` 并调用 `Reset` |
| **HIGH** | `MEMORY_UNBOUNDED_READALL` | `memory` | 无界 `io.ReadAll` -> 使用 `http.MaxBytesReader` 或 `io.LimitReader` 限制上限 |
| **HIGH** | `OOM_DECOMPRESSION_BOMB` | `memory` | 将 `gzip`/`zlib`/`flate`/`bzip2`/`tar`/`zip` 解压流未经 `io.LimitReader` 传入 `io.Copy` (CWE-409) |
| **HIGH** | `OOM_REGEXP_COMPILE_DYNAMIC` | `memory` | 动态输入或循环内调用 `regexp.Compile`/`MustCompile` (CVE-2022-24921, CWE-400) |
| **HIGH** | `OOM_HTTP_NO_TIMEOUT` | `goroutine` | `http.Get`/`ListenAndServe`/`DefaultClient` 或未设置超时的 `Client`/`Server` (CWE-400) |
| **HIGH** | `OOM_RACE_FLAG_IN_DOCKERFILE` | `memory` | 生产 `Dockerfile` 使用 `go build -race` 编译 (RSS 膨胀 5~10 倍, exit 137) |
| **HIGH** | `RESOURCE_UNCLOSED_HTTP_BODY` | `resource` | `resp.Body` 未关闭 -> `defer resp.Body.Close()` |
| **HIGH** | `RESOURCE_UNCLOSED_SQL_ROWS` | `resource` | `*sql.Rows` 未关闭 -> `defer rows.Close()` (CWE-400) |
| **MED** | `OOM_MISSING_MEMLIMIT` | `memory` | 容器化 Go 服务缺少 `GOMEMLIMIT` / `SetMemoryLimit` |
| **MED** | `MEMORY_SYNC_POOL_OVERSIZED_PUT` | `memory` | 未检查 `Cap()`/`cap()` 上限即向 `sync.Pool.Put` 归还 `*bytes.Buffer`/`*strings.Builder`/`[]byte` |
| **MED** | `MEMORY_UNBOUNDED_MAP_GROWTH` | `memory` | 缺乏 `delete`/`clear` 或容量淘汰的全局/长生命周期 `map` |
| **MED** | `MEMORY_DEFER_IN_LOOP` | `resource` | 循环内使用 `defer` -> 将单次迭代拆分为辅助函数 |
| **MED** | `RESOURCE_UNCLOSED_TICKER` | `resource` | 创建 `time.NewTicker` 未调用 `Stop()` -> `defer ticker.Stop()` |
| **MED** | `MEMORY_SUBSLICE_RETENTION` | `memory` | 返回大 `ReadAll`/`ReadFile` 切片的子切片 -> 使用 `bytes.Clone` 拷贝 |
| **LOW** | `MEMORY_LOOP_STRING_CONCAT` | `memory` | 循环内字符串 `+=` 拼接 -> 使用 `strings.Builder` + `Grow` |
| **LOW** | `MEMORY_LOOP_SLICE_APPEND_NO_CAP` | `memory` | 循环内零容量切片 `append` -> 使用 `make([]T, 0, n)` 预分配 |

---

## AI 智能体技能 (`godori-oom-leak-guard`)

类似 `JetBrains/go-modern-guidelines`，`godori` 提供可独立分发的 Go 版本感知智能体技能（[`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md)，镜像: [`.agents/skills/godori-oom-leak-guard/`](./.agents/skills/godori-oom-leak-guard/SKILL.md)），内置跨平台自动安装脚本（`run-tool.sh` / `run-tool.ps1`）：

### 方式一：通过 `skills` CLI 安装（推荐）

支持交互式选择 Antigravity、Claude Code、Codex、Cursor、Gemini CLI 等智能体：

```bash
# 安装到当前项目
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard

# 或全局安装供所有项目使用
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard -g
```

### 方式二：按智能体手动复制安装

| 智能体 | 项目级路径 | 全局 (Global) 路径 |
| :--- | :--- | :--- |
| **Antigravity** | `.agents/skills/godori-oom-leak-guard` | `~/.gemini/config/skills/godori-oom-leak-guard` |
| **Claude Code** | `.claude/skills/godori-oom-leak-guard` | `~/.claude/skills/godori-oom-leak-guard` |
| **OpenAI Codex** | `.agents/skills/godori-oom-leak-guard` | `~/.codex/skills/godori-oom-leak-guard` |
| **Cursor** | `.cursor/skills/godori-oom-leak-guard` | `~/.cursor/skills/godori-oom-leak-guard` |
| **Gemini CLI / 通用** | `.agents/skills/godori-oom-leak-guard` | `~/.agents/skills/godori-oom-leak-guard` |

```bash
git clone https://github.com/JAICHANGPARK/godori.git /tmp/godori

# Antigravity / Claude Code / Codex / Cursor（全局安装示例）
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.gemini/config/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.claude/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.codex/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.cursor/skills/
```

- **自动缓存安装**：首次运行时 `run-tool.sh`（macOS/Linux）或 `run-tool.ps1`（Windows）会在 `~/.cache/godori/`（Windows 为 `%LOCALAPPDATA%\godori\`）自动执行 `go install` 缓存 `godori@<VERSION>`（如 `PATH` 中已存在 `godori` 则自动回退）。
- **本地开发模式**：运行 `make dev-install` 并设置 `GODORI_DEV=1` 即可用本地修改版测试。

1. **按 Go 版本查询 OOM 与泄漏规则**：`godori list --file-path path/to/file.go`
2. **查看修复前后示例 (Avoid/Prefer)**：`godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT`
3. **修改前后验证**：`godori scan <dir> --fast --format json --fail-on high`（以及 `pprof --diff --mem-limit` / `bench`）

---

## 示例项目 (`examples/`)

| 示例 | 说明 | 运行命令 |
| :--- | :--- | :--- |
| `examples/leaky-app` | 综合泄漏、逃逸、填充浪费 + `--serve :6060` 实时 `pprof` | `godori scan ./examples/leaky-app` |
| `examples/http-api-service` | 多包 Web API 服务 (`cache`, `handler`, `worker`, `cmd/server`) | `godori scan ./examples/http-api-service` |
| `examples/oom-incident-lab` | 实战 HTTP · Docker (`exit 137`) OOM、Goroutine 泄漏与 GC 抖动实验 ([指南](./examples/oom-incident-lab/README.md)) | `godori scan ./examples/oom-incident-lab` |
| `examples/stream-pipeline` | 纯库模块（闭包/装箱/扇出分配瓶颈） | `godori bench ./examples/stream-pipeline` |
| `examples/clean-service` | Go 1.27 最佳实践对照（**0 告警**、**0 填充浪费**） | `godori scan ./examples/clean-service` |

---

## DevFest 2026 演讲幻灯片 (`slides/`)

GDG DevFest 2026 官方模板演示文稿：
- **幻灯片与讲稿**：[slides/README.md](./slides/README.md)
- **离线导出**：[godori-devfest-2026.pdf](./slides/godori-devfest-2026.pdf) | [godori-devfest-2026.pptx](./slides/godori-devfest-2026.pptx)

## 验证与可靠性 (`make verify`)

`godori` 与 `godori-oom-leak-guard` 技能通过 `make verify` 及 GitHub Actions CI（Go 1.22 与最新版）进行确定性验证：

- **20 项静态规则准确率**：`Precision = 100.0%` | `Recall = 100.0%` | `FPR = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)
- **洁净对照与自举扫描**：`examples/clean-service` 告警 `0`；`godori` 自身扫描 HIGH 告警 `0`、填充浪费 `0 B`
- **技能完整性与包装脚本 E2E**：`skills/` 与 `.agents/skills/` 字节完全一致、`SKILL.md` 规则 ID 100% 有效、`run-tool.sh` 门禁通过
- **修复前后实测收益**：结构体大小 `-33.3%` (`72 B -> 48 B`)、字符串循环分配 `-98.4%`、切片预分配 `-100.0%`

完整自动生成评分卡请查看 [docs/VERIFICATION.md](./docs/VERIFICATION.md)（`make verify-report`）。

---

## 开发与贡献

```bash
make test         # go vet ./... && go test -race ./...
make build        # 构建 ./bin/godori
make build-lite   # 构建轻量无头 ./bin/godori-lite (-tags notui)
```

欢迎提交 Issue 与 Pull Request。本项目基于 [MIT License](./LICENSE) 开源。
