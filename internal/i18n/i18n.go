// Package i18n provides zero-dependency localization for English (en), Korean (ko),
// Simplified Chinese (zh), and Japanese (ja) across godori's CLI, TUI, and reports.
package i18n

import (
	"fmt"
	"os"
	"strings"
)

// Lang identifies a supported UI/report language.
type Lang string

const (
	LangEN Lang = "en"
	LangKO Lang = "ko"
	LangZH Lang = "zh"
	LangJA Lang = "ja"
)

// ParseLang parses an explicit language flag or locale string.
// When s is empty, DetectLang() is returned.
func ParseLang(s string) (Lang, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if norm == "" || norm == "auto" {
		return DetectLang(), nil
	}
	switch {
	case norm == "en" || norm == "english" || strings.HasPrefix(norm, "en_") || strings.HasPrefix(norm, "en-"):
		return LangEN, nil
	case norm == "ko" || norm == "kr" || norm == "korean" || strings.HasPrefix(norm, "ko_") || strings.HasPrefix(norm, "ko-"):
		return LangKO, nil
	case norm == "zh" || norm == "cn" || norm == "chinese" || strings.HasPrefix(norm, "zh_") || strings.HasPrefix(norm, "zh-"):
		return LangZH, nil
	case norm == "ja" || norm == "jp" || norm == "japanese" || strings.HasPrefix(norm, "ja_") || strings.HasPrefix(norm, "ja-"):
		return LangJA, nil
	default:
		return "", fmt.Errorf("unsupported language %q (expected en, ko, zh, or ja)", s)
	}
}

// DetectLang resolves the user's preferred language from GODORI_LANG or system locale env vars.
func DetectLang() Lang {
	for _, env := range []string{"GODORI_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.ToLower(strings.TrimSpace(os.Getenv(env)))
		if v == "" {
			continue
		}
		switch {
		case strings.HasPrefix(v, "ko"):
			return LangKO
		case strings.HasPrefix(v, "zh"):
			return LangZH
		case strings.HasPrefix(v, "ja"):
			return LangJA
		case strings.HasPrefix(v, "en"):
			return LangEN
		}
	}
	return LangEN
}

// NextLang cycles through supported languages in order: en -> ko -> zh -> ja -> en.
func NextLang(l Lang) Lang {
	switch l {
	case LangEN:
		return LangKO
	case LangKO:
		return LangZH
	case LangZH:
		return LangJA
	default:
		return LangEN
	}
}

// LangLabel returns a compact display badge for the active language.
func LangLabel(l Lang) string {
	switch l {
	case LangKO:
		return "한국어"
	case LangZH:
		return "中文"
	case LangJA:
		return "日本語"
	default:
		return "EN"
	}
}

// T looks up a localized UI/CLI message key, falling back to English if missing.
func T(lang Lang, key string) string {
	if table, ok := messages[lang]; ok {
		if val, exists := table[key]; exists {
			return val
		}
	}
	if val, exists := messages[LangEN][key]; exists {
		return val
	}
	return key
}

