package main

import (
	"log"
	"net/http"
	"os"

	"github.com/OM-PRAKASH-2301/url-shortener/internal/handler"
	"github.com/OM-PRAKASH-2301/url-shortener/internal/store"
)

func main() {
	port := getEnv("PORT", "8080")
	baseURL := getEnv("BASE_URL", "http://localhost:"+port)

	s := newStore()
	h := handler.New(s, baseURL)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /shorten", h.Shorten)
	mux.HandleFunc("GET /{code}", h.Redirect)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	log.Printf("url-shortener listening on :%s (base URL: %s)", port, baseURL)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

func newStore() store.Store {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		log.Println("storage: in-memory")
		return store.NewMemoryStore()
	}
	rs, err := store.NewRedisStore(addr)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	log.Printf("storage: Redis at %s", addr)
	return rs
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
