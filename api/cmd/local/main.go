// Local, read-only viewer for an authorized developer session.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/adapter/iceberg"
	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/adapter/rest"
	"github.com/electronicpartnerio/infonet-cms-audit/api/internal/audit"
	"github.com/electronicpartnerio/infonet-cms-audit/web"
)

func main() {
	const addr = "127.0.0.1:8766"
	ctx := context.Background()
	src, err := iceberg.Open(ctx, os.Getenv("AUDIT_TABLE"), os.Getenv("AWS_REGION"), os.Getenv("AWS_PROFILE"))
	if err != nil {
		log.Fatal(err)
	}
	defer src.Close()
	var current atomic.Pointer[audit.Snapshot]
	refresh := func(prev string) (string, error) {
		c, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		snapshot, version, err := src.Refresh(c, prev)
		if err != nil {
			return prev, err
		}
		if snapshot != nil {
			current.Store(snapshot)
		}
		return version, nil
	}
	version, err := refresh("")
	if err != nil {
		log.Fatal(err)
	}
	handler, err := rest.New(func() rest.Reader { return current.Load() })
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			next, e := refresh(version)
			if e != nil {
				log.Print("Refresh failed. Serving last successful snapshot.")
				continue
			}
			version = next
		}
	}()
	mux := http.NewServeMux()
	mux.Handle("/v1/", handler)
	mux.Handle("/", http.FileServer(http.FS(web.Files)))
	server := http.Server{Addr: addr, ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr && r.Host != "localhost:8766" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})}
	log.Printf("Local audit viewer http://%s", addr)
	log.Fatal(server.ListenAndServe())
}
