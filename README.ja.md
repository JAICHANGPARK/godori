<p align="center">
  <img src="./docs/assets/banner.png" alt="godori banner" width="100%" />
</p>

<p align="center">
  <img src="./docs/assets/icon.png" alt="godori icon" width="96" />
</p>

<h1 align="center">godori (ゴドリ / 고도리)</h1>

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
  <img src="./docs/assets/demo.ja.gif" alt="godori インタラクティブチュートリアルデモ" width="100%" />
</p>

> **TUI 画面ガイド (`godori tui`)**
> 1. **Overview**: 1秒未満の全体スキャンサマリーと重大度順（`HIGH`）OOM・リーク警告
> 2. **Heap Escapes**: コンパイラ（`-gcflags="-m=2"`）根拠で GC 負荷を増やすコード行を特定
> 3. **Memory Blocks**: 8B パディング（`..`）可視化 ＋ `f` キーで自動修正 Diff プレビュー（`[/]` スクロール）
> 4. **Goroutines & Risks**: `s` キー重要度フィルタ、`Enter` で Avoid/Prefer 修正ガイド、`L` キーで即時言語切替（`EN` / `한국어` / `中文` / `日本語`）

> **Go + 道理 (Dori)**: Go のメモリと Goroutine が動く道理を見抜く解析ツール  
> **3つの領域**: ① ヒープエスケープ・8B メモリブロック ② Goroutine リーク・OOM リスク ③ ランタイム `pprof`・`goroutineleak` を一括診断します。

`godori` は **コード変更不要・シングルバイナリの Go 1.22+ メモリ & Goroutine 解析ツール**（CLI + Bubble Tea TUI + Antigravity Agent Skill）です。既存の `go.mod` ディレクトリ（Go 1.22〜1.27+）や稼働中の `pprof` エンドポイントを指定するだけで、ヒープエスケープ・構造体パディング・Goroutine リーク・コンテナ OOM リスク・ベンチマーク割り当てを解析します。

---

## なぜ単なる AI プロンプトではなく `godori` なのか？

LLM に「Go のメモリリークを直して」と指示するだけでは、コンパイラの事実やランタイムプロファイルなしの推測に頼ってしまいます。`godori` はエンジニアと AI エージェントの双方に**決定論的なコンパイラ・ランタイム根拠**を提供します：

| 比較項目 | 単なる AI プロンプト | **`godori`** |
| :--- | :--- | :--- |
| **コンパイラ・型の根拠** | テキストからエスケープやサイズを推測 | `-gcflags="-m=2"` + `go/types` の正確なバイトオフセット + 関数間コールグラフを解析 |
| **検証済みの安全な自動修正** | テストが壊れる可能性のある自由編集 | `godori fix --verify` がコメント・タグを保持したまま AST フィールドを再配置し、`go test` 失敗時は**自動ロールバック** |
| **ランタイム・OOM トレンド** | 稼働中 Pod やヒープを参照不可 | マルチサンプル `--diff --samples 5 --gc --mem-limit` 線形回帰 + Go 1.27 `goroutineleak` |
| **CI・チームガバナンス** | 実行ごとに結果が変動 | `.godori.yaml`、`//godori:ignore` 監査証跡、`--format sarif`/`github`、終了コード `3` ゲート |

| 機能 | `go tool pprof` | `golangci-lint` / `fieldalignment` | `uber-go/goleak` | **`godori`** |
| :--- | :---: | :---: | :---: | :---: |
| コード無修正スキャン (`go.mod` dir) | - | 対応 | - | **対応** |
| 8B 構造体メモリブロック可視化 (Before/After) | - | テキスト警告のみ | - | **対応 (CLI + TUI)** |
| `-gcflags="-m=2"` エスケープ重複排除・分類 | - | - | - | **対応** |
| Goroutine 生成マップ (`go`, `wg.Go`, `errgroup.Go`) | - | 一部 | ランタイムのみ | **対応** |
| クラウド OOM・CVE 静的ルール (`ReadAll`, 圧縮爆弾, `GOMEMLIMIT`, HTTP/SQL/Regex/Docker) | - | 一部 | - | **対応 (20 ルール)** |
| Go 1.27 `goroutineleak` + `MemStats` アリーナ + OOM ETA | 手動 | - | テストのみ | **対応** |
| AI 向け JSON (`encoding/json`) & エージェントスキル | - | - | - | **対応** |
| 軽量 CI モード (`--fast`, `-tags notui`, 終了コードゲート) | - | 対応 | - | **対応** |

---

## 検証と信頼性

全 20 個の静的ルール精度（`Precision = 100.0%` / `Recall = 100.0%` / `FPR = 0.0%`）と修正前後の最適化効果は [`evals/eval_test.go`](./evals/eval_test.go) で継続的に自動計測されています：

