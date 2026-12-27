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
	dsn := os.Getenv("POSTGRES_DSN")
	switch {
	case dsn != "" && addr != "":
		log.Println("storage: Postgres (truth) + Redis (cache) [cache-aside]")
		return store.NewCachedStore(mustPostgres(dsn), mustRedis(addr))
	case dsn != "":
		log.Println("storage: Postgres")
		return mustPostgres(dsn)
	case addr != "":
		log.Printf("storage: Redis at %s", addr)
		return mustRedis(addr)
	default:
		log.Println("storage in memory")
		return store.NewMemoryStore()
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func mustPostgres(dsn string) store.Store {
	s, err := store.NewPostgresStore(dsn)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	return s
}

func mustRedis(addr string) store.Store {
	s, err := store.NewRedisStore(addr)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	return s
}
