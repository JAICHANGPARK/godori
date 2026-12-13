package analyzer

import (
	"context"
	"path/filepath"
	"testing"
)

func TestParseEscapeOutput(t *testing.T) {
	sample := `# example.com/leaky-app
./memory.go:18:9: v escapes to heap:
./memory.go:18:9:   flow: ~r0 = &v:
./memory.go:18:9:     from ~r0 (return) at ./memory.go:18:2
./memory.go:23:2: moved to heap: x
./memory.go:29:9: func literal escapes to heap:
./memory.go:41:13: make([]byte, len(out)+16) escapes to heap:
`
	items := ParseEscapeOutput(sample, "/repo", nil)
	if len(items) != 4 {
		t.Fatalf("expected 4 escape items, got %d", len(items))
	}
	if items[0].Category != "pointer-return" && items[0].Category != "interface-boxing" {
		t.Fatalf("unexpected category for item 0: %s", items[0].Category)
	}
	if items[1].Category != "moved-to-heap" {
		t.Fatalf("expected moved-to-heap, got %s", items[1].Category)
	}
	if items[2].Category != "closure-capture" {
		t.Fatalf("expected closure-capture, got %s", items[2].Category)
	}
	if items[3].Category != "dynamic-size" {
		t.Fatalf("expected dynamic-size, got %s", items[3].Category)
	}
}

func TestParseEscapeOutputDeduplication(t *testing.T) {
	// Go 1.27 -gcflags="-m=2" emits both a brief line and a detailed "in fn:" line
	// for the same (file, line, col, expr). They should collapse into a single item.
	sample := `# example.com/app
./main.go:30:61: ~r0 escapes to heap in main:
./main.go:30:61:   flow: {storage for ... argument} = &~r0:
./main.go:30:61:     from ... argument (interface-converted) at ./main.go:30:13
./main.go:30:61: ~r0 escapes to heap
`
	items := ParseEscapeOutput(sample, "/repo", nil)
	if len(items) != 1 {
		t.Fatalf("expected 1 deduplicated escape item, got %d: %+v", len(items), items)
	}
	if items[0].Category != "interface-boxing" {
		t.Fatalf("expected interface-boxing from merged flow details, got %s", items[0].Category)
	}
	if len(items[0].Details) != 2 {
		t.Fatalf("expected 2 merged details, got %d", len(items[0].Details))
	}
}

func TestAnalyzeEscapesLeakyApp(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "leaky-app")
	items, errs := AnalyzeEscapes(context.Background(), dir, "./...", NewSnippetReader())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(items) == 0 {
		t.Fatal("expected escape items in examples/leaky-app, got 0")
	}

	cats := make(map[string]int)
	for _, it := range items {
		cats[it.Category]++
	}
	if cats["pointer-return"] == 0 {
		t.Errorf("expected pointer-return escape in leaky-app, got %v", cats)
	}
	if cats["closure-capture"] == 0 {
		t.Errorf("expected closure-capture escape in leaky-app, got %v", cats)
	}
	if cats["interface-boxing"] == 0 {
		t.Errorf("expected interface-boxing escape in leaky-app, got %v", cats)
	}
}
