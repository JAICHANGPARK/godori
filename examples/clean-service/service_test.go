package clean

import (
	"context"
	"testing"
	"time"
)

func TestCleanService(t *testing.T) {
	if got := BuildReportFast([]string{"alpha", "beta"}); got != "alpha\nbeta" {
		t.Fatalf("unexpected report: %q", got)
	}
	if nums := CollectPreallocated(4); len(nums) != 4 || nums[3] != 9 {
		t.Fatalf("unexpected nums: %v", nums)
	}
	if sum := ProcessBounded(context.Background(), []int{1, 2, 3, 4}, 2); sum != 10 {
		t.Fatalf("expected sum 10, got %d", sum)
	}

	ch := make(chan int, 2)
	ch <- 5
	ch <- 7
	close(ch)
	if got := PollWithReusableTimer(context.Background(), ch, 50*time.Millisecond); got != 12 {
		t.Fatalf("expected 12, got %d", got)
	}

	if ticks := RunPeriodicWithTicker(context.Background(), 5*time.Millisecond); ticks == 0 {
		t.Fatalf("expected at least 1 tick")
	}
}

func BenchmarkBuildReportFast(b *testing.B) {
	items := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	for range b.N {
		_ = BuildReportFast(items)
	}
}

func BenchmarkCollectPreallocated(b *testing.B) {
	for range b.N {
		_ = CollectPreallocated(200)
	}
}
