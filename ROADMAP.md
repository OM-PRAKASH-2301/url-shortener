# Roadmap

An incremental build plan for the URL shortener. Each phase ships a working
improvement, is committed independently, and maps to a concrete backend/system-design skill.

## Phase 1 — MVP ✅
Basic shorten + redirect.
- `POST /shorten` → base62 short code
- `GET /{code}` → 302 redirect
- In-memory `Store` interface, URL validation, unit tests, README
- **Focus:** clean architecture, base62 encoding, stdlib routing

## Phase 2 — Redis Caching ⏳
Low-latency redirects.
- `RedisStore` implementing the same `Store` interface
- Cache-aside: Redis lookup first, fall back to source of truth
- Atomic ID generation via Redis `INCR`
- **Focus:** caching patterns, TTL, atomic counters

## Phase 3 — Persistent Storage (PostgreSQL) ✅
Durability across restarts with a two-tier, cache-aside store.
- `PostgresStore` implementing the same `Store` interface (pgx + pgxpool)
- `urls(code, long_url, created_at, clicks)` + `url_id_seq` sequence
- `CachedStore` wraps Postgres (truth) + Redis (cache): read-through on miss,
  write-through + backfill, graceful degradation if Redis is down
- **Focus:** persistence, connection pooling, cache-aside pattern

## Phase 4 — Rate Limiting
Abuse protection.
- Token-bucket limiter, per client IP, as middleware
- Redis-backed so limits hold across horizontally-scaled instances
- **Focus:** rate-limiting algorithms, distributed limits

## Phase 5 — Click Analytics
Per-link usage stats.
- Async click counting on each redirect
- `GET /{code}/stats` → total clicks, created date
- **Focus:** async counters; why 302 (not 301) matters for analytics

## Phase 6 — Containerization (Docker)
One-command local stack.
- Multi-stage `Dockerfile`
- `docker-compose.yml`: app + Redis + Postgres with health checks
- **Focus:** multi-stage builds, service networking

## Phase 7 — CI/CD (GitHub Actions)
Automated quality gates.
- `go test`, `go vet`, `golangci-lint`, Docker build on every push
- Status badge in README
- **Focus:** CI pipelines, linting

## Phase 8 — Polish & Documentation
Portfolio presentation.
- Architecture diagram, API docs / Postman collection
- Load-test results (`k6` / `hey`)
- **Focus:** documentation, benchmarking

## Phase 9 — Share
- LinkedIn post: problem → architecture → tech stack → repo link → learnings

## Optional extensions
- Custom aliases (`/my-link`)
- Link expiry (TTL)
- QR code generation
- Prometheus metrics + Grafana dashboards
- Kubernetes deployment
