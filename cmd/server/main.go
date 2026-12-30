package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/OM-PRAKASH-2301/url-shortener/internal/handler"
	"github.com/OM-PRAKASH-2301/url-shortener/internal/middleware"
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
	mux.HandleFunc("GET /{code}/stats", h.Stats)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	limiter := newLimiter()
	rootHandler := middleware.Middleware(limiter)(mux)
	srv := &http.Server{Addr: ":" + port, Handler: rootHandler}

	go func() {
		log.Printf("url-shortener listening on :%s (base URL: %s)", port, baseURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	log.Println("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown: %v", err)
	}

	if closer, ok := s.(interface{ Close() }); ok {
		closer.Close()
	}

	log.Println("shutdown completed")
}

func newLimiter() middleware.Limiter {
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		l, err := middleware.NewRedisLimiter(addr, 5, 10)
		if err != nil {
			log.Fatalf("rate limiter: %v", err)
		}
		log.Printf("rate limiter: Redis at %s (5 req/s, burst 10)", addr)
		return l
	}
	log.Println("rate limiter: in-memory (5 req/s, burst 10)")
	return middleware.NewMemoryLimiter(5, 10)
}

func newStore() store.Store {
	addr := os.Getenv("REDIS_ADDR")
	dsn := os.Getenv("POSTGRES_DSN")
	switch {
	case dsn != "" && addr != "":
		log.Println("storage: Postgres + Redis [cache-aside] + click buffer")
		cached := store.NewCachedStore(mustPostgres(dsn), mustRedis(addr))
		buffered, err := store.NewBufferedClickStore(cached, addr, bufferFlushInterval())
		if err != nil {
			log.Fatalf("storage: %v", err)
		}
		return buffered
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

func bufferFlushInterval() time.Duration {
	if v := os.Getenv("CLICK_FLUSH_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		log.Printf("invalid CLICK_FLUSH_INTERVAL %q, using 10s", v)
	}
	return 10 * time.Second
}
