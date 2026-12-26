# url-shortener

A scalable URL shortener written in Go — turns long URLs into short, shareable links and redirects visitors back to the original. Built incrementally as a portfolio project to demonstrate clean Go backend architecture, caching, and production concerns.

> **Status:** MVP (in-memory). Redis caching, persistent storage, rate limiting, and analytics are on the roadmap below.

## Features

- `POST /shorten` — shorten a URL and get back a short link
- `GET /{code}` — redirect to the original URL
- Collision-free short codes via base62 encoding of unique IDs
- URL validation and clean JSON error responses
- Zero third-party dependencies (standard library `net/http` with Go 1.22+ routing)
- Thread-safe storage behind a swappable `Store` interface

## Architecture

The HTTP layer depends on a `Store` interface, not a concrete backend, so storage
can evolve (memory → Redis → SQL) without touching the handlers.

```
cmd/server/          # entry point: wiring + routing
internal/
  handler/           # HTTP handlers (shorten, redirect, health)
  shortener/         # base62 code generation (+ tests)
  store/             # Store interface + in-memory implementation
```

**Request flow:**

```
POST /shorten  →  validate URL  →  NextID()  →  base62 encode  →  Save(code, url)  →  { short_url }
GET  /{code}   →  Resolve(code) →  302 redirect to original URL  (404 if unknown)
```

## Running locally

Requires Go 1.22+.

```bash
go run ./cmd/server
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
```

## Testing

```bash
go test ./...
```

## Configuration

| Env var    | Default                 | Description                      |
|------------|-------------------------|----------------------------------|
| `PORT`     | `8080`                  | Port the server listens on       |
| `BASE_URL` | `http://localhost:PORT` | Prefix used to build short links |

## Roadmap

- [x] MVP: shorten + redirect (in-memory)
- [ ] Redis caching layer for hot redirects
- [ ] Persistent storage (PostgreSQL)
- [ ] Rate limiting (token bucket)
- [ ] Click analytics
- [ ] Dockerfile + docker-compose
- [ ] CI (GitHub Actions)

## License

MIT — see [LICENSE](LICENSE).
