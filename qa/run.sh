#!/usr/bin/env bash
# Black-box acceptance checks for docs/spec.md. Usage: qa/run.sh  (from repo root)
cd "$(dirname "$0")/.." || exit 1
BIN=$(mktemp -d)/notes-api
go build -o "$BIN" . || exit 1
IP2=$(ip -4 -o addr show scope global | awk '{print $4}' | cut -d/ -f1 | head -1)
PORT=18080
PID=
start() { # env assignments as args
  stop; env PORT=$PORT "$@" "$BIN" 2>"$BIN.err" & PID=$!
  for i in $(seq 50); do curl -s -o /dev/null localhost:$PORT/healthz && return; sleep 0.1; done
}
stop() { [ -n "$PID" ] && kill $PID 2>/dev/null && wait $PID 2>/dev/null; PID=; }
post() { curl -si "$@" -X POST localhost:$PORT/notes -d "${BODY-{\"text\":\"hi\"\}}" | tr -d '\r'; }
hdr() { grep -i "^$1:" | head -1 | awk '{print $2}'; }
code() { head -1 | awk '{print $2}'; }
trap stop EXIT

echo "== AC-1 =="; start
for i in 1 2 3 4 5; do r=$(post); echo "req$i $(echo "$r"|code) limit=$(echo "$r"|hdr x-ratelimit-limit) remaining=$(echo "$r"|hdr x-ratelimit-remaining)"; done
echo "== AC-2 =="
r=$(post); echo "$r"; echo "notes: $(curl -s localhost:$PORT/notes | grep -o '"id"' | wc -l)"
echo "== AC-4 (same IP, different ports; then other IP) =="
echo "A still limited: $(post --local-port 0 | code)"
echo "B ($IP2) : $(post --interface $IP2 | code)  (note: 127.0.0.1 is A)"
echo "== AC-5 =="
bad=0; for i in $(seq 20); do r=$(curl -si localhost:$PORT/notes|tr -d '\r'); [ "$(echo "$r"|code)" = 200 ] && ! echo "$r"|grep -qi x-ratelimit || bad=$((bad+1)); r=$(curl -si localhost:$PORT/healthz|tr -d '\r'); [ "$(echo "$r"|code)" = 200 ] && ! echo "$r"|grep -qi x-ratelimit || bad=$((bad+1)); done; echo "bad=$bad of 40"
echo "== AC-6 =="; start
for i in 1 2 3 4 5; do echo -n "$(BODY="" post | code) "; done; echo; echo "valid after: $(post | code)"
echo "== AC-7 =="; start RATE_LIMIT=2 RATE_WINDOW=10s
for i in 1 2 3; do r=$(post); echo "req$i $(echo "$r"|code) retry=$(echo "$r"|hdr retry-after)"; done
for v in RATE_LIMIT=0 RATE_LIMIT=abc RATE_LIMIT=-1 RATE_LIMIT=2.5 RATE_WINDOW=abc RATE_WINDOW=0s RATE_WINDOW=-5s RATE_WINDOW=10; do
  stop; env PORT=$PORT $v "$BIN" 2>$BIN.err & p=$!; sleep 0.5
  if kill -0 $p 2>/dev/null; then echo "$v: STILL RUNNING; listening=$(curl -s -o /dev/null -w %{http_code} localhost:$PORT/healthz)"; kill $p; wait $p 2>/dev/null
  else wait $p; echo "$v: exit=$? stderr=$(cat $BIN.err)"; fi
done
echo "== AC-8 =="; start
( for i in $(seq 20); do curl -s -o /dev/null -w '%{http_code}\n' -X POST localhost:$PORT/notes -d '{"text":"x"}' & done; wait ) | sort | uniq -c
echo "notes stored: $(curl -s localhost:$PORT/notes | grep -o '"id"' | wc -l)"
echo "== AC-3 (RATE_WINDOW=3s) =="; start RATE_WINDOW=3s
for i in 1 2 3 4 5; do post >/dev/null; done; echo "6th: $(post|code)"; sleep 3.2
r=$(post); echo "after window: $(echo "$r"|code) remaining=$(echo "$r"|hdr x-ratelimit-remaining)"
echo "== extra: edges =="; start
echo "429 on invalid JSON counted: $(for i in 1 2 3 4 5; do BODY='{bad' post|code; done|tr '\n' ' ') then $(post|code)"
echo "XFF ignored: $(curl -s -o /dev/null -w %{http_code} -X POST -H 'X-Forwarded-For: 9.9.9.9' localhost:$PORT/notes -d '{"text":"x"}')"
start; for i in 1 2 3 4 5; do post >/dev/null; done
echo "429 content-type: $(post | hdr content-type)"
echo "GET /notes/other methods: PUT=$(curl -s -o /dev/null -w %{http_code} -X PUT localhost:$PORT/notes) DELETE=$(curl -s -o /dev/null -w %{http_code} -X DELETE localhost:$PORT/notes)"
echo "oversize body counted: $(head -c 6000 /dev/zero | tr '\0' a | curl -si -X POST localhost:$PORT/notes --data-binary @- | head -1)"
echo "== AC-3 with defaults (60s) =="; start
for i in 1 2 3 4 5; do post >/dev/null; done; r=$(post); echo "6th: $(echo "$r"|code) retry=$(echo "$r"|hdr retry-after)"; sleep 61
r=$(post); echo "after 61s: $(echo "$r"|code) remaining=$(echo "$r"|hdr x-ratelimit-remaining)"
echo "== AC-9 =="; go vet ./... && echo vet OK; go test -race -count=1 ./... 
