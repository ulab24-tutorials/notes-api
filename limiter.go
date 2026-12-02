package main

import (
	"net/http"
	"time"
)

// Limiter is a fixed-window, per-key rate limiter. (stub)
type Limiter struct{}

func NewLimiter(limit int, window time.Duration, now func() time.Time) *Limiter { return &Limiter{} }

func (l *Limiter) Allow(key string) (ok bool, remaining int, retryAfter time.Duration) {
	return true, 0, 0
}

func (l *Limiter) Len() int { return 0 }

func (l *Limiter) Limit() int { return 0 }

func NewServerWithLimiter(store *Store, l *Limiter) http.Handler { return NewServer(store) }

func loadConfig(getenv func(string) string) (int, time.Duration, error) { return 5, time.Minute, nil }
