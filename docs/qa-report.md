# QA report — rate limit on `POST /notes`

Tester: black-box, real HTTP via `curl` against a built binary (`go build`, port 18080). No source was changed.
Script: `qa/run.sh` (run from the repo root; takes about 75 s because it waits out a real 60 s window).
Branch `feature/rate-limit`, commit `f7b3f7e`. Go 1.27.4, Linux.
Client A is `127.0.0.1`. Client B is the machine's other address, `10.0.1.30`, used via `curl --interface`.

## Acceptance criteria

| id | result | command and what came back |
|----|--------|-----------------------------|
| AC-1 | pass | Five `curl -si -X POST localhost:18080/notes -d '{"text":"hi"}'` on a fresh server returned `201` five times. `X-Ratelimit-Limit: 5` on all. `X-Ratelimit-Remaining` was `4,3,2,1,0` in order. |
| AC-2 | pass | The sixth identical POST returned `429`, body `{"error":"rate limit exceeded"}`, `Retry-After: 60`, `X-Ratelimit-Remaining: 0`. `curl -s localhost:18080/notes` then listed 5 notes. |
| AC-3 | pass | Two runs. (a) Defaults: 5 posts, 6th was `429` with `Retry-After: 60`. After `sleep 61` the next POST returned `201`, remaining `4`. (b) `RATE_WINDOW=3s`: same result after `sleep 3.2`. |
| AC-4 | pass | After A hit the limit, A got `429` again. `curl --interface 10.0.1.30 -X POST ...` got `201`. Every `curl` call uses a new ephemeral source port, and A stayed limited across all of them, so different ports count as one client. |
| AC-5 | pass | 20× `GET /notes` and 20× `GET /healthz` while A was over the limit: 40 of 40 returned `200` with no `X-RateLimit-*` header. |
| AC-6 | pass | Five `POST /notes` with an empty body (`-d ''`) returned `400` ×5. A valid POST then returned `429`. |
| AC-7 | pass | `RATE_LIMIT=2 RATE_WINDOW=10s`: requests 1 and 2 returned `201`. The third returned `429` with `Retry-After: 10`. `RATE_LIMIT=0`, `abc`, `-1` and `2.5` each exited with status 1 and printed `invalid RATE_LIMIT "<v>": want a whole number above 0` on stderr. `RATE_WINDOW=abc`, `0s`, `-5s` and `10` (no unit) each exited with status 1 and printed `invalid RATE_WINDOW "<v>": ...`. Each process had exited within 0.5 s. I did not check that no socket was ever opened, only that the process was gone and the exit code was non-zero. |
| AC-8 | pass | 20 concurrent background `curl -X POST` calls: `5 × 201`, `15 × 429`. `GET /notes` then showed 5 notes. I ran this once, so one run is not proof of race-freedom. |
| AC-9 | pass | `go vet ./...` clean. `go test -race -count=1 ./...` printed `ok  notes-api 1.2s`. |

## Other findings, most serious first

No failures and no serious problems found. Minor observations:

1. **Header names are written `X-Ratelimit-Limit` and `X-Ratelimit-Remaining` on the wire.** The spec spells them `X-RateLimit-…`. HTTP header names are case-insensitive and Go canonicalises them, so any compliant client is fine. A client that compares header names case-sensitively would not match.
2. **`Retry-After` appears only on `429`.** A `201` response has no `Retry-After`. This matches the spec, which asks for it only on the over-limit response.
3. **Oversized and malformed bodies count towards the limit.** A 6000-byte body and `{bad` both consumed quota, which agrees with "every `POST /notes` request counts". They are handled the same as the empty body in AC-6.
4. **`X-Forwarded-For` is ignored.** After A was limited, a POST with `X-Forwarded-For: 9.9.9.9` still got `429`. This matches the non-goal.
5. **Other methods are untouched.** `PUT` and `DELETE` on `/notes` return `405`.
6. **`Content-Type` on `429` is `application/json`.**

## What I could not test

- **Memory cleanup** (the constraint that an entry whose window ended is removed). It isn't visible over HTTP. I left it to the unit tests and did not inspect the process.
- **The limiter's clock parameter and the "no test sleeps over 100 ms" constraint.** These are about the test code, so I didn't check them.
- **`Retry-After` rounding in the middle of a window.** Over HTTP I only saw the start of a window (`60`, `10`). Checking the round-up needs a controlled clock, which only the unit tests have.
- **IPv6 clients and non-loopback IPv4 other than `10.0.1.30`.** Only IPv4, on one machine.
- **Real remote clients.** All traffic was local, so `RemoteAddr` was always a local address.
- **Load beyond 20 concurrent requests**, and long-running memory growth with many distinct clients.
- **Hostile `RATE_LIMIT` values** such as very large numbers or leading `+`. I tried `0`, `-1`, `abc` and `2.5` only.

## Test script note

My first two runs of `qa/run.sh` had script bugs. A leaked shell variable made later checks send empty bodies, and a bare `wait` hung. I fixed the script and re-ran everything. The results above come from the final complete run.
