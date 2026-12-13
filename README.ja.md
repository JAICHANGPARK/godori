<p align="center">
  <img src="./docs/assets/banner.png" alt="godori banner" width="100%" />
</p>

<p align="center">
  <img src="./docs/assets/icon.png" alt="godori icon" width="96" />
</p>

<h1 align="center">godori (ゴドリ)</h1>

<p align="center">
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white" alt="Go Version" /></a>
  <a href="https://pkg.go.dev/github.com/JAICHANGPARK/godori"><img src="https://pkg.go.dev/badge/github.com/JAICHANGPARK/godori.svg" alt="Go Reference" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT" /></a>
  <a href="./slides/README.md"><img src="https://img.shields.io/badge/GDG_DevFest-2026-4285F4?logo=google&logoColor=white" alt="GDG DevFest 2026" /></a>
</p>

<p align="center">
  <a href="./README.md">English</a> | <a href="./README.ko.md">한국어</a> | <a href="./README.ja.md">日本語</a> | <a href="./README.zh-CN.md">中文</a>
</p>

`godori` は、対象プロジェクトのソースコードを**1行も変更せず**に `go.mod` ディレクトリやライブ `pprof` エンドポイントを即座に解析できる **Go 1.22+ メモリ・Goroutine 解析ツール** (CLI + Bubble Tea TUI + Antigravity Agent Skill) です。

1. **ヒープエスケープ & 8B メモリブロック可視化** (`-gcflags="-m=2"` 重複排除 + Struct パディング Before/After)
2. **Goroutine 生成マップ & 14 種類の静的リスク検出** (`go`, `wg.Go`, `errgroup.Go`, クラウド OOM ルール)
3. **Go 1.27 `goroutineleak` + `MemStats` アリーナ + コンテナ OOM ETA**

---

## 検証・信頼性スコアカード

14 個の静的ルール精度（`Precision = 100.0%` / `Recall = 100.0%` / `FPR = 0.0%`）と修正前後の最適化効果は [`evals/eval_test.go`](./evals/eval_test.go) で自動計測しています（再現: `make verify` / 詳細: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)）：

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori Verification and Reliability Scorecard" width="100%" />
</p>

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

---

## AI エージェントスキル (`godori-oom-leak-guard`)

`JetBrains/go-modern-guidelines` のように Go バージョンを自動認識する独立配布スキル ([`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md)) を提供しています（初回実行時に自動インストールする `run-tool.sh` / `run-tool.ps1` ラッパー付き）。

```bash
# 方法 1: skills CLI でインストール（推奨: Antigravity / Claude Code / Codex / Cursor など）
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard -g
```

| エージェント | プロジェクト単位パス | グローバルパス |
| :--- | :--- | :--- |
| **Antigravity** | `.agents/skills/godori-oom-leak-guard` | `~/.gemini/config/skills/godori-oom-leak-guard` |
| **Claude Code** | `.claude/skills/godori-oom-leak-guard` | `~/.claude/skills/godori-oom-leak-guard` |
| **OpenAI Codex** | `.agents/skills/godori-oom-leak-guard` | `~/.codex/skills/godori-oom-leak-guard` |
| **Cursor** | `.cursor/skills/godori-oom-leak-guard` | `~/.cursor/skills/godori-oom-leak-guard` |
| **Gemini CLI / 汎用** | `.agents/skills/godori-oom-leak-guard` | `~/.agents/skills/godori-oom-leak-guard` |

1. **Go バージョン別 OOM・リークルール一覧**: `godori list --file-path path/to/file.go`
2. **修正パターン (Avoid/Prefer) 確認**: `godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT`
3. **変更前後の高速検証**: `godori scan <dir> --fast --format json --fail-on high`
