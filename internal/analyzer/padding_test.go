package analyzer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/JAICHANGPARK/godori/internal/model"
)

func TestComputeOptimalStructLayoutZeroSizedEdgeCase(t *testing.T) {
	// Zero-sized field placed at end of a non-empty struct causes Go to pad 1 extra byte,
	// so placing it first should yield smaller size (8B instead of 16B).
	fields := []fieldMetric{
		{index: 0, name: "A", typ: "int64", size: 8, align: 8},
		{index: 1, name: "Z", typ: "struct{}", size: 0, align: 1},
	}
	optSize, order := computeOptimalStructLayout(fields)
	if optSize != 8 {
		t.Fatalf("expected optimal size 8, got %d", optSize)
	}
	if order[0].Name != "Z" {
		t.Fatalf("expected zero-sized field Z first, got %s", order[0].Name)
	}
}

func TestBuildMemoryBlocksAndCleanStructLayout(t *testing.T) {
	fields := []model.FieldLayout{
		{Name: "Flag", Type: "bool", Size: 1, Align: 1, Offset: 0},
		{Name: "ID", Type: "int64", Size: 8, Align: 8, Offset: 8},
		{Name: "Tail", Type: "byte", Size: 1, Align: 1, Offset: 16},
	}
	blocks := BuildMemoryBlocks(fields, 24)
	var total int64
	var padBytes int64
	for _, b := range blocks {
		total += b.Size
		if b.Kind == "padding" {
			padBytes += b.Size
		}
	}
	if total != 24 || padBytes != 14 {
		t.Fatalf("expected total=24 pad=14, got total=%d pad=%d (%+v)", total, padBytes, blocks)
	}

	cleanDir := filepath.Join("..", "..", "examples", "clean-service")
	rep, err := Scan(context.Background(), ScanOptions{TargetDir: cleanDir, Pattern: "./..."})
	if err != nil {
		t.Fatalf("Scan(clean-service) failed: %v", err)
	}
	if len(rep.PaddingIssues) != 0 {
		t.Fatalf("expected 0 padding issues in clean-service, got %+v", rep.PaddingIssues)
	}
	if len(rep.StructLayouts) == 0 {
		t.Fatal("expected StructLayouts to include AlignedEvent in clean-service")
	}
	if len(rep.StructLayouts[0].CurrentBlocks) == 0 {
		t.Fatalf("expected CurrentBlocks on %s", rep.StructLayouts[0].StructName)
	}
}

func TestAnalyzePaddingLeakyApp(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "leaky-app")
	report, err := Scan(context.Background(), ScanOptions{
		TargetDir: dir,
		Pattern:   "./...",
	})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	foundBadEvent := false
	for _, p := range report.PaddingIssues {
		if p.StructName == "BadEvent" {
			foundBadEvent = true
			if p.SavedBytes <= 0 || p.OptimalSize >= p.CurrentSize {
				t.Fatalf("expected positive savings for BadEvent, got %+v", p)
			}
			if len(p.CurrentBlocks) == 0 || len(p.OptimalBlocks) == 0 {
				t.Fatalf("expected CurrentBlocks and OptimalBlocks for BadEvent")
			}
		}
	}
	if !foundBadEvent {
		t.Fatalf("expected BadEvent in padding issues, got %+v", report.PaddingIssues)
	}
}
