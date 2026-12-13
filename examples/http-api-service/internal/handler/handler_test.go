package handler

import "testing"

func TestFormatItemsCSV(t *testing.T) {
	got := FormatItemsCSV([]string{"a", "b", "c"})
	if got != "a,b,c" {
		t.Fatalf("expected a,b,c, got %q", got)
	}
	env := NewResponseEnvelope(42)
	if env.Payload != 42 {
		t.Fatalf("unexpected envelope payload: %v", env.Payload)
	}
}

func BenchmarkFormatItemsCSV(b *testing.B) {
	items := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	for range b.N {
		_ = FormatItemsCSV(items)
	}
}
