package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIncidentHandlers(t *testing.T) {
	store := NewLeakStore()
	var srv *httptest.Server
	srv = httptest.NewServer(NewServerMux(store, ""))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", resp.StatusCode)
	}

	postResp, err := http.Post(srv.URL+"/incident/readall", "application/octet-stream", bytes.NewReader([]byte("hello-oom")))
	if err != nil {
		t.Fatalf("POST /incident/readall failed: %v", err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /incident/readall, got %d", postResp.StatusCode)
	}

	raw := make([]byte, 4096)
	hdr := store.KeepHeader(raw)
	if len(hdr) != 32 || cap(hdr) < 4096 {
		t.Fatalf("expected retained backing array cap >= 4096, got len=%d cap=%d", len(hdr), cap(hdr))
	}

	cacheResp, err := http.Get(srv.URL + "/incident/cache-leak?mb=1")
	if err != nil {
		t.Fatalf("GET /incident/cache-leak failed: %v", err)
	}
	cacheResp.Body.Close()

	entries, headers := store.Stats()
	if entries != 1 || headers != 1 {
		t.Fatalf("expected entries=1 headers=1, got entries=%d headers=%d", entries, headers)
	}

	thrashResp, err := http.Get(srv.URL + "/incident/gc-thrash?rounds=4")
	if err != nil {
		t.Fatalf("GET /incident/gc-thrash failed: %v", err)
	}
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(thrashResp.Body)
	thrashResp.Body.Close()
	if !strings.Contains(buf.String(), "churned_bytes=") {
		t.Fatalf("unexpected /incident/gc-thrash response: %q", buf.String())
	}
}

var benchSink []byte

func BenchmarkSubsliceRetention(b *testing.B) {
	for range b.N {
		raw := make([]byte, 4096)
		raw[0] = 1
		hdr := ExtractHeader(raw)
		if len(hdr) != 32 {
			b.Fatalf("unexpected header len %d", len(hdr))
		}
		benchSink = hdr
	}
}
