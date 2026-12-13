package format

import (
	"fmt"
	"strings"

	"github.com/JAICHANGPARK/godori/internal/model"
)

// RenderStructMemoryGrid renders an 8-byte word-aligned visual diagram of struct
// field and padding blocks.
func RenderStructMemoryGrid(blocks []model.MemoryBlock, totalSize int64, wordSize int64) string {
	if len(blocks) == 0 || totalSize <= 0 {
		return ""
	}
	if wordSize <= 0 {
		wordSize = 8
	}

	// Build a byte-level map of tags and assign F0, F1, ... to fields.
	tags := make([]string, totalSize)
	for i := range tags {
		tags[i] = ".."
	}
	fieldIdx := 0
	for _, b := range blocks {
		tag := ".."
		if b.Kind == "field" {
			tag = fmt.Sprintf("F%d", fieldIdx)
			if len(tag) > 2 {
				tag = "F+"
			}
			fieldIdx++
		}
		end := min(totalSize, b.Offset+b.Size)
		for off := max(int64(0), b.Offset); off < end; off++ {
			tags[off] = tag
		}
	}

	totalRows := (totalSize + wordSize - 1) / wordSize
	var out strings.Builder

	renderRow := func(row int64) {
		rowStart := row * wordSize
		rowEnd := min(totalSize, rowStart+wordSize)
		out.WriteString(fmt.Sprintf("  0x%02x | ", rowStart))
		for off := rowStart; off < rowStart+wordSize; off++ {
			if off < rowEnd {
				out.WriteString("[" + tags[off] + "]")
			} else {
				out.WriteString("    ")
			}
		}
		out.WriteString(" | " + summarizeRowBlocks(blocks, rowStart, rowEnd) + "\n")
	}

	if totalRows <= 16 {
		for r := range totalRows {
			renderRow(r)
		}
	} else {
		for r := range int64(12) {
			renderRow(r)
		}
		out.WriteString(fmt.Sprintf("  ... (%d more %dB words) ...\n", totalRows-14, wordSize))
		for r := totalRows - 2; r < totalRows; r++ {
			renderRow(r)
		}
	}

	return out.String()
}

func summarizeRowBlocks(blocks []model.MemoryBlock, rowStart, rowEnd int64) string {
	var parts []string
	for _, b := range blocks {
		bStart := b.Offset
		bEnd := b.Offset + b.Size
		if bEnd <= rowStart || bStart >= rowEnd {
			continue
		}
		overlap := min(rowEnd, bEnd) - max(rowStart, bStart)
		if b.Kind == "padding" {
			parts = append(parts, fmt.Sprintf("%dB pad", overlap))
		} else {
			parts = append(parts, fmt.Sprintf("%s(%dB)", b.Label, overlap))
		}
	}
	return strings.Join(parts, " + ")
}

// RenderSizeClassBars renders proportional horizontal bars for Go heap object size-class buckets.
func RenderSizeClassBars(buckets []model.SizeClassBucket, barWidth int) string {
	if len(buckets) == 0 {
		return ""
	}
	if barWidth <= 0 {
		barWidth = 24
	}
	var out strings.Builder
	for _, b := range buckets {
		filled := int((b.SharePercent * float64(barWidth)) / 100.0)
		if b.Bytes > 0 && filled == 0 {
			filled = 1
		}
		filled = min(barWidth, filled)
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		out.WriteString(fmt.Sprintf("  %-20s %s %5.1f%%  %-9s (%d objs)\n",
			b.Class, bar, b.SharePercent, HumanBytes(b.Bytes), b.Objects))
	}
	return out.String()
}

// RenderRuntimeArenaBar renders a segmented runtime memory arena bar and MemStats summary.
func RenderRuntimeArenaBar(m *model.RuntimeMemBlocks, barWidth int) string {
	if m == nil {
		return ""
	}
	if barWidth <= 0 {
		barWidth = 36
	}
	var out strings.Builder
	if m.HeapSys > 0 {
		allocCells := int((m.HeapAlloc * uint64(barWidth)) / m.HeapSys)
		inuseCells := int((m.HeapInuse * uint64(barWidth)) / m.HeapSys)
		if m.HeapAlloc > 0 && allocCells == 0 {
			allocCells = 1
		}
		spanCells := max(0, inuseCells-allocCells)
		idleCells := max(0, barWidth-allocCells-spanCells)
		bar := strings.Repeat("█", allocCells) + strings.Repeat("▓", spanCells) + strings.Repeat("░", idleCells)
		out.WriteString(fmt.Sprintf("  HeapSys [%s] %s\n", bar, HumanBytes(int64(m.HeapSys))))
		out.WriteString("  Legend: █ HeapAlloc  ▓ SpanOverhead  ░ HeapIdle\n")
	}
	out.WriteString(fmt.Sprintf("  HeapAlloc: %-9s | HeapInuse: %-9s | HeapIdle: %-9s | Released: %s\n",
		HumanBytes(int64(m.HeapAlloc)),
		HumanBytes(int64(m.HeapInuse)),
		HumanBytes(int64(m.HeapIdle)),
		HumanBytes(int64(m.HeapReleased)),
	))
	out.WriteString(fmt.Sprintf("  StackInuse: %-8s | MSpan: %-12s | MCache: %-11s | NextGC: %-9s | NumGC: %d\n",
		HumanBytes(int64(m.StackInuse)),
		HumanBytes(int64(m.MSpanInuse)),
		HumanBytes(int64(m.MCacheInuse)),
		HumanBytes(int64(m.NextGC)),
		m.NumGC,
	))
	if m.Sys > 0 || m.GCCPUFraction > 0 || m.MemoryLimit > 0 {
		limitStr := "unset"
		if m.MemoryLimit > 0 {
			limitStr = HumanBytes(m.MemoryLimit)
		}
		out.WriteString(fmt.Sprintf("  Sys: %-15s | GC CPU: %-11s | MemLimit: %s\n",
			HumanBytes(int64(m.Sys)),
			fmt.Sprintf("%.2f%%", m.GCCPUFraction*100),
			limitStr,
		))
	}
	return out.String()
}
