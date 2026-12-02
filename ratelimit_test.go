package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock is a clock the tests control.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *fakeClock { return &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newTestServer(limit int, window time.Duration) (http.Handler, *fakeClock, *Limiter) {
	clk := newClock()
	l := NewLimiter(limit, window, clk.Now)
	return NewServerWithLimiter(&Store{}, l), clk, l
}

// post sends POST /notes from the given RemoteAddr.
func post(h http.Handler, addr, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/notes", strings.NewReader(body))
	req.RemoteAddr = addr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func get(h http.Handler, addr, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.RemoteAddr = addr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const okBody = `{"text":"hi"}`
const clientA = "203.0.113.1:5000"

func TestAC1_FirstFiveRequestsSucceedWithCountdown(t *testing.T) {
	h, _, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 5; i++ {
		rec := post(h, clientA, okBody)
		if rec.Code != 201 {
			t.Fatalf("request %d: status %d, want 201", i+1, rec.Code)
		}
		if got := rec.Header().Get("X-RateLimit-Limit"); got != "5" {
			t.Errorf("request %d: Limit = %q, want 5", i+1, got)
		}
		if got, want := rec.Header().Get("X-RateLimit-Remaining"), strconv.Itoa(4-i); got != want {
			t.Errorf("request %d: Remaining = %q, want %s", i+1, got, want)
		}
	}
}

func TestAC1_DefaultServerUsesFiveAndRemaining(t *testing.T) {
	h := NewServer(&Store{})
	rec := post(h, clientA, okBody)
	if rec.Header().Get("X-RateLimit-Limit") != "5" || rec.Header().Get("X-RateLimit-Remaining") != "4" {
		t.Fatalf("headers = %v", rec.Header())
	}
}

func TestAC2_SixthRequestIsRejected(t *testing.T) {
	h, clk, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 5; i++ {
		post(h, clientA, okBody)
		clk.Advance(100 * time.Millisecond)
	}
	rec := post(h, clientA, okBody)
	if rec.Code != 429 {
		t.Fatalf("status %d, want 429", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"rate limit exceeded"}` {
		t.Errorf("body = %q", got)
	}
	ra, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || ra < 1 || ra > 60 {
		t.Errorf("Retry-After = %q, want whole number 1..60", rec.Header().Get("Retry-After"))
	}
	if ra != 60 { // 0.5s elapsed of 60s -> 59.5s left -> rounds up to 60
		t.Errorf("Retry-After = %d, want 60 (rounded up)", ra)
	}
	if got := rec.Header().Get("X-RateLimit-Remaining"); got != "0" {
		t.Errorf("Remaining = %q, want 0", got)
	}
	if got := rec.Header().Get("X-RateLimit-Limit"); got != "5" {
		t.Errorf("Limit = %q, want 5", got)
	}
	list := get(h, clientA, "/notes")
	if n := strings.Count(list.Body.String(), `"id"`); n != 5 {
		t.Errorf("GET /notes lists %d notes, want 5", n)
	}
}

func TestAC2_RetryAfterIsAtLeastOne(t *testing.T) {
	h, clk, _ := newTestServer(1, 10*time.Second)
	post(h, clientA, okBody)
	clk.Advance(10*time.Second - time.Millisecond)
	rec := post(h, clientA, okBody)
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("status %d Retry-After %q, want 429 and 1", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestAC3_WindowResetAllowsNextRequest(t *testing.T) {
	h, clk, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 6; i++ {
		post(h, clientA, okBody)
	}
	clk.Advance(60 * time.Second) // window has ended
	rec := post(h, clientA, okBody)
	if rec.Code != 201 {
		t.Fatalf("status %d, want 201", rec.Code)
	}
	if got := rec.Header().Get("X-RateLimit-Remaining"); got != "4" {
		t.Errorf("Remaining = %q, want 4", got)
	}
}

func TestAC3_WindowIsFixedNotSliding(t *testing.T) {
	h, clk, _ := newTestServer(2, 10*time.Second)
	post(h, clientA, okBody) // window starts here
	clk.Advance(9 * time.Second)
	post(h, clientA, okBody)
	clk.Advance(2 * time.Second) // 11s after first request: new window
	if rec := post(h, clientA, okBody); rec.Code != 201 || rec.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("status %d remaining %q", rec.Code, rec.Header().Get("X-RateLimit-Remaining"))
	}
}

func TestAC3_ExpiredEntriesAreRemoved(t *testing.T) {
	_, clk, l := newTestServer(5, 60*time.Second)
	for i := 0; i < 100; i++ {
		l.Allow(fmt.Sprintf("10.0.0.%d", i))
	}
	if l.Len() != 100 {
		t.Fatalf("Len = %d, want 100", l.Len())
	}
	clk.Advance(61 * time.Second)
	l.Allow("192.0.2.99")
	if l.Len() != 1 {
		t.Fatalf("Len = %d after expiry, want 1", l.Len())
	}
}

func TestAC4_LimitsArePerClient(t *testing.T) {
	h, _, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 6; i++ {
		post(h, clientA, okBody)
	}
	if rec := post(h, clientA, okBody); rec.Code != 429 {
		t.Fatalf("A status %d, want 429", rec.Code)
	}
	if rec := post(h, "198.51.100.7:5000", okBody); rec.Code != 201 {
		t.Fatalf("B status %d, want 201", rec.Code)
	}
}

func TestAC4_SameIPDifferentPortsIsOneClient(t *testing.T) {
	h, _, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 5; i++ {
		if rec := post(h, fmt.Sprintf("203.0.113.1:%d", 5000+i), okBody); rec.Code != 201 {
			t.Fatalf("request %d status %d", i+1, rec.Code)
		}
	}
	if rec := post(h, "203.0.113.1:6000", okBody); rec.Code != 429 {
		t.Fatalf("status %d, want 429", rec.Code)
	}
}

func TestAC4_IPv6AndForwardedForIgnored(t *testing.T) {
	h, _, _ := newTestServer(1, 60*time.Second)
	post(h, "[2001:db8::1]:4000", okBody)
	req := httptest.NewRequest("POST", "/notes", strings.NewReader(okBody))
	req.RemoteAddr = "[2001:db8::1]:4001"
	req.Header.Set("X-Forwarded-For", "9.9.9.9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 429 {
		t.Fatalf("status %d, want 429", rec.Code)
	}
}

func TestAC5_ReadEndpointsAreNotLimited(t *testing.T) {
	h, _, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 7; i++ {
		post(h, clientA, okBody)
	}
	for _, path := range []string{"/notes", "/healthz"} {
		for i := 0; i < 20; i++ {
			rec := get(h, clientA, path)
			if rec.Code != 200 {
				t.Fatalf("GET %s #%d status %d", path, i+1, rec.Code)
			}
			for k := range rec.Header() {
				if strings.HasPrefix(k, "X-Ratelimit-") || strings.HasPrefix(k, "X-RateLimit-") {
					t.Fatalf("GET %s has header %s", path, k)
				}
			}
		}
	}
}

func TestAC6_InvalidRequestsCount(t *testing.T) {
	h, _, _ := newTestServer(5, 60*time.Second)
	for i := 0; i < 5; i++ {
		rec := post(h, clientA, "")
		if rec.Code != 400 {
			t.Fatalf("request %d status %d, want 400", i+1, rec.Code)
		}
		if rec.Header().Get("X-RateLimit-Remaining") != strconv.Itoa(4-i) {
			t.Errorf("request %d Remaining = %q", i+1, rec.Header().Get("X-RateLimit-Remaining"))
		}
	}
	if rec := post(h, clientA, okBody); rec.Code != 429 {
		t.Fatalf("status %d, want 429", rec.Code)
	}
}

func TestAC7_ConfiguredLimitAndWindow(t *testing.T) {
	env := map[string]string{"RATE_LIMIT": "2", "RATE_WINDOW": "10s"}
	limit, window, err := loadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	clk := newClock()
	h := NewServerWithLimiter(&Store{}, NewLimiter(limit, window, clk.Now))
	post(h, clientA, okBody)
	post(h, clientA, okBody)
	rec := post(h, clientA, okBody)
	if rec.Code != 429 {
		t.Fatalf("status %d, want 429", rec.Code)
	}
	if ra, _ := strconv.Atoi(rec.Header().Get("Retry-After")); ra < 1 || ra > 10 {
		t.Errorf("Retry-After = %q, want 1..10", rec.Header().Get("Retry-After"))
	}
	if rec.Header().Get("X-RateLimit-Limit") != "2" {
		t.Errorf("Limit = %q, want 2", rec.Header().Get("X-RateLimit-Limit"))
	}
}

func TestAC7_ConfigDefaults(t *testing.T) {
	limit, window, err := loadConfig(func(string) string { return "" })
	if err != nil || limit != 5 || window != 60*time.Second {
		t.Fatalf("got %d %v %v", limit, window, err)
	}
}

func TestAC7_InvalidConfigExitsWithoutListening(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "notes-api")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cases := []struct {
		env  []string
		want string
	}{
		{[]string{"RATE_LIMIT=0"}, "invalid RATE_LIMIT"},
		{[]string{"RATE_LIMIT=abc"}, "invalid RATE_LIMIT"},
		{[]string{"RATE_LIMIT=-3"}, "invalid RATE_LIMIT"},
		{[]string{"RATE_WINDOW=abc"}, "invalid RATE_WINDOW"},
		{[]string{"RATE_WINDOW=0s"}, "invalid RATE_WINDOW"},
		{[]string{"RATE_WINDOW=-5s"}, "invalid RATE_WINDOW"},
	}
	for _, c := range cases {
		cmd := exec.Command(bin)
		cmd.Env = append(os.Environ(), append(c.env, "PORT=0")...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		done := make(chan error, 1)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%v: exit status 0, want non-zero", c.env)
			}
			if !strings.Contains(stderr.String(), c.want) {
				t.Errorf("%v: stderr %q lacks %q", c.env, stderr.String(), c.want)
			}
			if strings.Contains(stderr.String(), "listening") {
				t.Errorf("%v: server started listening", c.env)
			}
		case <-time.After(5 * time.Second):
			cmd.Process.Kill()
			t.Errorf("%v: process did not exit", c.env)
		}
	}
}

func TestAC8_ConcurrentRequestsExactlyFiveSucceed(t *testing.T) {
	h, _, _ := newTestServer(5, 60*time.Second)
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	start := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			rec := post(h, clientA, okBody)
			mu.Lock()
			codes[rec.Code]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	if codes[201] != 5 || codes[429] != 15 {
		t.Fatalf("codes = %v, want 5x201 and 15x429", codes)
	}
	list := get(h, clientA, "/notes")
	if n := strings.Count(list.Body.String(), `"id"`); n != 5 {
		t.Errorf("stored %d notes, want 5", n)
	}
}