var messages = map[Lang]map[string]string{
	LangEN: {
		"tab.overview":             "1 Overview",
		"tab.escapes":              "2 Heap Escapes",
		"tab.blocks":               "3 Memory Blocks",
		"tab.goroutines":           "4 Goroutines & Risks",
		"tab.bench":                "5 Bench / Runtime",
		"live.tab.goroutines":      "1 Goroutine Clusters & Leaks",
		"live.tab.heap":            "2 Heap & Memory Blocks",
		"tui.scanning":             "Scanning Go project (compiler escape analysis + AST/types)...",
		"tui.no_report":            "No report available.",
		"tui.help.default":         "1-5/tab: switch | j/k/arrows: navigate | /: filter | L: lang | R: rescan | q: quit",
		"tui.help.bench":           "1-5/tab: switch | r: run benchmarks | L: lang | R: rescan | q: quit",
		"tui.help.filter":          "Filter mode: type to filter | enter: apply | esc: clear & exit",
		"tui.live.connecting":      "Connecting to pprof endpoint...",
		"tui.live.help":            "1/2/tab: pane | j/k: select | space: pause/resume | b: reset baseline | L: lang | r: refresh | q: quit",
		"tui.live.alert_leak":      "ALERT: Go 1.27 goroutineleak detected %d leaked cluster(s)!",
		"tui.live.confirmed_leak":  "CONFIRMED GOROUTINE LEAK (Go 1.27 goroutineleak)",
		"tui.live.no_goroutines":   "No goroutines found.",
		"tui.live.no_heap":         "No heap samples available.",
		"kpi.packages":             "Packages",
		"kpi.escapes":              "Heap Escapes",
		"kpi.padding":              "Padding Savings",
		"kpi.goroutines":           "Goroutines",
		"kpi.risks":                "Risks",
		"kpi.scan":                 "Scan",
		"sec.escape_categories":    "Escape Categories",
		"sec.top_risks":            "Top Priority Risks",
		"sec.static_risks":         "Static Goroutine & Memory Risks",
		"sec.struct_padding":       "Struct Padding Optimizations",
		"sec.top_escape_files":     "Top Escape Hotspot Files",
		"sec.heap_escapes":         "Heap Escapes",
		"sec.goroutine_spawns":     "Goroutine Spawns",
		"sec.benchmarks":           "Benchmarks",
		"sec.size_classes":         "Heap Object Block Size Classes",
		"sec.top_alloc_space":      "Top alloc_space Functions (pprof)",
		"sec.confirmed_leaks":      "Confirmed Goroutine Leaks (Go 1.27 goroutineleak)",
		"sec.goroutine_states":     "Goroutine States",
		"sec.goroutine_clusters":   "Top Goroutine Clusters",
		"sec.runtime_mem_blocks":   "Go Runtime Memory Blocks (MemStats)",
		"sec.top_heap_inuse":       "Top Heap Inuse",
		"sec.oom_assessment":       "Cloud OOM Risk Assessment",
		"lbl.none_detected":        "None detected",
		"lbl.no_risks":             "No static risks detected",
		"lbl.no_escapes_filter":    "No heap escapes match the current filter.",
		"lbl.no_structs":           "No struct memory layouts found.",
		"lbl.no_goroutines_filter": "No goroutine spawns or risks match the current filter.",
		"lbl.bench_prompt":         "Press `r` to run benchmarks + `-memprofile` analysis on this project.",
		"lbl.bench_running":        "Running `go test -bench=. -benchmem -memprofile`...",
		"lbl.no_benchmarks":        "No benchmarks found.",
		"lbl.current_blocks":       "Current Memory Blocks (8B words):",
		"lbl.optimal_blocks":       "Optimal Memory Blocks (8B words):",
		"lbl.field_legend":         "Field Legend:",
		"lbl.suggested_order":      "Suggested Order:",
		"lbl.optimal_ok":           "already optimal alignment",
		"lbl.fix":                  "Fix",
		"lbl.why":                  "Why",
		"lbl.location":             "Location",
		"lbl.title":                "Title",
		"lbl.category":             "Category",
		"lbl.package":              "Package",
		"lbl.summary":              "Summary",
		"lbl.stack_trace":          "Stack Trace:",
	},
	LangKO: {
		"tab.overview":             "1 개요",
		"tab.escapes":              "2 힙 이스케이프",
		"tab.blocks":               "3 메모리 블록",
		"tab.goroutines":           "4 고루틴 · 위험",
		"tab.bench":                "5 벤치 · 런타임",
		"live.tab.goroutines":      "1 고루틴 클러스터 · 누수",
		"live.tab.heap":            "2 힙 · 메모리 블록",
		"tui.scanning":             "Go 프로젝트 스캔 중 (컴파일러 이스케이프 분석 + AST/타입)...",
		"tui.no_report":            "리포트가 없습니다.",
		"tui.help.default":         "1-5/tab: 탭 전환 | j/k/방향키: 이동 | /: 필터 | L: 언어 | R: 재스캔 | q: 종료",
		"tui.help.bench":           "1-5/tab: 탭 전환 | r: 벤치마크 실행 | L: 언어 | R: 재스캔 | q: 종료",
		"tui.help.filter":          "필터 모드: 검색어 입력 | enter: 적용 | esc: 초기화 및 종료",
		"tui.live.connecting":      "pprof 엔드포인트에 연결 중...",
		"tui.live.help":            "1/2/tab: 패널 | j/k: 선택 | space: 일시정지 | b: 기준선 리셋 | L: 언어 | r: 새로고침 | q: 종료",
		"tui.live.alert_leak":      "경고: Go 1.27 goroutineleak에서 %d개의 누수 클러스터를 탐지했습니다!",
		"tui.live.confirmed_leak":  "확정된 고루틴 누수 (Go 1.27 goroutineleak)",
		"tui.live.no_goroutines":   "고루틴이 없습니다.",
		"tui.live.no_heap":         "힙 샘플이 없습니다.",
		"kpi.packages":             "패키지",
		"kpi.escapes":              "힙 이스케이프",
		"kpi.padding":              "패딩 절감",
		"kpi.goroutines":           "고루틴",
		"kpi.risks":                "위험 탐지",
		"kpi.scan":                 "소요 시간",
		"sec.escape_categories":    "이스케이프 원인 분류",
		"sec.top_risks":            "우선 조치 위험 항목",
		"sec.static_risks":         "정적 고루틴 · 메모리 위험",
		"sec.struct_padding":       "Struct 패딩 최적화",
		"sec.top_escape_files":     "이스케이프 상위 파일",
		"sec.heap_escapes":         "힙 이스케이프",
		"sec.goroutine_spawns":     "고루틴 스폰 지점",
		"sec.benchmarks":           "벤치마크 결과",
		"sec.size_classes":         "힙 객체 블록 크기 분포",
		"sec.top_alloc_space":      "상위 alloc_space 함수 (pprof)",
		"sec.confirmed_leaks":      "확정된 고루틴 누수 (Go 1.27 goroutineleak)",
		"sec.goroutine_states":     "고루틴 상태 분포",
		"sec.goroutine_clusters":   "상위 고루틴 클러스터",
		"sec.runtime_mem_blocks":   "Go 런타임 메모리 블록 (MemStats)",
		"sec.top_heap_inuse":       "상위 힙 사용(Inuse) 함수",
		"sec.oom_assessment":       "클라우드 OOM 위험 평가",
		"lbl.none_detected":        "탐지된 항목 없음",
		"lbl.no_risks":             "정적 위험이 탐지되지 않았습니다",
		"lbl.no_escapes_filter":    "필터 조건에 맞는 힙 이스케이프가 없습니다.",
		"lbl.no_structs":           "분석된 Struct 레이아웃이 없습니다.",
		"lbl.no_goroutines_filter": "필터 조건에 맞는 고루틴 또는 위험 항목이 없습니다.",
		"lbl.bench_prompt":         "`r` 키를 누르면 벤치마크 + `-memprofile` 분석을 실행합니다.",
		"lbl.bench_running":        "`go test -bench=. -benchmem -memprofile` 실행 중...",
		"lbl.no_benchmarks":        "벤치마크가 없습니다.",
		"lbl.current_blocks":       "현재 메모리 블록 (8B 단위):",
		"lbl.optimal_blocks":       "최적화 메모리 블록 (8B 단위):",
		"lbl.field_legend":         "필드 범례:",
		"lbl.suggested_order":      "권장 필드 순서:",
		"lbl.optimal_ok":           "이미 최적 정렬됨",
		"lbl.fix":                  "해결책",
		"lbl.why":                  "원인",
		"lbl.location":             "위치",
		"lbl.title":                "제목",
		"lbl.category":             "분류",
		"lbl.package":              "패키지",
		"lbl.summary":              "요약",
		"lbl.stack_trace":          "스택 트레이스:",
	},
	LangZH: {
		"tab.overview":             "1 概览",
		"tab.escapes":              "2 堆逃逸",
		"tab.blocks":               "3 内存块",
		"tab.goroutines":           "4 协程与风险",
		"tab.bench":                "5 基准测试",
		"live.tab.goroutines":      "1 Goroutine 聚类与泄漏",
		"live.tab.heap":            "2 堆与内存块",
		"tui.scanning":             "正在扫描 Go 项目 (编译器逃逸分析 + AST/类型检查)...",
		"tui.no_report":            "暂无报告。",
		"tui.help.default":         "1-5/tab: 切换标签 | j/k/方向键: 移动 | /: 过滤 | L: 语言 | R: 重新扫描 | q: 退出",
		"tui.help.bench":           "1-5/tab: 切换标签 | r: 运行基准测试 | L: 语言 | R: 重新扫描 | q: 退出",
		"tui.help.filter":          "过滤模式: 输入关键字 | enter: 应用 | esc: 清除并退出",
		"tui.live.connecting":      "正在连接 pprof 端点...",
		"tui.live.help":            "1/2/tab: 切换面板 | j/k: 选择 | space: 暂停/继续 | b: 重置基线 | L: 语言 | r: 刷新 | q: 退出",
		"tui.live.alert_leak":      "告警: Go 1.27 goroutineleak 检测到 %d 个泄漏组!",
		"tui.live.confirmed_leak":  "已确认的 Goroutine 泄漏 (Go 1.27 goroutineleak)",
		"tui.live.no_goroutines":   "未发现 Goroutine。",
		"tui.live.no_heap":         "暂无堆采样数据。",
		"kpi.packages":             "包数量",
		"kpi.escapes":              "堆逃逸",
		"kpi.padding":              "对齐可省",
		"kpi.goroutines":           "协程数",
		"kpi.risks":                "风险项",
		"kpi.scan":                 "耗时",
		"sec.escape_categories":    "逃逸原因分类",
		"sec.top_risks":            "高优先级风险",
		"sec.static_risks":         "静态 Goroutine 与内存风险",
		"sec.struct_padding":       "结构体内存对齐优化",
		"sec.top_escape_files":     "逃逸热点文件",
		"sec.heap_escapes":         "堆逃逸明细",
		"sec.goroutine_spawns":     "Goroutine 启动点",
		"sec.benchmarks":           "基准测试结果",
		"sec.size_classes":         "堆对象大小分级分布",
		"sec.top_alloc_space":      "Top alloc_space 函数 (pprof)",
		"sec.confirmed_leaks":      "已确认的 Goroutine 泄漏 (Go 1.27 goroutineleak)",
		"sec.goroutine_states":     "Goroutine 状态分布",
		"sec.goroutine_clusters":   "Top Goroutine 聚类",
		"sec.runtime_mem_blocks":   "Go 运行时内存块 (MemStats)",
		"sec.top_heap_inuse":       "Top 堆占用(Inuse)函数",
		"sec.oom_assessment":       "云原生 OOM 风险评估",
		"lbl.none_detected":        "未检测到",
		"lbl.no_risks":             "未检测到静态风险",
		"lbl.no_escapes_filter":    "没有匹配当前过滤条件的堆逃逸。",
		"lbl.no_structs":           "未找到结构体内存布局。",
		"lbl.no_goroutines_filter": "没有匹配当前过滤条件的协程或风险项。",
		"lbl.bench_prompt":         "按 `r` 运行基准测试与 `-memprofile` 内存剖析。",
		"lbl.bench_running":        "正在运行 `go test -bench=. -benchmem -memprofile`...",
		"lbl.no_benchmarks":        "未找到基准测试。",
		"lbl.current_blocks":       "当前内存块 (8B 字长):",
		"lbl.optimal_blocks":       "优化后内存块 (8B 字长):",
		"lbl.field_legend":         "字段图例:",
		"lbl.suggested_order":      "建议字段顺序:",
		"lbl.optimal_ok":           "已是最优内存对齐",
		"lbl.fix":                  "修复建议",
		"lbl.why":                  "原因",
		"lbl.location":             "位置",
		"lbl.title":                "标题",
		"lbl.category":             "分类",
		"lbl.package":              "包",
		"lbl.summary":              "摘要",
		"lbl.stack_trace":          "调用栈:",
	},
	LangJA: {
		"tab.overview":             "1 概要",
		"tab.escapes":              "2 ヒープエスケープ",
		"tab.blocks":               "3 メモリブロック",
		"tab.goroutines":           "4 ゴルーチン・リスク",
		"tab.bench":                "5 ベンチ・ランタイム",
		"live.tab.goroutines":      "1 Goroutine クラスタ・リーク",
		"live.tab.heap":            "2 ヒープ・メモリブロック",
		"tui.scanning":             "Go プロジェクトをスキャン中 (エスケープ解析 + AST/型検査)...",
		"tui.no_report":            "レポートがありません。",
		"tui.help.default":         "1-5/tab: タブ切替 | j/k/矢印: 移動 | /: フィルタ | L: 言語 | R: 再スキャン | q: 終了",
		"tui.help.bench":           "1-5/tab: タブ切替 | r: ベンチマーク実行 | L: 言語 | R: 再スキャン | q: 終了",
		"tui.help.filter":          "フィルタモード: キーワード入力 | enter: 適用 | esc: クリアして終了",
		"tui.live.connecting":      "pprof エンドポイントに接続中...",
		"tui.live.help":            "1/2/tab: ペイン切替 | j/k: 選択 | space: 一時停止 | b: ベースラインリセット | L: 言語 | r: 更新 | q: 終了",
		"tui.live.alert_leak":      "警告: Go 1.27 goroutineleak により %d 件のリーククラスタを検出しました!",
		"tui.live.confirmed_leak":  "確定した Goroutine リーク (Go 1.27 goroutineleak)",
		"tui.live.no_goroutines":   "Goroutine が見つかりません。",
		"tui.live.no_heap":         "ヒープサンプルがありません。",
		"kpi.packages":             "パッケージ",
		"kpi.escapes":              "ヒープエスケープ",
		"kpi.padding":              "パディング削減",
		"kpi.goroutines":           "ゴルーチン",
		"kpi.risks":                "リスク",
		"kpi.scan":                 "所要時間",
		"sec.escape_categories":    "エスケープ要因分類",
		"sec.top_risks":            "優先対応リスク",
		"sec.static_risks":         "静的 Goroutine・メモリリスク",
		"sec.struct_padding":       "Struct パディング最適化",
		"sec.top_escape_files":     "エスケープ上位ファイル",
		"sec.heap_escapes":         "ヒープエスケープ一覧",
		"sec.goroutine_spawns":     "Goroutine 生成箇所",
		"sec.benchmarks":           "ベンチマーク結果",
		"sec.size_classes":         "ヒープオブジェクトサイズクラス分布",
		"sec.top_alloc_space":      "上位 alloc_space 関数 (pprof)",
		"sec.confirmed_leaks":      "確定した Goroutine リーク (Go 1.27 goroutineleak)",
		"sec.goroutine_states":     "Goroutine 状態内訳",
		"sec.goroutine_clusters":   "上位 Goroutine クラスタ",
		"sec.runtime_mem_blocks":   "Go ランタイムメモリブロック (MemStats)",
		"sec.top_heap_inuse":       "上位ヒープ使用(Inuse)関数",
		"sec.oom_assessment":       "クラウド OOM リスク評価",
		"lbl.none_detected":        "検出なし",
		"lbl.no_risks":             "静的リスクは検出されませんでした",
		"lbl.no_escapes_filter":    "現在のフィルタ条件に一致するエスケープはありません。",
		"lbl.no_structs":           "Struct レイアウトが見つかりません。",
		"lbl.no_goroutines_filter": "現在のフィルタ条件に一致するゴルーチンまたはリスクはありません。",
		"lbl.bench_prompt":         "`r` キーを押してベンチマーク + `-memprofile` 解析を実行します。",
		"lbl.bench_running":        "`go test -bench=. -benchmem -memprofile` を実行中...",
		"lbl.no_benchmarks":        "ベンチマークが見つかりません。",
		"lbl.current_blocks":       "現在のメモリブロック (8B ワード):",
		"lbl.optimal_blocks":       "最適化後メモリブロック (8B ワード):",
		"lbl.field_legend":         "フィールド凡例:",
		"lbl.suggested_order":      "推奨フィールド順序:",
		"lbl.optimal_ok":           "既に最適なアライメントです",
		"lbl.fix":                  "修正案",
		"lbl.why":                  "原因",
		"lbl.location":             "場所",
		"lbl.title":                "タイトル",
		"lbl.category":             "カテゴリ",
		"lbl.package":              "パッケージ",
		"lbl.summary":              "概要",
		"lbl.stack_trace":          "スタックトレース:",
	},
}
