package main

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Default rate limit settings.
const (
	defaultRateLimit  = 5
	defaultRateWindow = 60 * time.Second
)

type window struct {
	start time.Time
	count int
}

// Limiter is a fixed-window, per-key rate limiter. It is safe for concurrent use.
// A key's window starts at its first counted request and lasts for `window`.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	now     func() time.Time
	entries map[string]*window
}

// NewLimiter returns a limiter allowing `limit` requests per key per `win`.
// The clock is a parameter so tests can control time.
func NewLimiter(limit int, win time.Duration, now func() time.Time) *Limiter {
	return &Limiter{limit: limit, window: win, now: now, entries: map[string]*window{}}
}

// Limit returns the maximum requests per window.
func (l *Limiter) Limit() int { return l.limit }

// Len returns the number of clients currently tracked.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// Allow counts one request for key. It reports whether the request is within
// the limit, how many requests remain in the window after this one (never below
// 0), and how long until the window ends.
func (l *Limiter) Allow(key string) (ok bool, remaining int, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	// Drop every entry whose window has ended so memory stays bounded.
	for k, e := range l.entries {
		if !now.Before(e.start.Add(l.window)) {
			delete(l.entries, k)
		}
	}

	e, found := l.entries[key]
	if !found {
		e = &window{start: now}
		l.entries[key] = e
	}
	retryAfter = e.start.Add(l.window).Sub(now)
	if e.count >= l.limit {
		return false, 0, retryAfter
	}
	e.count++
	return true, l.limit - e.count, retryAfter
}

// clientKey returns the IP address of the connection, without the port.
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// retryAfterSeconds rounds d up to whole seconds, with a minimum of 1.
func retryAfterSeconds(d time.Duration) int {
	s := int((d + time.Second - 1) / time.Second)
	if s < 1 {
		return 1
	}
	return s
}

// rateLimitPost wraps a POST /notes handler with the limiter.
func rateLimitPost(l *Limiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ok, remaining, retry := l.Allow(clientKey(r))
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(l.limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retry)))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		next(w, r)
	}
}

// loadConfig reads RATE_LIMIT and RATE_WINDOW using getenv, applying defaults.
func loadConfig(getenv func(string) string) (int, time.Duration, error) {
	limit, win := defaultRateLimit, defaultRateWindow
	if v := getenv("RATE_LIMIT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return 0, 0, fmt.Errorf("invalid RATE_LIMIT %q: want a whole number above 0", v)
		}
		limit = n
	}
	if v := getenv("RATE_WINDOW"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return 0, 0, fmt.Errorf("invalid RATE_WINDOW %q: want a duration above 0, such as 60s", v)
		}
		win = d
	}
	return limit, win, nil
}
