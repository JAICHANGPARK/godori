# godori (花牌三鸟)

[![Go Version](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)
[![GDG DevFest 2026](https://img.shields.io/badge/GDG_DevFest-2026-4285F4?logo=google&logoColor=white)](./slides/README.md)

[English](./README.md) | [한국어](./README.ko.md) | [日本語](./README.ja.md) | [中文](./README.zh-CN.md)

`godori` 是一款**零侵入、单二进制的 Go 1.27 内存与 Goroutine 分析工具** (CLI + Bubble Tea TUI + Antigravity Agent Skill)。无需修改业务代码，直接指定 `go.mod` 目录或在线 `pprof` 地址即可一次捕获三大问题:

1. **堆逃逸分析与 8B 结构体内存块可视化** (`-gcflags="-m=2"` 去重分类 + 内存对齐前后对比)
2. **Goroutine 启动地图与 14 项静态风险检测** (`go`、`wg.Go`、`errgroup.Go` 与云原生 OOM 规则)
3. **Go 1.27 `goroutineleak` + `MemStats` 内存块分布 + 容器 OOM 倒计时 (ETA)**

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
