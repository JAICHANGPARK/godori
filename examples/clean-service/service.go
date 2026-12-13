package clean

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// AlignedEvent orders fields from largest alignment/size to smallest so zero padding is wasted.
type AlignedEvent struct {
	ID        int64
	Timestamp int64
	Payload   []byte
	Active    bool
	Flag      bool
	Code      byte
	Retry     bool
}

// BuildReportFast uses strings.Builder with preallocated capacity.
func BuildReportFast(items []string) string {
	var b strings.Builder
	total := 0
	for _, it := range items {
		total += len(it) + 1
	}
	b.Grow(total)
	for i, it := range items {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(it)
	}
	return b.String()
}

// CollectPreallocated preallocates slice capacity before appending in a loop.
func CollectPreallocated(n int) []int {
	out := make([]int, 0, n)
	for i := range n {
		out = append(out, i*i)
	}
	return out
}

// ProcessBounded bounds concurrency with a semaphore channel and sync.WaitGroup.
func ProcessBounded(ctx context.Context, jobs []int, maxWorkers int) int64 {
	if maxWorkers <= 0 {
		maxWorkers = 1
	}
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	var sum atomic.Int64

	for _, job := range jobs {
		select {
		case <-ctx.Done():
			break
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			select {
			case <-ctx.Done():
				return
			default:
				sum.Add(int64(job))
			}
		}()
	}
	wg.Wait()
	return sum.Load()
}

// PollWithReusableTimer reuses a single time.Timer instead of calling time.After in a loop.
func PollWithReusableTimer(ctx context.Context, ch <-chan int, timeout time.Duration) int {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	count := 0
	for {
		select {
		case <-ctx.Done():
			return count
		case v, ok := <-ch:
			if !ok {
				return count
			}
			count += v
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(timeout)
		case <-timer.C:
			return count
		}
	}
}

// RunPeriodicWithTicker creates a cancellable child context and stops its ticker cleanly.
func RunPeriodicWithTicker(ctx context.Context, interval time.Duration) int {
	runCtx, cancel := context.WithTimeout(ctx, interval*3)
	defer cancel()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	ticks := 0
	for {
		select {
		case <-runCtx.Done():
			return ticks
		case <-ticker.C:
			ticks++
		}
	}
}

// OpenAndCloseSafely delegates per-file defer to a helper function rather than deferring in a loop.
func OpenAndCloseSafely(paths []string) int {
	opened := 0
	for _, p := range paths {
		if processOneFile(p) {
			opened++
		}
	}
	return opened
}

func processOneFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return true
}
