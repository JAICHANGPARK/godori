package main

import (
	"context"
	"sync"
	"time"
)

// StartUnboundedWorkers spawns an unbounded goroutine per job without a limiter.
func StartUnboundedWorkers(jobs []int) {
	for _, job := range jobs {
		go func(j int) {
			_ = j * 2
		}(job)
	}
}

// StartOrphanWorker blocks forever on a channel without context or done signal.
func StartOrphanWorker(ch chan int) {
	go func() {
		for {
			val := <-ch
			_ = val
		}
	}()
}

// PollWithTimeAfter allocates a new timer on every loop iteration via time.After.
func PollWithTimeAfter(ctx context.Context, ch <-chan int) int {
	count := 0
	for {
		select {
		case <-ctx.Done():
			return count
		case <-ch:
			count++
		case <-time.After(250 * time.Millisecond):
			count++
		}
	}
}

// LeakCancelContext discards the cancel function returned by context.WithCancel.
func LeakCancelContext(parent context.Context) context.Context {
	ctx, _ := context.WithCancel(parent)
	return ctx
}

// UnclosedTicker creates a ticker without calling Stop().
func UnclosedTicker(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	select {
	case <-ctx.Done():
		return
	case <-ticker.C:
		return
	}
}

// WrongWaitGroupAdd calls wg.Add(1) inside the spawned goroutine instead of before it.
func WrongWaitGroupAdd(items []int) {
	var wg sync.WaitGroup
	for _, item := range items {
		go func(v int) {
			wg.Add(1)
			defer wg.Done()
			_ = v
		}(item)
	}
	wg.Wait()
}
