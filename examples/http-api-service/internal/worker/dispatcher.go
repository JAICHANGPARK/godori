package worker

import (
	"context"
	"sync"
	"time"
)

// RunPollingLoop allocates a new timer on every select iteration via time.After.
func RunPollingLoop(ctx context.Context, jobs <-chan int) int {
	processed := 0
	for {
		select {
		case <-ctx.Done():
			return processed
		case <-jobs:
			processed++
		case <-time.After(100 * time.Millisecond):
			processed++
		}
	}
}

// ProcessBatchRacy spawns unbounded goroutines and calls wg.Add inside the goroutine.
func ProcessBatchRacy(ids []int) {
	var wg sync.WaitGroup
	for _, id := range ids {
		go func(v int) {
			wg.Add(1)
			defer wg.Done()
			_ = v * 2
		}(id)
	}
	wg.Wait()
}
