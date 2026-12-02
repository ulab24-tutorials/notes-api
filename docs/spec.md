# Rate limit note creation — spec

- **Status:** approved
- **Branch:** `feature/rate-limit`

## Why

Anyone can call `POST /notes` as fast as they like, and every call stores a note in
memory. One noisy client can fill the store and slow the service for everybody.
Limit how often a single client may create notes.

## Goals

- Each client may send at most 5 `POST /notes` requests per 60 seconds.
- A client over the limit gets a clear answer that says when to try again.
- The limit and the window can be changed without changing code.

## Non-goals

- Limiting `GET /notes` or `GET /healthz`.
- Clients behind a proxy. `X-Forwarded-For` is ignored.
- Sharing limits between several copies of the service. One process, in memory.
- Accounts, API keys or per-user limits.

## Constraints

- Go standard library only. No new dependencies.
- The limiter takes its clock as a parameter, so tests control time. No test sleeps
  for more than 100 ms.
- The limiter is safe for concurrent use.
- An entry for a client whose window has ended is removed, so memory does not grow
  without bound.
- Existing tests keep passing unchanged.

## Design

- **Client:** the IP address of the connection (`RemoteAddr` with the port removed).
- **Window:** fixed. It starts at a client's first counted request and lasts
  `RATE_WINDOW`. The first request after it ends starts a new window.
- **What counts:** every `POST /notes` request, valid or not.
- **Over the limit:** status `429`, body `{"error":"rate limit exceeded"}`, and a
  `Retry-After` header with the whole seconds until the window ends, rounded up, at
  least `1`. No note is stored.
- **Headers on every `POST /notes` response,** including `429`: `X-RateLimit-Limit`
  (the limit) and `X-RateLimit-Remaining` (requests left in the window after this
  one, never below `0`).
- **Configuration:** `RATE_LIMIT` (whole number above 0, default `5`) and
  `RATE_WINDOW` (a Go duration such as `60s`, above 0, default `60s`).

## Acceptance criteria

- **AC-1:** With the defaults, five `POST /notes` requests from one client within 60
  seconds each return `201`, with `X-RateLimit-Limit: 5` and `X-RateLimit-Remaining`
  of `4`, `3`, `2`, `1`, `0` in that order.
- **AC-2:** A sixth request in the same window returns `429` with the body
  `{"error":"rate limit exceeded"}`, a `Retry-After` header holding a whole number
  from `1` to `60`, and `X-RateLimit-Remaining: 0`. `GET /notes` then lists exactly
  five notes.
- **AC-3:** After the window has ended, the same client's next request returns `201`
  with `X-RateLimit-Remaining: 4`.
- **AC-4:** Limits are per client. When client A is over the limit, a request from
  client B returns `201`. Two requests from the same IP address on different source
  ports count as one client.
- **AC-5:** Twenty `GET /notes` requests and twenty `GET /healthz` requests in a row
  all return `200` and carry no `X-RateLimit-` headers, even when the client is over
  the limit for posting.
- **AC-6:** Invalid requests count. After five `POST /notes` requests with an empty
  body (each `400`), a valid request from the same client returns `429`.
- **AC-7:** Started with `RATE_LIMIT=2 RATE_WINDOW=10s`, the third request within 10
  seconds returns `429` with `Retry-After` from `1` to `10`. Started with
  `RATE_LIMIT=0` or `RATE_LIMIT=abc`, the server prints `invalid RATE_LIMIT` to
  standard error and exits with a non-zero status without listening.
  `RATE_WINDOW=abc` does the same with `invalid RATE_WINDOW`.
- **AC-8:** When one client sends 20 `POST /notes` requests at the same moment,
  exactly 5 return `201` and exactly 15 return `429`.
- **AC-9:** `go vet ./...` and `go test -race ./...` both pass.
