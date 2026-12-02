# Status — rate limit note creation

Branch `feature/rate-limit`. All acceptance criteria (AC-1 to AC-9) are implemented and
tested. `go vet ./...` and `go test -race ./...` pass. `docs/spec.md` and `main_test.go`
are unchanged. Nothing was pushed.

## What I built

- `limiter.go`: `Limiter`, a fixed-window per-key limiter with an injected clock and a
  mutex; `rateLimitPost` middleware; `loadConfig` for `RATE_LIMIT` / `RATE_WINDOW`.
- `main.go`: `POST /notes` is wrapped by the limiter. `NewServer(store)` keeps its
  signature and uses the defaults (5 per 60s). `NewServerWithLimiter` takes an explicit
  limiter. `main` reads the config and exits with status 1 on a bad value.
- `ratelimit_test.go`: tests named `TestACn_...` for every criterion.
- `docs/plan.md`: tasks mapped to criteria.

## How to run

```sh
go run .                                  # 5 requests per 60s
RATE_LIMIT=2 RATE_WINDOW=10s go run .     # custom limit
go vet ./... && go test -race ./...       # checks
```

## Decisions the spec did not settle

- **Cleanup:** every `Allow` call removes all expired entries (a full scan under the
  lock). Simple and exact; cost is O(clients) per POST. Fine for one process in memory;
  a periodic sweep would be the change if client counts grow large.
- **Window boundary:** a window ends at `start + RATE_WINDOW`; a request at exactly that
  instant starts a new window.
- **Retry-After:** computed from the clock at the moment of the request, rounded up,
  minimum 1.
- **Unparseable `RemoteAddr`:** if it has no port, the whole string is the client key.
- **Config errors:** message is `invalid RATE_LIMIT "abc": want ...` (and likewise for
  `RATE_WINDOW`), printed to stderr, exit status 1. Negative values are invalid too. An
  empty variable counts as unset and uses the default.
- **Config order:** `RATE_LIMIT` is checked first; if both are bad only that one is reported.
- **Header order:** the rate-limit headers are set before the handler runs, so they also
  appear on `400` and `429` responses.
- **Rejected requests:** a `429` is not counted again and does not extend the window.
- **Request body:** a `429` is returned before the body is read.
- **AC-7 test:** builds the binary with `go build` and runs it with bad env values, so it
  needs the Go toolchain on `PATH` and takes about a second.
- **Test clock:** tests use a fake clock; no test sleeps.