<p align="center">
  <img src="./docs/assets/reliability-scorecard.svg" alt="godori Verification and Reliability Scorecard" width="100%" />
</p>

```mermaid
xychart-beta
    title "godori 実測精度 & 最適化削減率 (%)"
    x-axis ["Precision", "Recall", "構造体サイズ", "文字列割当", "スライス割当", "Cloud OOM"]
    y-axis "スコア / 削減率 (%)" 0 --> 100
    bar [100.0, 100.0, 33.3, 98.4, 100.0, 100.0]
```

- 詳細スコアカード: [`docs/VERIFICATION.md`](./docs/VERIFICATION.md)
- ローカル再現: `make verify`（グラフ・レポート再生成: `make verify-report`）

---

## 出力プレビュー

### 1. 8バイト構造体メモリブロック (`godori padding`)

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

### 2. クラウド OOM リスク・ランタイムアリーナ・サイズ分布 (`godori pprof --diff --mem-limit`)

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

## インストール

```bash
# 最新 CLI + TUI をインストール
go install -trimpath -ldflags="-s -w" github.com/JAICHANGPARK/godori/cmd/godori@latest

# ソースからビルド
make build        # フル CLI + Bubble Tea TUI (./bin/godori)
make build-lite   # TUI 依存なしの軽量ヘッドレス CLI (./bin/godori-lite)
make install      # $GOPATH/bin へインストール
```

---

## クイックスタート & CLI リファレンス

```bash
# 1. プロジェクト全体スキャン（エスケープ + 8B パディングブロック + 20 静的ルール）
godori scan /path/to/your-go-project

# 2. 超高速 CI / pre-commit スキャン（コンパイラビルドをスキップ、~50-80ms）
godori scan /path/to/your-go-project --fast --fail-on high

# 3. Markdown / JSON レポート出力
godori scan ./examples/leaky-app --format md --out report.md
godori scan ./examples/leaky-app --format json

# 4. 8B 構造体ブロック & ベンチマーク解析
godori padding ./examples/leaky-app
godori bench ./examples/stream-pipeline

# 5. インタラクティブ 5タブ Bubble Tea TUI (`L` キーで EN / 한국어 / 中文 / 日本語 切替)
godori tui ./examples/leaky-app
godori scan --fast --lang ja ./examples/leaky-app

# 6. ゼロ設定チーム導入 & PR 差分・ベースライン CI
godori init --ci
godori scan . --fast --write-baseline .godori-baseline.json
godori scan . --fast --baseline .godori-baseline.json --changed-since origin/main --format github --fail-on high
```

### `go test` リークガード (`pkg/leakguard`)

`go test` に外部依存なしで Goroutine リークとライブヒープ増加の上限検証を組み込めます：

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

## クラウド・Kubernetes OOM 障害対応プレイブック

Pod が `OOMKilled`（終了コード 137）に近づいている場合：

```bash
# Kubernetes Pod の pprof ポートをフォワード
kubectl port-forward pod/my-api-7d9f8 6060:6060

# メモリ上限(--mem-limit) + 強制 GC(--gc) + リーク検出ゲート(--fail-on-leak)
godori pprof http://localhost:6060 --diff 5s --gc --mem-limit 512MiB --fail-on-leak

# TUI でライブメモリブロック・Goroutine 群・OOM 余裕度を監視
godori tui --pprof http://localhost:6060 --mem-limit 512MiB --gc
```

`godori` の自動チェック項目：
- **コンテナ `GOMEMLIMIT` 設定** (`go.mod`, `Dockerfile`, `*.yaml`, `debug.SetMemoryLimit`, `automemlimit` — `OOM_MISSING_MEMLIMIT`)
- **ヒープ増加率 & OOM 到達予測時間 (ETA)** (`--diff` + `--mem-limit`)
- **確定 `goroutineleak` クラスタ**（Go 1.27 ネイティブリーク検出器連携）
- **無制限割り当て & リソースリーク** (`io.ReadAll`, 圧縮爆弾, 未クローズの `http.Response.Body`/`*sql.Rows`, 無制限 `map`, `subslice` 保持)

---

## 静的検出ルール (20 Rules)

