package pipeline

import "testing"

func TestPipeline(t *testing.T) {
	stage := TransformStage("node")
	rec := stage(7)
	if rec.Sequence != 7 || rec.Source != "node-7" {
		t.Fatalf("unexpected record: %+v", rec)
	}
	encoded := EncodeAny([]int{1, 2, 3})
	if len(encoded) != 3 || encoded[1] != 2 {
		t.Fatalf("unexpected encoded slice: %v", encoded)
	}
}

func BenchmarkTransformStage(b *testing.B) {
	stage := TransformStage("bench")
	for range b.N {
		_ = stage(1)
	}
}

func BenchmarkEncodeAny(b *testing.B) {
	vals := []int{1, 2, 3, 4, 5, 6, 7, 8}
	for range b.N {
		_ = EncodeAny(vals)
	}
}
