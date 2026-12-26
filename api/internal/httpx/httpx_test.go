package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRLBucket struct {
	hits    int
	resetAt time.Time
}

type fakeRLStore struct {
	mu      sync.Mutex
	buckets map[string]fakeRLBucket
}

func (f *fakeRLStore) Check(_ context.Context, key, ip string, window time.Duration, limit int, consume bool) (bool, int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	k := key + ":" + ip
	b, ok := f.buckets[k]
	if !ok || !now.Before(b.resetAt) {
		b = fakeRLBucket{resetAt: now.Add(window)}
	}
	if b.hits >= limit {
		return false, 0, 1, nil
	}
	if consume {
		b.hits++
	}
	f.buckets[k] = b
	return true, max(0, limit-b.hits), 0, nil
}

func (f *fakeRLStore) RecordFailure(_ context.Context, key, ip string, window time.Duration, limit int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	k := key + ":" + ip
	b, ok := f.buckets[k]
	if !ok || !now.Before(b.resetAt) {
		b = fakeRLBucket{resetAt: now.Add(window)}
	}
	b.hits = min(b.hits+1, limit+1)
	f.buckets[k] = b
	return nil
}

func TestClientIPTrustProxyRightToLeft(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.9, 10.0.0.2")

	if got := ClientIP(req, 0); got != "10.0.0.1" {
		t.Fatalf("trustProxy=0 got %s", got)
	}
	// Spoofed 1.1.1.1 must be ignored when 2 proxies sit in front of the API.
	if got := ClientIP(req, 2); got != "203.0.113.9" {
		t.Fatalf("trustProxy=2 got %s, want 203.0.113.9", got)
	}
	if got := ClientIP(req, 1); got != "10.0.0.2" {
		t.Fatalf("trustProxy=1 got %s, want 10.0.0.2", got)
	}
}

func TestRateLimiterSkipSuccessful(t *testing.T) {
	store := &fakeRLStore{buckets: make(map[string]fakeRLBucket)}
	rl := NewRateLimiter("signin", store, time.Minute, 2, true, 0, "limitado")
	h := rl.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ok") == "1" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}), false)

	for range 3 {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/signin?ok=1", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected successful calls not to consume limit, got %d", rec.Code)
		}
	}
	for range 2 {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/signin", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 before limit, got %d", rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/signin", nil))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "RATE_LIMITED") {
		t.Fatalf("expected 429 RATE_LIMITED, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestOriginCheckAndSessionRoundTrip(t *testing.T) {
	mw := OriginCheck([]string{"http://localhost:5173"}, false)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	bad := httptest.NewRequest(http.MethodPost, "/api/notes", nil)
	bad.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, bad)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "FORBIDDEN_ORIGIN") {
		t.Fatalf("expected 403 FORBIDDEN_ORIGIN, got %d %s", rec.Code, rec.Body.String())
	}

	sm := &SessionManager{Secret: []byte(strings.Repeat("k", 32)), MaxAge: time.Hour, IsProduction: true}
	w := httptest.NewRecorder()
	id := NewID()
	if err := sm.Issue(w, id, "student", 3); err != nil {
		t.Fatalf("issue failed: %v", err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", cookies)
	}
	claims, err := sm.Verify(cookies[0].Value)
	if err != nil || claims.Subject != id || claims.SessionVersion != 3 || claims.Role != "student" {
		t.Fatalf("unexpected verified claims: %+v err=%v", claims, err)
	}
}

func TestParseYouTubeIDAndPasswordPolicy(t *testing.T) {
	valid := []string{
		"dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"https://youtube.com/shorts/dQw4w9WgXcQ",
		"https://m.youtube.com/embed/dQw4w9WgXcQ",
		"https://youtube.com/live/dQw4w9WgXcQ",
	}
	for _, in := range valid {
		if id, ok := ParseYouTubeID(in); !ok || id != "dQw4w9WgXcQ" {
			t.Errorf("ParseYouTubeID(%q) = (%q, %v)", in, id, ok)
		}
	}
	for _, bad := range []string{"", "https://vimeo.com/12345678901", "javascript:alert(1)", "https://youtube.com/watch?v=short"} {
		if _, ok := ParseYouTubeID(bad); ok {
			t.Errorf("ParseYouTubeID(%q) should fail", bad)
		}
	}
	if !IsStrongPassword("Clave-Segura-2025") {
		t.Error("expected strong password to pass")
	}
	if IsStrongPassword("alllower123") || IsStrongPassword(strings.Repeat("Aa1", 25)) {
		t.Error("expected weak or >72-byte password to fail")
	}
	if !ValidEmail("ana@copernico.example") || ValidEmail("Ana <ana@copernico.example>") || ValidEmail("bad@localhost") {
		t.Error("unexpected email validation result")
	}
}
