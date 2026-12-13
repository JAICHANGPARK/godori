package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"

	"example.com/http-api-service/internal/cache"
	"example.com/http-api-service/internal/handler"
)

func main() {
	addr := flag.String("addr", "", "optional HTTP listen address (e.g. :8080)")
	flag.Parse()

	if *addr == "" {
		env := handler.NewResponseEnvelope(1)
		fmt.Printf("http-api-service ready (csv=%q, payload=%v)\n",
			handler.FormatItemsCSV([]string{"ok", "ready"}), env.Payload)
		return
	}

	store := cache.NewStore()
	store.StartCleaner()

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintln(w, "ok")
	})

	log.Printf("http-api-service listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
