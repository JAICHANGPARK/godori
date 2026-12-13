# godori (ゴドリ)

[![Go Version](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)
[![GDG DevFest 2026](https://img.shields.io/badge/GDG_DevFest-2026-4285F4?logo=google&logoColor=white)](./slides/README.md)

[English](./README.md) | [한국어](./README.ko.md) | [日本語](./README.ja.md) | [中文](./README.zh-CN.md)

`godori` は、対象プロジェクトのソースコードを**1行も変更せず**に `go.mod` ディレクトリやライブ `pprof` エンドポイントを即座に解析できる **Go 1.27 メモリ・Goroutine 解析ツール** (CLI + Bubble Tea TUI + Antigravity Agent Skill) です。

1. **ヒープエスケープ & 8B メモリブロック可視化** (`-gcflags="-m=2"` 重複排除 + Struct パディング Before/After)
2. **Goroutine 生成マップ & 14 種類の静的リスク検出** (`go`, `wg.Go`, `errgroup.Go`, クラウド OOM ルール)
3. **Go 1.27 `goroutineleak` + `MemStats` アリーナ + コンテナ OOM ETA**

---

## インストール & クイックスタート

```bash
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# またはソースからビルド
make build        # フル機能 (CLI + Bubble Tea TUI, ./bin/godori)
make build-lite   # 軽量ヘッドレス CLI (-tags notui, ./bin/godori-lite)
```

```bash
# 1. プロジェクト全体スキャン (日本語出力)
godori scan --lang ja /path/to/your-go-project

# 2. 超高速 CI スキャン (コンパイラビルドをスキップ)
godori scan --fast --fail-on high /path/to/your-go-project

# 3. 8バイトメモリブロック & ベンチマーク確認
godori padding --lang ja ./examples/leaky-app
godori bench --lang ja ./examples/stream-pipeline

# 4. インタラクティブ TUI (`L` キーで EN / 한국어 / 中文 / 日本語 をリアルタイム切替)
godori tui --lang ja ./examples/leaky-app
```

---

## クラウド・Kubernetes OOM デバッグ

```bash
kubectl port-forward pod/my-api-7d9f8 6060:6060
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak --lang ja
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc --lang ja
```

- `OOM_MISSING_MEMLIMIT`: `GOMEMLIMIT` / `debug.SetMemoryLimit` 未設定を検出
- `MEMORY_UNBOUNDED_READALL`, `RESOURCE_UNCLOSED_HTTP_BODY`, `MEMORY_UNBOUNDED_MAP_GROWTH`, `MEMORY_SUBSLICE_RETENTION` を静的検出
- `--diff` + `--mem-limit` により現在のヒープ増加速度から OOM 到達予測時間 (ETA) を算出
