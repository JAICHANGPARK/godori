package main

import "testing"

func TestBasic(t *testing.T) {
	got := BuildReportSlow([]string{"alpha", "beta"})
	if got != "alpha\nbeta" {
		t.Fatalf("unexpected report: %q", got)
	}
	nums := CollectWithoutCap(4)
	if len(nums) != 4 || nums[3] != 9 {
		t.Fatalf("unexpected nums: %v", nums)
	}
}

func BenchmarkBuildReportSlow(b *testing.B) {
	items := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	for range b.N {
		_ = BuildReportSlow(items)
	}
}

func BenchmarkCollectWithoutCap(b *testing.B) {
	for range b.N {
		_ = CollectWithoutCap(200)
	}
}