| 重要度 | Rule ID | カテゴリ | 検出内容と推奨修正 |
| :--- | :--- | :--- | :--- |
| **HIGH** | `GOROUTINE_UNBOUNDED_LOOP` | `goroutine` | ループ内の無制限 `go` -> セマフォチャネルまたは `errgroup.SetLimit` で制限 |
| **HIGH** | `GOROUTINE_NO_CANCEL` | `goroutine` | `ctx`/`done` のない無限ループ・チャネル待機 -> `<-ctx.Done()` を select |
| **HIGH** | `GOROUTINE_MISSING_CANCEL` | `goroutine` | `context.WithCancel`/`WithTimeout` の `cancel` 破棄 -> 即座に `defer cancel()` |
| **HIGH** | `GOROUTINE_WG_ADD_IN_GO` | `goroutine` | `go func()` 内での `wg.Add(1)` 競合 -> `go` の前に呼ぶか `wg.Go()` を使用 |
| **HIGH** | `MEMORY_TIME_AFTER_IN_LOOP` | `memory` | ループ内の `time.After` -> `time.NewTimer` を生成し `Reset` で再利用 |
| **HIGH** | `MEMORY_UNBOUNDED_READALL` | `memory` | 無制限 `io.ReadAll` -> `http.MaxBytesReader` または `io.LimitReader` で制限 |
| **HIGH** | `OOM_DECOMPRESSION_BOMB` | `memory` | `gzip`/`zlib`/`flate`/`bzip2`/`tar`/`zip` リーダーを `io.LimitReader` なしで `io.Copy` へ渡す (CWE-409) |
| **HIGH** | `OOM_REGEXP_COMPILE_DYNAMIC` | `memory` | 動的入力またはループ内での `regexp.Compile`/`MustCompile` (CVE-2022-24921, CWE-400) |
| **HIGH** | `OOM_HTTP_NO_TIMEOUT` | `goroutine` | `http.Get`/`ListenAndServe`/`DefaultClient` やタイムアウト未設定の `Client`/`Server` (CWE-400) |
| **HIGH** | `OOM_RACE_FLAG_IN_DOCKERFILE` | `memory` | 本番 `Dockerfile` で `go build -race` を実行 (RSS 5〜10倍増, exit 137) |
| **HIGH** | `RESOURCE_UNCLOSED_HTTP_BODY` | `resource` | `resp.Body` 未クローズ -> `defer resp.Body.Close()` |
| **HIGH** | `RESOURCE_UNCLOSED_SQL_ROWS` | `resource` | `*sql.Rows` 未クローズ -> `defer rows.Close()` (CWE-400) |
| **MED** | `OOM_MISSING_MEMLIMIT` | `memory` | コンテナ環境で `GOMEMLIMIT` / `SetMemoryLimit` 未設定 |
| **MED** | `MEMORY_SYNC_POOL_OVERSIZED_PUT` | `memory` | `Cap()`/`cap()` 上限チェックなしで `*bytes.Buffer`/`*strings.Builder`/`[]byte` を `sync.Pool.Put` へ返却 |
| **MED** | `MEMORY_UNBOUNDED_MAP_GROWTH` | `memory` | `delete`/`clear`/上限なしで増え続けるグローバル・長期 `map` |
| **MED** | `MEMORY_DEFER_IN_LOOP` | `resource` | ループ内の `defer` -> 反復処理をヘルパー関数へ切り出し |
| **MED** | `RESOURCE_UNCLOSED_TICKER` | `resource` | `time.NewTicker` の `Stop()` 漏れ -> `defer ticker.Stop()` |
| **MED** | `MEMORY_SUBSLICE_RETENTION` | `memory` | 大きな `ReadAll`/`ReadFile` バッファの部分スライス返却 -> `bytes.Clone` でコピー |
| **LOW** | `MEMORY_LOOP_STRING_CONCAT` | `memory` | ループ内の文字列 `+=` 連結 -> `strings.Builder` + `Grow` |
| **LOW** | `MEMORY_LOOP_SLICE_APPEND_NO_CAP` | `memory` | ループ内の初期容量 0 スライス `append` -> `make([]T, 0, n)` |

---

## AI エージェントスキル (`godori-oom-leak-guard`)

`JetBrains/go-modern-guidelines` のように Go バージョンを自動認識する独立配布スキル（[`skills/godori-oom-leak-guard/`](./skills/godori-oom-leak-guard/SKILL.md)、ミラー: [`.agents/skills/godori-oom-leak-guard/`](./.agents/skills/godori-oom-leak-guard/SKILL.md)）を提供しています（初回実行時に自動インストールする `run-tool.sh` / `run-tool.ps1` ラッパー付き）。

### 方法 1: `skills` CLI でインストール（推奨）

Antigravity、Claude Code、Codex、Cursor、Gemini CLI などの対象エージェントを選択して導入できます：

```bash
# 現在のプロジェクトにインストール
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard

# または全プロジェクトで使えるようグローバルインストール
npx skills add JAICHANGPARK/godori --skill godori-oom-leak-guard -g
```

### 方法 2: エージェント別手動コピー

