# notes-api

A tiny notes service in Go, used to demonstrate spec-driven development with AI coding agents.

- `GET /healthz` reports that the service is up.
- `POST /notes` with `{"text":"..."}` stores a note.
- `GET /notes` lists the notes.

Notes live in memory. There are no dependencies beyond the Go standard library.

## Run

```sh
go run .
curl -s -X POST localhost:8080/notes -d '{"text":"buy milk"}'
curl -s localhost:8080/notes
```

## The demonstration

`docs/spec.md` describes one change: rate limiting `POST /notes`. `PROMPTS.md` holds the three
prompts that take it from spec to a checked result: build, test, validate. Each runs in a new
agent session.
