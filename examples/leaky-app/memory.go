package main

import (
	"fmt"
	"os"
	"strings"
)

// BadEvent intentionally orders bool/byte fields poorly to waste struct padding.
type BadEvent struct {
	Active    bool
	ID        int64
	Flag      bool
	Timestamp int64
	Code      byte
	Payload   []byte
	Retry     bool
}

// EscapeToAny forces boxing into an interface{}/any value.
func EscapeToAny(v int) any {
	return v
}

// EscapePointerReturn forces the local variable to escape to the heap.
func EscapePointerReturn(n int) *int {
	x := n * 2
	return &x
}

// EscapeClosure captures seed in a returned closure, forcing heap allocation.
func EscapeClosure(seed int) func() int {
	total := seed
	return func() int {
		total++
		return total
	}
}

// BuildReportSlow concatenates strings in a loop and allocates a dynamic buffer.
func BuildReportSlow(items []string) string {
	var out string
	for _, item := range items {
		out += item + "\n"
	}
	buf := make([]byte, len(out)+16)
	copy(buf, out)
	return strings.TrimSpace(string(buf[:len(out)]))
}

// ProcessWithLoopDefer intentionally places defer inside a loop.
func ProcessWithLoopDefer(paths []string) error {
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		_, _ = fmt.Fprintf(os.Stderr, "opened %s\n", p)
	}
	return nil
}

// CollectWithoutCap appends inside a loop without preallocating slice capacity.
func CollectWithoutCap(n int) []int {
	var out []int
	for i := range n {
		out = append(out, i*i)
	}
	return out
}
