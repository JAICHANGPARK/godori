package pipeline

import "fmt"

// Record intentionally orders fields poorly to cause struct padding waste.
type Record struct {
	Valid     bool
	Sequence  int64
	Tag       byte
	Timestamp int64
	Source    string
	Done      bool
}

// MetricSample also wastes padding bytes.
type MetricSample struct {
	Enabled bool
	Value   float64
	Unit    byte
	Count   int64
	OK      bool
}

// TransformStage captures prefix in a returned closure and returns a heap-allocated *Record.
func TransformStage(prefix string) func(int) *Record {
	return func(seq int) *Record {
		return &Record{
			Valid:    true,
			Sequence: int64(seq),
			Source:   fmt.Sprintf("%s-%d", prefix, seq),
		}
	}
}

// EncodeAny boxes ints into []any and appends inside a loop without preallocated capacity.
func EncodeAny(values []int) []any {
	var out []any
	for _, v := range values {
		out = append(out, v)
	}
	return out
}

// FanOutProcess spawns an unbounded goroutine per batch inside a loop.
func FanOutProcess(batches [][]int) {
	for _, batch := range batches {
		go func(b []int) {
			_ = len(b)
		}(batch)
	}
}

// StartConsumer spawns an orphan goroutine blocking on <-ch without cancellation.
func StartConsumer(ch <-chan *Record) {
	go func() {
		for {
			rec := <-ch
			_ = rec
		}
	}()
}
