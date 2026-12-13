package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"runtime"
	"time"
)

func spawnLeakedGoroutine() {
	// Unreachable local channel: Go 1.27's goroutineleak profile can detect this.
	ch := make(chan struct{})
	go func() {
		<-ch
	}()
}

func main() {
	serveAddr := flag.String("serve", "", "optional pprof HTTP listen address (e.g. :6060)")
	flag.Parse()

	if *serveAddr == "" {
		ev := BadEvent{Active: true, ID: 42, Flag: true, Timestamp: 100, Code: 'A', Retry: true}
		_ = EscapeToAny(int(ev.Code))
		_ = EscapePointerReturn(10)
		fn := EscapeClosure(1)
		fmt.Printf("leaky-app ready (closure=%d, report=%q)\n", fn(), BuildReportSlow([]string{"ok"}))
		return
	}

	// Spawn a few intentional leaked goroutines and keep a bounded heap growth sample.
	for range 3 {
		spawnLeakedGoroutine()
	}

	go func() {
		var retained [][]byte
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			if len(retained) < 32 {
				retained = append(retained, make([]byte, 64*1024))
			}
			runtime.KeepAlive(retained)
		}
	}()

	log.Printf("leaky-app pprof server listening on http://%s/debug/pprof/", *serveAddr)
	log.Fatal(http.ListenAndServe(*serveAddr, nil))
}
