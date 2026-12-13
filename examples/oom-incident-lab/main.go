package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func main() {
	addr := flag.String("addr", "", "HTTP listen address (e.g. :6060)")
	scenario := flag.String("scenario", "", "optional continuous background scenario: heap, goroutine, subslice, all")
	flag.Parse()

	store := NewLeakStore()
	if *addr == "" {
		rec := IncidentRecord{Active: true, ID: 1, Kind: 'O', Timestamp: time.Now().Unix(), Leaked: true}
		hdr := ExtractHeader(make([]byte, 64))
		fmt.Printf("oom-incident-lab ready (record=%d, header=%dB). Pass --addr :6060 to run live incident server.\n",
			rec.ID, len(hdr))
		return
	}

	upstreamURL := "http://127.0.0.1" + *addr + "/upstream-ok"
	if strings.Contains(*addr, ":") && !strings.HasPrefix(*addr, ":") {
		upstreamURL = "http://" + *addr + "/upstream-ok"
	}

	if *scenario != "" {
		startBackgroundScenario(store, *scenario)
	}

	mux := NewServerMux(store, upstreamURL)
	log.Printf("oom-incident-lab listening on %s (pprof: /debug/pprof/, scenario=%q)", *addr, cmp.Or(*scenario, "manual"))
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// NewServerMux builds the HTTP mux with incident triggers and /debug/pprof/ handlers.
func NewServerMux(store *LeakStore, upstreamURL string) *http.ServeMux {
	mux := http.NewServeMux()
	// Expose net/http/pprof on the custom mux as well as DefaultServeMux.
	mux.Handle("/debug/pprof/", http.DefaultServeMux)
	client := &http.Client{Timeout: 3 * time.Second}

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		entries, headers := store.Stats()
		_, _ = fmt.Fprintf(w, "ok goroutines=%d heap_inuse=%d entries=%d headers=%d\n",
			runtime.NumGoroutine(), ms.HeapInuse, entries, headers)
	})

	mux.HandleFunc("/upstream-ok", func(w http.ResponseWriter, r *http.Request) {
		payload := make([]byte, 16*1024)
		_, _ = w.Write(payload)
	})

	mux.HandleFunc("/incident/readall", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		data, err := ReadAllBody(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprintf(w, "read=%d\n", len(data))
	})

	mux.HandleFunc("/incident/cache-leak", func(w http.ResponseWriter, r *http.Request) {
		mb := parsePositiveInt(r.URL.Query().Get("mb"), 1)
		buf := make([]byte, mb*1024*1024)
		buf[0] = 1
		key := fmt.Sprintf("k-%d", time.Now().UnixNano())
		store.Put(key, buf)
		entries, _ := store.Stats()
		_, _ = fmt.Fprintf(w, "leaked_mb=%d total_entries=%d\n", mb, entries)
	})

	mux.HandleFunc("/incident/subslice", func(w http.ResponseWriter, r *http.Request) {
		mb := parsePositiveInt(r.URL.Query().Get("mb"), 2)
		raw := make([]byte, mb*1024*1024)
		raw[0] = 0xAA
		hdr := store.KeepHeader(raw)
		_, headers := store.Stats()
		_, _ = fmt.Fprintf(w, "kept_bytes=%d pinned_cap=%d total_headers=%d\n", len(hdr), cap(hdr), headers)
	})

	mux.HandleFunc("/incident/goroutine-leak", func(w http.ResponseWriter, r *http.Request) {
		n := parsePositiveInt(r.URL.Query().Get("n"), 10)
		SpawnLeakedGoroutines(n)
		_, _ = fmt.Fprintf(w, "spawned_leaked=%d total_goroutines=%d\n", n, runtime.NumGoroutine())
	})

	mux.HandleFunc("/incident/http-leak", func(w http.ResponseWriter, r *http.Request) {
		_ = StartLeakedTimeout(context.Background())
		status, err := FetchUpstreamUnclosed(client, upstreamURL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		_, _ = fmt.Fprintf(w, "upstream_status=%d (body left unclosed)\n", status)
	})

	mux.HandleFunc("/incident/gc-thrash", func(w http.ResponseWriter, r *http.Request) {
		rounds := parsePositiveInt(r.URL.Query().Get("rounds"), 200)
		bytesChurned := RunGCThrash(rounds, 256)
		_, _ = fmt.Fprintf(w, "churned_bytes=%d\n", bytesChurned)
	})

	return mux
}

func startBackgroundScenario(store *LeakStore, scenario string) {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		seq := 0
		for range ticker.C {
			seq++
			switch scenario {
			case "heap":
				buf := make([]byte, 1024*1024)
				buf[0] = byte(seq)
				store.Put(fmt.Sprintf("bg-%d", seq), buf)
			case "subslice":
				raw := make([]byte, 2*1024*1024)
				store.KeepHeader(raw)
			case "goroutine":
				SpawnLeakedGoroutines(5)
			case "all":
				buf := make([]byte, 512*1024)
				buf[0] = byte(seq)
				store.Put(fmt.Sprintf("bg-%d", seq), buf)
				SpawnLeakedGoroutines(2)
				_ = RunGCThrash(20, 128)
			}
		}
	}()
}

func parsePositiveInt(raw string, def int) int {
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return def
	}
	return v
}
