package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"sync"
	"time"
)

// IncidentRecord intentionally orders fields poorly to waste struct padding bytes.
type IncidentRecord struct {
	Active    bool
	ID        int64
	Kind      byte
	Timestamp int64
	Retained  []byte
	Leaked    bool
}

// LeakStore retains cache entries and subslices without eviction or size bounds.
type LeakStore struct {
	mu         sync.Mutex
	items      map[string][]byte
	entryCount int
	headers    [][]byte
}

// NewLeakStore initializes an empty LeakStore.
func NewLeakStore() *LeakStore {
	return &LeakStore{
		items: make(map[string][]byte),
	}
}

// Put writes payload into the map without eviction, delete, clear, or len() cap.
func (s *LeakStore) Put(key string, payload []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[key] = payload
	s.entryCount++
}

// KeepHeader retains a 32-byte subslice that pins the full multi-MB backing array.
func (s *LeakStore) KeepHeader(raw []byte) []byte {
	hdr := ExtractHeader(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, hdr)
	return hdr
}

// Stats returns the current number of retained map entries and header subslices.
func (s *LeakStore) Stats() (entries int, headers int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entryCount, len(s.headers)
}

// ExtractHeader returns a subslice without cloning, pinning the entire backing array.
func ExtractHeader(raw []byte) []byte {
	if len(raw) < 32 {
		return raw
	}
	return raw[:32]
}

// ReadAllBody reads the entire HTTP request body without io.LimitReader or http.MaxBytesReader.
func ReadAllBody(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

// FetchUpstreamUnclosed performs an HTTP GET and forgets to close resp.Body.
func FetchUpstreamUnclosed(client *http.Client, url string) (int, error) {
	resp, err := client.Get(url)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

// SpawnLeakedGoroutines spawns n goroutines in an unbounded loop, each blocked
// forever on an unreachable local channel (detected by Go 1.27 goroutineleak).
func SpawnLeakedGoroutines(n int) {
	for range n {
		ch := make(chan struct{})
		go func() {
			<-ch
		}()
	}
}

// StartLeakedTimeout assigns cancel from context.WithTimeout without calling it.
func StartLeakedTimeout(parent context.Context) context.Context {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	_ = cancel
	return ctx
}

// RunGCThrash allocates transient slices in a loop to drive GC CPU pressure.
func RunGCThrash(rounds, chunkKB int) int {
	if rounds <= 0 {
		rounds = 100
	}
	if chunkKB <= 0 {
		chunkKB = 256
	}
	total := 0
	for i := range rounds {
		buf := make([]byte, chunkKB*1024)
		buf[0] = byte(i)
		total += len(buf)
		runtime.KeepAlive(buf)
	}
	return total
}

var incidentBufPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

// DecompressUntrusted copies from a gzip reader without io.LimitReader (CWE-409 decompression bomb).
func DecompressUntrusted(r io.Reader, dst io.Writer) (int64, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	return io.Copy(dst, zr)
}

// QueryUsersUnclosed leaves *sql.Rows unclosed, leaking DB connections and cursor memory (CWE-400).
func QueryUsersUnclosed(ctx context.Context, db *sql.DB) (int, error) {
	rows, err := db.QueryContext(ctx, "SELECT id FROM users")
	if err != nil {
		return 0, err
	}
	count := 0
	for rows.Next() {
		count++
	}
	return count, rows.Err()
}

// PutOversizedPoolBuf returns a *bytes.Buffer to sync.Pool without checking Cap() (Go #23199).
func PutOversizedPoolBuf(payload []byte) int {
	buf := incidentBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	buf.Write(payload)
	n := buf.Len()
	buf.Reset()
	incidentBufPool.Put(buf)
	return n
}

// CompileUserRegex compiles an unbounded dynamic pattern on every call (CVE-2022-24921).
func CompileUserRegex(pattern, input string) (bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(input), nil
}