| エージェント | プロジェクト単位パス | グローバル (Global) パス |
| :--- | :--- | :--- |
| **Antigravity** | `.agents/skills/godori-oom-leak-guard` | `~/.gemini/config/skills/godori-oom-leak-guard` |
| **Claude Code** | `.claude/skills/godori-oom-leak-guard` | `~/.claude/skills/godori-oom-leak-guard` |
| **OpenAI Codex** | `.agents/skills/godori-oom-leak-guard` | `~/.codex/skills/godori-oom-leak-guard` |
| **Cursor** | `.cursor/skills/godori-oom-leak-guard` | `~/.cursor/skills/godori-oom-leak-guard` |
| **Gemini CLI / 汎用** | `.agents/skills/godori-oom-leak-guard` | `~/.agents/skills/godori-oom-leak-guard` |

```bash
git clone https://github.com/JAICHANGPARK/godori.git /tmp/godori

# Antigravity / Claude Code / Codex / Cursor（グローバル配置例）
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.gemini/config/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.claude/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.codex/skills/
cp -R /tmp/godori/skills/godori-oom-leak-guard ~/.cursor/skills/
```

- **自動キャッシュインストール**: 初回実行時に `run-tool.sh`（macOS/Linux）または `run-tool.ps1`（Windows）が `~/.cache/godori/`（Windows は `%LOCALAPPDATA%\godori\`）へ `godori@<VERSION>` を自動 `go install` します（`PATH` 上の `godori` へもフォールバック）。
- **ローカル開発モード**: `make dev-install` 実行後 `GODORI_DEV=1` を設定するとローカル変更版でテストできます。

1. **Go バージョン別 OOM・リークルール確認**: `godori list --file-path path/to/file.go`
2. **修正パターン (Avoid/Prefer) 参照**: `godori explain MEMORY_UNBOUNDED_READALL OOM_MISSING_MEMLIMIT`
3. **修正前後の検証**: `godori scan <dir> --fast --format json --fail-on high`（および `pprof --diff --mem-limit` / `bench`）

---

## サンプルプロジェクト (`examples/`)

| サンプル | 説明 | 実行コマンド |
| :--- | :--- | :--- |
| `examples/leaky-app` | 総合リーク・エスケープ・パディング + `--serve :6060` ライブ `pprof` | `godori scan ./examples/leaky-app` |
| `examples/http-api-service` | マルチパッケージ Web API (`cache`, `handler`, `worker`, `cmd/server`) | `godori scan ./examples/http-api-service` |
| `examples/oom-incident-lab` | 実践 HTTP・Docker (`exit 137`) OOM・Goroutine リーク・GC スラッシング再現ラボ ([ガイド](./examples/oom-incident-lab/README.md)) | `godori scan ./examples/oom-incident-lab` |
| `examples/stream-pipeline` | ライブラリ専用モジュール（クロージャ/ボクシング/ファンアウト割り当てボトルネック） | `godori bench ./examples/stream-pipeline` |
| `examples/clean-service` | Go 1.27 ベストプラクティス（検出 **0件**, パディング無駄 **0件**） | `godori scan ./examples/clean-service` |

---

## DevFest 2026 発表スライド (`slides/`)

GDG DevFest 2026 公式テンプレート発表資料：
- **スライド & 発表ノート**: [slides/README.md](./slides/README.md)
- **オフラインエクスポート**: [godori-devfest-2026.pdf](./slides/godori-devfest-2026.pdf) | [godori-devfest-2026.pptx](./slides/godori-devfest-2026.pptx)

## 検証と信頼性 (`make verify`)

`godori` と `godori-oom-leak-guard` スキルは `make verify` および GitHub Actions CI（Go 1.22 & 最新版）で決定論的に検証されています：

- **20 静的ルール精度**: `Precision = 100.0%` | `Recall = 100.0%` | `FPR = 0.0%` (`TP=20, FP=0, FN=0, TN=20`)
- **クリーン対照 & セルフドッグフーディング**: `examples/clean-service` 検出 `0件`、`godori` 自身のスキャンで HIGH 検出 `0件`・パディング無駄 `0 B`
- **スキル整合性 & ラッパー E2E**: `skills/` と `.agents/skills/` のバイト一致、`SKILL.md` ルール ID 100% 有効、`run-tool.sh` ゲート検証済み
- **実測改善効果**: 構造体サイズ `-33.3%` (`72 B -> 48 B`)、文字列ループ割り当て `-98.4%`、スライス事前割り当て `-100.0%`

自動生成された完全なスコアカードは [docs/VERIFICATION.md](./docs/VERIFICATION.md)（`make verify-report`）を参照してください。

---

## 開発・コントリビュート

```bash
make test         # go vet ./... && go test -race ./...
make build        # ./bin/godori をビルド
make build-lite   # 軽量ヘッドレス ./bin/godori-lite (-tags notui) をビルド
```

Issue や Pull Request を歓迎します。ライセンスは [MIT License](./LICENSE) に準拠します。
