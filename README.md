# url-shortener

A scalable URL shortener written in Go — turns long URLs into short, shareable links and redirects visitors back to the original. Built incrementally as a portfolio project to demonstrate clean Go backend architecture, caching, persistence, and production concerns.

> **Status:** Redis caching, PostgreSQL persistence, per-IP rate limiting, and click analytics are implemented. Docker and CI are next on the roadmap below.

## Features

- `POST /shorten` — shorten a URL and get back a short link
- `GET /{code}` — redirect to the original URL
- `GET /{code}/stats` — click count and metadata for a short link
- Collision-free short codes via base62 encoding of unique IDs
- URL validation and clean JSON error responses
- **Swappable storage** behind a `Store` interface: in-memory, Redis, PostgreSQL, or a two-tier cache-aside (Postgres truth + Redis cache)
- **Per-IP rate limiting** (token bucket) with an in-memory *or* distributed Redis backend — selected by env, no handler changes
- Standard-library `net/http` with Go 1.22+ routing; `pgx` and `go-redis` as the only runtime dependencies

## Architecture

The HTTP layer depends on a `Store` interface, not a concrete backend, so storage
can evolve (memory → Redis → SQL → cache-aside) without touching the handlers.
The rate limiter follows the same pattern behind a `Limiter` interface.

```
cmd/server/          # entry point: wiring, routing, env-based backend selection
internal/
  handler/           # HTTP handlers (shorten, redirect, stats, health)
  shortener/         # base62 code generation (+ tests)
  store/
    store.go         # Store interface + in-memory implementation
    redis.go         # Redis backend (go-redis/v9)
    postgres.go      # PostgreSQL backend (pgx/v5 + pgxpool)
    cached.go        # cache-aside wrapper (Postgres truth + Redis cache)
  middleware/
    ratelimit.go     # Limiter interface + in-memory token bucket + middleware
    redis_ratelimit.go  # distributed Redis limiter (atomic Lua token bucket)
```

**Request flow:**

```
POST /shorten       →  rate limit  →  validate URL  →  NextID()  →  base62 encode  →  Save(code, url)  →  { short_url }
GET  /{code}        →  rate limit  →  Resolve(code) →  302 redirect to original URL  (404 if unknown)
                                     └─ IncrementClicks(code) fired async (fire-and-forget, off the redirect path)
GET  /{code}/stats  →  rate limit  →  Stats(code)   →  { code, long_url, clicks, created_at }  (404 if unknown)
```

**Storage selection** (resolved at startup in `newStore()`):

| `POSTGRES_DSN` | `REDIS_ADDR` | Backend used                          |
|----------------|--------------|---------------------------------------|
| set            | set          | Cache-aside (Postgres truth + Redis)  |
| set            | —            | PostgreSQL                            |
| —              | set          | Redis                                 |
| —              | —            | In-memory                             |

## Rate limiting

Every request passes through a token-bucket limiter keyed by client IP
(default **5 req/s, burst 10**).

- **In-memory limiter** (`MemoryLimiter`) — lazy refill, mutex-guarded; correct for a single instance.
- **Distributed limiter** (`RedisLimiter`) — a Lua script runs read → refill → spend → store **atomically** inside Redis, so multiple instances share one bucket per IP with no cross-instance race. Selected automatically when `REDIS_ADDR` is set.
- **Fails open:** if Redis is unreachable, requests are allowed rather than blocked (availability over strictness).

On limit breach the server responds `429 Too Many Requests`.

## Click analytics

Every redirect records a click. The counter is incremented in a fire-and-forget
goroutine *after* the 302 is written, so analytics never add latency to — or fail —
the redirect itself. The write uses its own background context rather than the
request context, so it survives the request completing.

`GET /{code}/stats` returns the current count and metadata:

```json
{ "code": "1", "long_url": "https://example.com", "clicks": 42, "created_at": "2026-12-30T10:00:00Z" }
```

Clicks and `created_at` are read from the source of truth (PostgreSQL when
configured); in the two-tier setup the Redis cache holds URL mappings only.
In pure in-memory or Redis-only modes, `created_at` is omitted (`omitzero`).

## Running locally

Requires Go 1.22+.

```bash
# In-memory (no dependencies)
go run ./cmd/server

# Redis-backed store + distributed rate limiter
REDIS_ADDR="localhost:6379" go run ./cmd/server

# Two-tier: Postgres (truth) + Redis (cache) + distributed limiter
POSTGRES_DSN="postgres://shortener:shortener@localhost:5432/shortener" \
REDIS_ADDR="localhost:6379" go run ./cmd/server
# server listens on :8080 (override with PORT / BASE_URL env vars)
```

### Example

```bash
# Shorten
curl -X POST http://localhost:8080/shorten \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://www.google.com/search?q=golang"}'
# → {"short_url":"http://localhost:8080/1"}

# Redirect (follow it)
curl -L http://localhost:8080/1

# Stats for a short link
curl http://localhost:8080/1/stats
# → {"code":"1","long_url":"https://www.google.com/search?q=golang","clicks":1,"created_at":"2026-12-30T..."}
```

## Testing

```bash
# Go unit tests
go test ./...
```

Postman collections (in `postman/`) cover the API end to end:

| Collection | Runner | Verifies |
|------------|--------|----------|
| `url-shortener.postman_collection.json` | Collection Runner | API behaviour (6 requests / 9 assertions) |
| `ratelimit.postman_collection.json`     | Collection Runner | burst trips the limiter → `429` |
| `perf-health.postman_collection.json`   | Performance        | throughput / latency / error rate under load |

```bash
postman collection run postman/url-shortener.postman_collection.json
postman collection run postman/ratelimit.postman_collection.json
```

## Configuration

| Env var         | Default                 | Description                                        |
|-----------------|-------------------------|----------------------------------------------------|
| `PORT`          | `8080`                  | Port the server listens on                         |
| `BASE_URL`      | `http://localhost:PORT` | Prefix used to build short links                   |
| `REDIS_ADDR`    | *(unset)*               | Redis address; enables Redis store + distributed limiter |
| `POSTGRES_DSN`  | *(unset)*               | PostgreSQL DSN; enables Postgres store (cache-aside when combined with `REDIS_ADDR`) |

## Roadmap

- [x] MVP: shorten + redirect (in-memory)
- [x] Redis caching layer for hot redirects
- [x] Persistent storage (PostgreSQL)
- [x] Rate limiting (token bucket, in-memory + distributed Redis)
- [x] Click analytics (`GET /{code}/stats`)
- [ ] Dockerfile + docker-compose
- [ ] CI (GitHub Actions)

## License

MIT — see [LICENSE](LICENSE).
