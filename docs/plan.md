# Plan — rate limit note creation

Spec: `docs/spec.md` (approved, unchanged). Branch: `feature/rate-limit`.

| Task | What | Covers |
|------|------|--------|
| T1 | `Limiter` (`limiter.go`): fixed window per key, injected clock, mutex, expired entries removed | AC-3, AC-8 (core), constraints |
| T2 | Wire limiter into `POST /notes`: 429 body, `Retry-After`, `X-RateLimit-*` headers, count invalid requests | AC-1, AC-2, AC-6 |
| T3 | Client identity = `RemoteAddr` IP without port | AC-4 |
| T4 | Leave `GET /notes` and `GET /healthz` unlimited, no headers | AC-5 |
| T5 | Config from `RATE_LIMIT` / `RATE_WINDOW`, fail fast on bad values (`main`) | AC-7 |
| T6 | Concurrency test with 20 simultaneous requests | AC-8 |
| T7 | `go vet ./...`, `go test -race ./...` | AC-9 |

Each criterion gets a test named `TestACn_...`, written failing first, then the code.
Existing `NewServer(store)` keeps its signature (existing tests unchanged); a new
`NewServerWithLimiter` takes an explicit limiter.
