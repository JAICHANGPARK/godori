package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Envelope wraps an API payload.
type Envelope struct {
	Payload any
}

// NewResponseEnvelope forces interface boxing and pointer-return heap escapes.
func NewResponseEnvelope(payload int) *Envelope {
	return &Envelope{Payload: payload}
}

// FormatItemsCSV concatenates strings in a loop and allocates a dynamic buffer.
func FormatItemsCSV(items []string) string {
	var csv string
	for _, it := range items {
		csv += it + ","
	}
	buf := make([]byte, len(csv)+4)
	copy(buf, csv)
	return strings.TrimSuffix(string(buf[:len(csv)]), ",")
}

// LoadConfigs intentionally uses defer inside a loop.
func LoadConfigs(paths []string) error {
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		_, _ = fmt.Fprintf(os.Stderr, "loaded %s\n", p)
	}
	return nil
}

// FetchWithLeakedTimeout discards the cancel function from context.WithTimeout.
func FetchWithLeakedTimeout(parent context.Context) context.Context {
	ctx, _ := context.WithTimeout(parent, 2*time.Second)
	return ctx
}

// DispatchAudits spawns an unbounded goroutine per event inside a loop.
func DispatchAudits(events []string) {
	for _, ev := range events {
		go func(e string) {
			_ = len(e)
		}(ev)
	}
}

// ReadUnboundedBody reads the entire HTTP request body without a size cap (OOM risk).
func ReadUnboundedBody(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

// FetchUnclosedStatus performs an HTTP GET without closing resp.Body.
func FetchUnclosedStatus(url string) (int, error) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

// ExtractHeaderPrefix returns a subslice that retains the entire backing array.
func ExtractHeaderPrefix(raw []byte) []byte {
	if len(raw) < 16 {
		return raw
	}
	return raw[:16]
}
