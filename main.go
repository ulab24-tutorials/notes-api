// notes-api is a tiny HTTP service used to demonstrate spec-driven development.
// It keeps notes in memory and has no dependencies beyond the Go standard library.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Note is one stored note.
type Note struct {
	ID        int       `json:"id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// Store keeps notes in memory. It is safe for concurrent use.
type Store struct {
	mu    sync.Mutex
	notes []Note
	next  int
}

// Add stores a note and returns it with its id.
func (s *Store) Add(text string) Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	n := Note{ID: s.next, Text: text, CreatedAt: time.Now().UTC()}
	s.notes = append(s.notes, n)
	return n
}

// All returns a copy of every note, oldest first.
func (s *Store) All() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Note, len(s.notes))
	copy(out, s.notes)
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// NewServer returns the HTTP handler for the service with the default rate limit.
func NewServer(store *Store) http.Handler {
	return NewServerWithLimiter(store, NewLimiter(defaultRateLimit, defaultRateWindow, time.Now))
}

// NewServerWithLimiter returns the HTTP handler, rate limiting POST /notes with l.
func NewServerWithLimiter(store *Store, l *Limiter) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /notes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, store.All())
	})

	mux.HandleFunc("POST /notes", rateLimitPost(l, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
		text := strings.TrimSpace(body.Text)
		if text == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "text is required"})
			return
		}
		writeJSON(w, http.StatusCreated, store.Add(text))
	}))

	return mux
}

func main() {
	limit, window, err := loadConfig(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	addr := ":" + envOr("PORT", "8080")
	log.Printf("notes-api listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, NewServerWithLimiter(&Store{}, NewLimiter(limit, window, time.Now))))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
