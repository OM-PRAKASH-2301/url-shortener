# url-shortener

[![CI](https://github.com/OM-PRAKASH-2301/url-shortener/actions/workflows/ci.yml/badge.svg)](https://github.com/OM-PRAKASH-2301/url-shortener/actions/workflows/ci.yml)

A scalable URL shortener written in Go — turns long URLs into short, shareable links and redirects visitors back to the original. Built incrementally as a portfolio project to demonstrate clean Go backend architecture, caching, persistence, and production concerns.

> **Status:** Redis caching, PostgreSQL persistence, per-IP rate limiting, click analytics with a write-behind buffer, graceful shutdown, a Dockerized multi-service stack, and a GitHub Actions CI pipeline (build, vet, race tests, lint, Docker build) are all implemented.

## Features

- `POST /shorten` — shorten a URL and get back a short link
- `GET /{code}` — redirect to the original URL
- `GET /{code}/stats` — click count and metadata for a short link
- Collision-free short codes via base62 encoding of unique IDs
- URL validation and clean JSON error responses
- **Swappable storage** behind a `Store` interface: in-memory, Redis, PostgreSQL, or a two-tier cache-aside (Postgres truth + Redis cache)
- **Per-IP rate limiting** (token bucket) with an in-memory *or* distributed Redis backend — selected by env, no handler changes
- **Write-behind click buffer** — clicks are buffered in Redis and flushed to Postgres in batches, so a viral link can't hot-row the database
- **Graceful shutdown** — drains in-flight requests and flushes the click buffer on `SIGINT`/`SIGTERM` before exiting
- Standard-library `net/http` with Go 1.22+ routing; `pgx` and `go-redis` as the only runtime dependencies

## Architecture

The HTTP layer depends on a `Store` interface, not a concrete backend, so storage
can evolve (memory → Redis → SQL → cache-aside) without touching the handlers.
The rate limiter follows the same pattern behind a `Limiter` interface.

```mermaid
flowchart TD
    client([Client])

    subgraph app["Go service (net/http)"]
        rl["Rate-limit middleware<br/><i>Limiter interface</i><br/>MemoryLimiter / RedisLimiter (Lua)"]
        h["Handlers<br/>shorten · redirect · stats · health"]
        store["<b>Store interface</b><br/>NextID · Save · Resolve · IncrementClicks · Stats"]
        buf["BufferedClickStore<br/><i>write-behind decorator</i>"]
        cache["CachedStore<br/><i>cache-aside</i>"]
        flush["flush goroutine<br/>every CLICK_FLUSH_INTERVAL"]
    end

    redis[("Redis<br/>URL cache · rate-limit buckets<br/>clicks:pending")]
    pg[("PostgreSQL<br/>source of truth")]

    client -->|HTTP| rl --> h --> store
    store -.->|selected at startup by env| buf
    buf -->|"reads/writes"| cache
    cache -->|cache| redis
    cache -->|truth| pg
    buf -->|"HINCRBY clicks:pending"| redis
    flush -->|"RENAME + HGETALL"| redis
    flush -->|"batched UPDATE"| pg
    rl -.->|atomic token bucket| redis
```

> In-memory and Redis-only/Postgres-only modes short-circuit this graph: `newStore()`
> picks the simplest backend that satisfies the configured env vars. The write-behind
> buffer and cache-aside wrapper only engage when **both** `POSTGRES_DSN` and `REDIS_ADDR` are set.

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
    clickbuffer.go   # write-behind click buffer (Redis buffer + batch flush to truth)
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

## Write-behind click buffer

A naive counter does `UPDATE urls SET clicks = clicks + 1` on every redirect. A
single viral link then funnels thousands of concurrent writes onto **one row** —
lock contention turns that row into a bottleneck (the "hot row" problem).

In cache-aside mode (`POSTGRES_DSN` + `REDIS_ADDR`), a `BufferedClickStore`
decorator absorbs that pressure:

```
GET /{code}  →  302 redirect  →  HINCRBY clicks:pending <code> 1   (Redis, O(1), no DB write)

every CLICK_FLUSH_INTERVAL (background goroutine):
  RENAME clicks:pending → clicks:flushing     (atomic: new clicks land in a fresh hash, none lost)
  HGETALL clicks:flushing                      (read the batch)
  one Postgres tx:  UPDATE ... clicks + delta  (all codes in a single round-trip)
  DEL clicks:flushing                          (only after the commit succeeds)

GET /{code}/stats  →  Postgres base count  +  clicks:pending delta   (real-time, no flush wait)
```

Design notes:

- **Batched writes.** Thousands of per-click `UPDATE`s on a hot row become one `UPDATE` per code per flush interval.
- **No lost clicks.** `RENAME` swaps the live hash out atomically, so clicks arriving mid-flush accumulate in a new `clicks:pending` instead of being overwritten.
- **At-least-once.** The buffer is cleared only after the DB commit; a crash mid-flush leaves the batch in `clicks:flushing`, which is replayed on the next tick/startup. A tiny overcount is possible if a crash lands between commit and `DEL` — acceptable for analytics.
- **Real-time reads.** `/stats` sums the committed count and the un-flushed buffer, so it's accurate between flushes.
- **Graceful shutdown.** On `SIGINT`/`SIGTERM` the server stops accepting requests, drains in-flight ones, then performs a final flush so buffered clicks aren't lost on exit.

The buffer only engages in cache-aside mode (it needs Redis, and the hot-row
problem is specific to the SQL backend). Other modes count clicks directly.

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

## Running with Docker

The app ships as a small, static binary built in a multi-stage image (final image
~9 MB: `scratch`-adjacent Alpine base, no toolchain, runs as a non-root user).

```bash
# Build and run just the app image (in-memory mode)
docker build -t url-shortener .
docker run --rm -p 8080:8080 url-shortener
```

For the full two-tier stack, `docker compose` brings up the app together with
PostgreSQL and Redis:

```bash
docker compose up --build
# app on :8080, backed by Postgres (truth) + Redis (cache) + write-behind buffer
```

What `compose` wires up:

- **`app`** — built from the `Dockerfile`; configured via env for cache-aside mode (`POSTGRES_DSN` + `REDIS_ADDR` point at the service names, not `localhost`).
- **`postgres`** — `postgres:17-alpine`; the schema in [`deploy/init.sql`](deploy/init.sql) is auto-applied on first boot, and data persists in a named volume.
- **`redis`** — `redis:7-alpine`, used for both the cache and the rate limiter.
- **Health-gated startup** — the app declares `depends_on … condition: service_healthy`, so it only starts once Postgres and Redis pass their health checks. This prevents the app from silently falling back to a lesser storage mode when a dependency isn't ready.

```bash
docker compose ps            # all three services, with health status
docker compose logs -f app   # follow app logs
docker compose down          # stop (add -v to also drop the Postgres volume)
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

## Continuous integration

Every push and pull request runs [`.github/workflows/ci.yml`](.github/workflows/ci.yml):

- **test** — `go build`, `go vet`, and `go test -race` (race detector on).
- **lint** — `golangci-lint` (built from source via `goinstall` so its Go version matches the module's, avoiding the "built with an older Go" failure).
- **docker** — builds the image (gated on `test` + `lint` passing, push events only) to prove the multi-stage `Dockerfile` stays green, with `type=gha` build cache.

## Performance

Load-tested with the Postman performance runner against `GET /health`
(`postman/perf-health.postman_collection.json`) on a local machine:

| Metric            | Result                          |
|-------------------|---------------------------------|
| Virtual users     | 80 concurrent                   |
| Errors / failures | 0 / 0                           |
| P99 latency       | ~13 ms                          |
| CPU               | < 50%                           |

The perf collection asserts `200 or 429`, so shed load (rate-limiter `429`s) counts
as correct behaviour rather than failure. Numbers are from a single dev machine and
are indicative, not a formal benchmark.

```bash
postman collection run postman/perf-health.postman_collection.json --performance
```

## Configuration

| Env var         | Default                 | Description                                        |
|-----------------|-------------------------|----------------------------------------------------|
| `PORT`          | `8080`                  | Port the server listens on                         |
| `BASE_URL`      | `http://localhost:PORT` | Prefix used to build short links                   |
| `REDIS_ADDR`    | *(unset)*               | Redis address; enables Redis store + distributed limiter |
| `POSTGRES_DSN`  | *(unset)*               | PostgreSQL DSN; enables Postgres store (cache-aside when combined with `REDIS_ADDR`) |
| `CLICK_FLUSH_INTERVAL` | `10s`            | How often the write-behind click buffer flushes to Postgres (cache-aside mode only) |

## Roadmap

- [x] MVP: shorten + redirect (in-memory)
- [x] Redis caching layer for hot redirects
- [x] Persistent storage (PostgreSQL)
- [x] Rate limiting (token bucket, in-memory + distributed Redis)
- [x] Click analytics (`GET /{code}/stats`)
- [x] Write-behind click buffer (Redis buffer + batch flush) + graceful shutdown
- [x] Dockerfile + docker-compose (app + Postgres + Redis, health-gated)
- [x] CI (GitHub Actions — build, vet, race tests, lint, Docker build)

## License

MIT — see [LICENSE](LICENSE).
