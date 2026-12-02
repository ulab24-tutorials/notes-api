READY

# Validation — rate limit on `POST /notes`

Validator: independent of the builder and the QA tester. Branch `feature/rate-limit`, HEAD `703cb98`, Go 1.27.4, Linux.
Every result below comes from checks I ran in this session. I built the binary, started it on port 19191 and sent the requests with `curl`. I did not use `qa/run.sh`. Client A is `127.0.0.1`. Client B is `10.0.1.30` (via `curl --interface`).

## Verdicts

| id | verdict | evidence I produced |
|----|---------|---------------------|
| AC-1 | PASS | Five POSTs on a fresh server returned `201`, `X-RateLimit-Limit: 5` each, `Remaining` 4,3,2,1,0 in order. |
| AC-2 | PASS | Sixth POST returned `429`, body `{"error":"rate limit exceeded"}`, `Retry-After: 60`, `Remaining: 0`. `GET /notes` listed 5 notes. |
| AC-3 | PASS | `RATE_WINDOW=3s`: five POSTs, sixth `429`, after a 3.2 s sleep the next POST returned `201` with `Remaining: 4`. I did not run this against the real 60 s default. The window length is the only difference, and the QA report says it did. |
| AC-4 | PASS | A got `429` from source ports 41001 and 41002 (same IP, so one client). B (`--interface 10.0.1.30`) got `201`. A POST to `http://10.0.1.30:19191` also returned `201`. |
| AC-5 | PASS | While A was over the limit: 20× `GET /notes` and 20× `GET /healthz` all returned `200`, with no rate-limit header (bad=0 of 40). |
| AC-6 | PASS | Five empty-body POSTs returned `400` ×5. A valid POST then returned `429`. |
| AC-7 | PASS | `RATE_LIMIT=2 RATE_WINDOW=10s`: third POST was `429` with `Retry-After: 7` after a 3 s wait. That is a mid-window value that rounds correctly, and it lies in the 1–10 range. `RATE_LIMIT=0`, `abc` and `99999999999999999999`, and `RATE_WINDOW=abc` and `0s`, each exited with status 1. Stderr held `invalid RATE_LIMIT …` or `invalid RATE_WINDOW …`. Nothing was listening afterwards (`curl` got `000`). |
| AC-8 | PASS | 20 concurrent POSTs, repeated on 5 fresh servers: `5 × 201` and `15 × 429` every time. |
| AC-9 | PASS | `go vet ./...` is clean. `go test -race -count=1 ./...` passed, and so did `-count=5`. |

Constraints, which are not numbered criteria:

| constraint | verdict | evidence |
|------------|---------|----------|
| Standard library only | PASS | `limiter.go` and `main.go` import only the standard library. `go.mod` has no requires. |
| Clock is a parameter, no test sleeps over 100 ms | PASS | `NewLimiter(limit, window, now)`. `grep Sleep *_test.go` finds nothing. The slowest test takes 0.25 s. It builds and runs the binary, and that time is not a sleep. |
| Safe for concurrent use | PASS | Mutex in `Allow`. AC-8 passes under `-race`. |
| Expired entries removed | PASS | Read `TestAC3_ExpiredEntriesAreRemoved`: 100 clients tracked, then 1 after the clock moves 61 s. It passes. I did not measure process memory. |
| Existing tests unchanged | PASS | `git diff dfbd774 -- main_test.go docs/spec.md` is empty. The three original tests pass. |

## Claims I checked

- `docs/status.md`: "`go vet` and `go test -race` pass", "`spec.md` and `main_test.go` unchanged", "nothing was pushed". All true. I did not run `git push`.
- `docs/qa-report.md`: AC-1 to AC-9 results all reproduced. Its "could not test" list still stands, except that I did cover mid-window `Retry-After` (7 s).

## What blocks it

Nothing blocks it.

## Not verified

- IPv6 clients. They are covered only by a unit test (`TestAC4_IPv6AndForwardedForIgnored`), and I did not test them over HTTP.
- Real remote clients. All my traffic was local.
- Memory growth under load, and the cost of the cleanup scan with many distinct clients.
- The `Retry-After` round-up at fractions of a second. Only the unit tests cover it, and I did not read them closely.

## Decisions the owner should look at

Each decision in `docs/status.md` is consistent with the spec, or fills a point the spec leaves open. These are the ones worth a look:

1. **Cleanup scans every entry on every POST, under the lock.** This is consistent with the spec's cleanup constraint and it is exact. The cost is O(clients) for every request. The spec's own motivation is one noisy client, and a flood from many addresses would make each POST slower and hold the lock longer. This is fine for the stated scope. Decide whether to accept it or to switch to a periodic sweep.
2. **Header names go out as `X-Ratelimit-Limit` and `X-Ratelimit-Remaining`.** Go canonicalises them. The spec spells them `X-RateLimit-…`. HTTP header names are case-insensitive, so this is compliant. A client that matches case-sensitively would miss them. I judged it a PASS. Say if you want the exact spelling, which means writing the header map directly.
3. **Empty `RATE_LIMIT=` or `RATE_WINDOW=` means "unset" and uses the default.** The spec does not say. It is reasonable, but a misconfigured deploy that blanks the variable gets the default silently.
4. **`RATE_LIMIT=+3` is accepted as 3.** I saw the server start with it. The spec says "whole number above 0", so this is arguably within it.
5. **The error message has extra text after `invalid RATE_LIMIT`.** The spec says the server prints `invalid RATE_LIMIT`. The message contains that text and then adds the value and a hint. A check that requires an exact stderr match would fail.
6. **A `429` is returned before the body is read.** This is consistent with the spec. The server may close the connection instead of reusing it, because it leaves unread request bodies.
7. **Rejected requests do not extend the window or count again.** This matches the spec's fixed window.
8. **The fixed window allows a burst at the boundary.** Up to 2× the limit can arrive across a window edge. This follows from "fixed" in the spec and is not a defect.
