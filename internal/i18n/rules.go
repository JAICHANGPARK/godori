package i18n

import "github.com/JAICHANGPARK/godori/internal/model"

type ruleText struct {
	title      string
	message    string
	suggestion string
}

// LocalizeFinding returns localized (title, message, suggestion) for a static Finding.
// For LangEN or unknown rules, it returns the original Finding strings.
func LocalizeFinding(lang Lang, f model.Finding) (title, message, suggestion string) {
	if lang == LangEN {
		return f.Title, f.Message, f.Suggestion
	}
	if byRule, ok := ruleTranslations[lang]; ok {
		if tr, exists := byRule[f.RuleID]; exists {
			return tr.title, tr.message, tr.suggestion
		}
	}
	return f.Title, f.Message, f.Suggestion
}

var ruleTranslations = map[Lang]map[string]ruleText{
	LangKO: {
		"GOROUTINE_UNBOUNDED_LOOP": {
			title:      "루프 내 무제한 고루틴 스폰",
			message:    "세마포어, 워커 풀, 또는 errgroup.SetLimit 없이 루프 안에서 고루틴을 생성하면 메모리와 스케줄러 자원이 고갈될 수 있습니다.",
			suggestion: "버퍼 세마포어 채널, 고정 워커 풀, 또는 errgroup.Group.SetLimit으로 동시 실행 수를 제한하세요.",
		},
		"GOROUTINE_NO_CANCEL": {
			title:      "고루틴에 취소(Cancellation) 신호 없음",
			message:    "고루틴 내부에 무한 루프나 블로킹 채널 연산이 있지만 context.Context나 done/stop 채널을 참조하지 않아 종료되지 않을 수 있습니다.",
			suggestion: "context.Context(또는 done 채널)를 전달하고 select 문에서 <-ctx.Done()을 처리해 안전하게 종료하세요.",
		},
		"GOROUTINE_MISSING_CANCEL": {
			title:      "context cancel 함수 미호출/누락",
			message:    "context.WithCancel/WithTimeout/WithDeadline에서 반환된 cancel 함수를 호출하지 않거나 버리면 부모 컨텍스트 종료 전까지 타이머와 리소스가 누수됩니다.",
			suggestion: "컨텍스트 생성 직후 `defer cancel()`을 반드시 호출하세요.",
		},
		"GOROUTINE_WG_ADD_IN_GO": {
			title:      "고루틴 내부에서 sync.WaitGroup.Add 호출",
			message:    "새로 띄운 고루틴 안에서 wg.Add를 호출하면 wg.Wait()와 데이터 레이스가 발생해 Wait()가 조기 반환될 수 있습니다.",
			suggestion: "`go func()` 전에 wg.Add(1)을 호출하거나 Go 1.25+ `wg.Go(func() { ... })`를 사용하세요.",
		},
		"MEMORY_TIME_AFTER_IN_LOOP": {
			title:      "루프 내부에서 time.After() 호출",
			message:    "루프 매 반복마다 time.After()가 새 타이머를 힙에 할당하며, 만료 전까지 GC되지 않아 메모리 누수처럼 쌓입니다.",
			suggestion: "루프 밖에서 time.NewTimer를 한 번 생성해 Reset으로 재사용하거나 time.NewTicker를 사용하세요.",
		},
		"MEMORY_DEFER_IN_LOOP": {
			title:      "루프 내부에서 defer 호출",
			message:    "루프 안의 defer는 각 반복이 아니라 감싸는 함수가 끝날 때까지 실행되지 않아 파일 디스크립터와 메모리를 오래 점유합니다.",
			suggestion: "루프 본문을 별도 헬퍼 함수로 분리하거나 각 반복 끝에서 직접 Close/해제하세요.",
		},
		"RESOURCE_UNCLOSED_TICKER": {
			title:      "time.Ticker 생성 후 Stop() 누락",
			message:    "Stop()을 호출하지 않은 time.Ticker는 런타임 타이머를 계속 활성 상태로 유지합니다.",
			suggestion: "`time.NewTicker(...)` 직후 `defer ticker.Stop()`을 호출하세요.",
		},
		"MEMORY_LOOP_STRING_CONCAT": {
			title:      "루프 내 문자열 누적(+=) 할당",
			message:    "루프에서 문자열 `+=`를 반복하면 O(N^2) 크기의 중간 문자열이 힙에 계속 할당됩니다.",
			suggestion: "루프 내에서는 `strings.Builder`(가능하면 `Grow` 호출)를 사용하세요.",
		},
		"MEMORY_LOOP_SLICE_APPEND_NO_CAP": {
			title:      "용량 사전 할당 없는 루프 내 슬라이스 append",
			message:    "초기 용량이 0인 슬라이스에 루프 안에서 append를 반복하면 백킹 배열 재할당과 복사가 여러 번 발생합니다.",
			suggestion: "크기를 알 수 있다면 `make([]T, 0, expectedLen)`으로 용량을 미리 할당하세요.",
		},
		"MEMORY_UNBOUNDED_READALL": {
			title:      "크기 제한 없는 io.ReadAll 호출 (OOM 위험)",
			message:    "크기 제한 없이 io.ReadAll로 스트림 전체를 메모리에 읽으면 대용량 요청 시 RAM을 고갈시켜 컨테이너 OOMKill(exit 137)을 유발할 수 있습니다.",
			suggestion: "`http.MaxBytesReader` 또는 `io.LimitReader(r, maxBytes)`로 읽기 크기를 제한하세요.",
		},
		"RESOURCE_UNCLOSED_HTTP_BODY": {
			title:      "HTTP 응답 Body Close() 누락",
			message:    "resp.Body.Close()를 호출하지 않으면 TCP 커넥션과 내부 읽기/쓰기 고루틴이 반환되지 않고 누수됩니다.",
			suggestion: "에러 확인 후 즉시 `defer resp.Body.Close()`를 호출하세요.",
		},
		"MEMORY_SUBSLICE_RETENTION": {
			title:      "대용량 버퍼의 부분 슬라이스(Sub-slice) 반환",
			message:    "ReadAll/ReadFile 등으로 읽은 큰 버퍼의 일부 슬라이스만 반환하면 전체 백킹 배열이 GC되지 않고 힙에 고정됩니다.",
			suggestion: "작은 조각만 필요하다면 `bytes.Clone(data[:n])`으로 복사해 반환하세요.",
		},
		"MEMORY_UNBOUNDED_MAP_GROWTH": {
			title:      "제거 정책 없는 전역/장기 Map 무한 증가",
			message:    "delete, clear, 크기 제한 없이 계속 쓰기만 발생하는 Map은 장기 실행 서버에서 서서히 메모리를 고갈시켜 OOM을 유발합니다.",
			suggestion: "LRU/TTL 만료 정책을 두거나 주기적인 delete/clear, 최대 항목 수 제한을 적용하세요.",
		},
		"OOM_MISSING_MEMLIMIT": {
			title:      "컨테이너 환경에서 GOMEMLIMIT 미설정",
			message:    "GOMEMLIMIT(또는 debug.SetMemoryLimit / automemlimit) 없이 기본 GOGC=100만 사용하면 힙이 컨테이너 메모리 한도를 넘어 OOMKill(exit 137)이 발생할 수 있습니다.",
			suggestion: "컨테이너 메모리 한도의 약 85~90%로 `GOMEMLIMIT` 환경변수를 설정하거나 `runtime/debug.SetMemoryLimit`을 적용하세요.",
		},
	},
	LangZH: {
		"GOROUTINE_UNBOUNDED_LOOP": {
			title:      "循环内无限制启动 Goroutine",
			message:    "在循环中启动 Goroutine 而未使用信号量、工作池或 errgroup.SetLimit，可能会耗尽内存与调度器资源。",
			suggestion: "使用带缓冲的信号量 Channel、固定工作池或 errgroup.Group.SetLimit 限制并发数。",
		},
		"GOROUTINE_NO_CANCEL": {
			title:      "Goroutine 缺少取消(Cancellation)信号",
			message:    "Goroutine 内部包含无限循环或阻塞的 Channel 操作，但未引用 context.Context 或 done/stop 信号，可能导致永久泄漏。",
			suggestion: "传入 context.Context(或 done 通道)并在 select 中监听 <-ctx.Done() 以便优雅退出。",
		},
		"GOROUTINE_MISSING_CANCEL": {
			title:      "未调用或丢弃 context cancel 函数",
			message:    "丢弃或从未调用 context.WithCancel/WithTimeout/WithDeadline 返回的 cancel 函数，会使计时器和子上下文资源持续泄漏到父上下文结束。",
			suggestion: "创建可取消上下文后立即调用 `defer cancel()`。",
		},
		"GOROUTINE_WG_ADD_IN_GO": {
			title:      "在 Goroutine 内部调用 sync.WaitGroup.Add",
			message:    "在子 Goroutine 内部调用 wg.Add 会与 wg.Wait() 产生竞态条件，导致 Wait() 提前返回。",
			suggestion: "在 `go func()` 之前调用 wg.Add(1)，或使用 Go 1.25+ 的 `wg.Go(func() { ... })`。",
		},
		"MEMORY_TIME_AFTER_IN_LOOP": {
			title:      "在循环内部调用 time.After()",
			message:    "每次循环迭代都会通过 time.After() 创建新的定时器，在触发前不会被 GC 回收，容易造成内存持续增长。",
			suggestion: "在循环外创建单个 time.NewTimer 并通过 Reset 复用，或改用 time.NewTicker。",
		},
		"MEMORY_DEFER_IN_LOOP": {
			title:      "在循环内部使用 defer",
			message:    "循环内的 defer 直到整个函数返回时才会执行，会长时间占用内存和文件句柄。",
			suggestion: "将单次迭代逻辑提取为独立辅助函数，或在每次迭代末尾显式释放资源。",
		},
		"RESOURCE_UNCLOSED_TICKER": {
			title:      "创建 time.Ticker 后未调用 Stop()",
			message:    "未调用 Stop() 的 time.Ticker 会使底层运行时定时器持续保持活跃。",
			suggestion: "在 `time.NewTicker(...)` 之后立即调用 `defer ticker.Stop()`。",
		},
		"MEMORY_LOOP_STRING_CONCAT": {
			title:      "循环内使用 += 拼接字符串",
			message:    "在循环中重复使用 `+=` 拼接字符串会在堆上产生 O(N^2) 级别的临时内存分配。",
			suggestion: "改用 `strings.Builder`(建议提前调用 `Grow`)。",
		},
		"MEMORY_LOOP_SLICE_APPEND_NO_CAP": {
			title:      "循环内 append 切片未预分配容量",
			message:    "对初始容量为 0 的切片在循环内反复 append，会导致底层数组多次扩容和内存拷贝。",
			suggestion: "在已知或可估算长度时使用 `make([]T, 0, expectedLen)` 预分配容量。",
		},
		"MEMORY_UNBOUNDED_READALL": {
			title:      "无大小限制的 io.ReadAll (OOM 风险)",
			message:    "直接使用 io.ReadAll 将完整流读入内存，在遇到大请求体时可能耗尽容器内存并触发 OOMKill (exit 137)。",
			suggestion: "使用 `http.MaxBytesReader` 或 `io.LimitReader(r, maxBytes)` 限制最大读取字节数。",
		},
		"RESOURCE_UNCLOSED_HTTP_BODY": {
			title:      "未关闭 HTTP 响应 Body",
			message:    "未调用 resp.Body.Close() 会导致底层 TCP 连接与读写 Goroutine 无法释放而泄漏。",
			suggestion: "检查错误后立即调用 `defer resp.Body.Close()`。",
		},
		"MEMORY_SUBSLICE_RETENTION": {
			title:      "返回大缓冲区的子切片(Sub-slice)导致内存驻留",
			message:    "直接返回 ReadAll/ReadFile 大切片的子切片会引用整个底层数组，使其无法被 GC 回收。",
			suggestion: "返回小段数据时请使用 `bytes.Clone(data[:n])` 拷贝后再返回。",
		},
		"MEMORY_UNBOUNDED_MAP_GROWTH": {
			title:      "缺少淘汰策略的全局/长生命周期 Map 无限增长",
			message:    "仅写入而没有任何 delete、clear 或容量上限的 Map 会导致服务内存缓慢增长直至 OOM。",
			suggestion: "引入 LRU/TTL 淘汰机制，或定期执行 delete/clear 并限制最大条目数。",
		},
		"OOM_MISSING_MEMLIMIT": {
			title:      "容器化服务未配置 GOMEMLIMIT",
			message:    "未配置 GOMEMLIMIT (或 debug.SetMemoryLimit / automemlimit) 时，默认的 GOGC=100 可能使堆内存突破容器限制并触发 OOMKill (exit 137)。",
			suggestion: "将 `GOMEMLIMIT` 设为容器内存上限的 85%~90%，或在代码中调用 `runtime/debug.SetMemoryLimit`。",
		},
	},
	LangJA: {
		"GOROUTINE_UNBOUNDED_LOOP": {
			title:      "ループ内での無制限な Goroutine 生成",
			message:    "セマフォ、ワーカープール、または errgroup.SetLimit なしでループ内に Goroutine を生成すると、メモリとスケジューラ資源が枯渇する恐れがあります。",
			suggestion: "バッファ付きセマフォチャネル、固定ワーカープール、または errgroup.Group.SetLimit で並列数を制限してください。",
		},
		"GOROUTINE_NO_CANCEL": {
			title:      "Goroutine にキャンセル信号がない",
			message:    "無限ループやブロッキングチャネル操作を含みますが、context.Context や done/stop チャネルを参照しておらず終了できなくなる可能性があります。",
			suggestion: "context.Context (または done チャネル) を渡し、select で <-ctx.Done() を監視して安全に終了させてください。",
		},
		"GOROUTINE_MISSING_CANCEL": {
			title:      "context の cancel 関数が未呼び出し・破棄",
			message:    "context.WithCancel/WithTimeout/WithDeadline の cancel 関数を呼び出さない、または破棄すると親コンテキスト終了までタイマーやリソースがリークします。",
			suggestion: "コンテキスト生成直後に必ず `defer cancel()` を呼び出してください。",
		},
		"GOROUTINE_WG_ADD_IN_GO": {
			title:      "Goroutine 内部での sync.WaitGroup.Add 呼び出し",
			message:    "生成した Goroutine 内で wg.Add を呼ぶと wg.Wait() と競合し、Wait() が早期に返るバグの原因になります。",
			suggestion: "`go func()` の前に wg.Add(1) を呼ぶか、Go 1.25+ の `wg.Go(func() { ... })` を使用してください。",
		},
		"MEMORY_TIME_AFTER_IN_LOOP": {
			title:      "ループ内での time.After() 呼び出し",
			message:    "ループの反復ごとに time.After() が新しいタイマーを割り当て、発火するまで GC されないためメモリリークを引き起こします。",
			suggestion: "ループ外で time.NewTimer を 1 つ作成して Reset で再利用するか、time.NewTicker を使用してください。",
		},
		"MEMORY_DEFER_IN_LOOP": {
			title:      "ループ内での defer 呼び出し",
			message:    "ループ内の defer は各反復の終わりではなく関数終了時まで実行されないため、ファイル記述子やメモリを長時間保持します。",
			suggestion: "1 反復分の処理をヘルパー関数に切り出すか、反復の最後に明示的に Close/解放してください。",
		},
		"RESOURCE_UNCLOSED_TICKER": {
			title:      "time.Ticker 作成後の Stop() 漏れ",
			message:    "Stop() されない time.Ticker はランタイムタイマーをアクティブなまま維持し続けます。",
			suggestion: "`time.NewTicker(...)` の直後に `defer ticker.Stop()` を呼び出してください。",
		},
		"MEMORY_LOOP_STRING_CONCAT": {
			title:      "ループ内での文字列連結 (+=)",
			message:    "ループ内で `+=` による文字列連結を繰り返すと、O(N^2) の中間文字列がヒープに割り当てられます。",
			suggestion: "`strings.Builder` (可能なら `Grow` を併用) に置き換えてください。",
		},
		"MEMORY_LOOP_SLICE_APPEND_NO_CAP": {
			title:      "事前容量確保なしのループ内スライス append",
			message:    "容量 0 のスライスにループ内で append を繰り返すと、バッキング配列の再確保とコピーが何度も発生します。",
			suggestion: "要素数が分かる場合は `make([]T, 0, expectedLen)` で事前に容量を確保してください。",
		},
		"MEMORY_UNBOUNDED_READALL": {
			title:      "サイズ上限なしの io.ReadAll (OOM リスク)",
			message:    "上限なしで io.ReadAll によりストリーム全体を読み込むと、巨大なペイロードで RAM を使い切り OOMKill (exit 137) を引き起こす可能性があります。",
			suggestion: "`http.MaxBytesReader` または `io.LimitReader(r, maxBytes)` で読み取り上限を設定してください。",
		},
		"RESOURCE_UNCLOSED_HTTP_BODY": {
			title:      "HTTP レスポンス Body の Close() 漏れ",
			message:    "resp.Body.Close() を呼ばないと TCP コネクションと読み書き用 Goroutine がリークします。",
			suggestion: "エラー確認後すぐに `defer resp.Body.Close()` を呼び出してください。",
		},
		"MEMORY_SUBSLICE_RETENTION": {
			title:      "巨大バッファのサブスライス返却によるメモリ保持",
			message:    "ReadAll/ReadFile で得た大きな配列の一部スライスをそのまま返すと、元のバッキング配列全体が GC されずヒープに残り続けます。",
			suggestion: "小さな部分だけ返す場合は `bytes.Clone(data[:n])` でコピーしてから返してください。",
		},
		"MEMORY_UNBOUNDED_MAP_GROWTH": {
			title:      "削除・上限なしのグローバル/長期 Map の無限増加",
			message:    "delete、clear、サイズ上限なしで書き込みだけが続く Map は、長時間稼働でメモリを食いつぶし OOM を招きます。",
			suggestion: "LRU/TTL などの破棄ポリシー、定期的な delete/clear、または件数上限を設けてください。",
		},
		"OOM_MISSING_MEMLIMIT": {
			title:      "コンテナ環境での GOMEMLIMIT 未設定",
			message:    "GOMEMLIMIT (または debug.SetMemoryLimit / automemlimit) が未設定のまま GOGC=100 で動作すると、ヒープがコンテナ上限を超えて OOMKill (exit 137) が発生する恐れがあります。",
			suggestion: "コンテナメモリ上限の 85〜90% に `GOMEMLIMIT` を設定するか、`runtime/debug.SetMemoryLimit` を導入してください。",
		},
	},
}
