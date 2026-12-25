package httpx

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type bucket struct {
	count   int
	resetAt time.Time
}

// RateLimiter implements a fixed-window per-IP limiter matching express-rate-limit semantics.
type RateLimiter struct {
	mu             sync.Mutex
	buckets        map[string]bucket
	window         time.Duration
	limit          int
	skipSuccessful bool
	message        string
	trustProxy     int
	now            func() time.Time
}

// NewRateLimiter constructs a limiter and starts a background cleanup loop bound to ctx.
func NewRateLimiter(ctx context.Context, window time.Duration, limit int, skipSuccessful bool, trustProxy int, message string) *RateLimiter {
	rl := &RateLimiter{
		buckets:        make(map[string]bucket),
		window:         window,
		limit:          limit,
		skipSuccessful: skipSuccessful,
		message:        message,
		trustProxy:     trustProxy,
		now:            time.Now,
	}
	go rl.cleanupLoop(ctx)
	return rl
}

func (rl *RateLimiter) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(rl.window)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			rl.mu.Lock()
			for k, b := range rl.buckets {
				if !now.Before(b.resetAt) {
					delete(rl.buckets, k)
				}
			}
			rl.mu.Unlock()
		}
	}
}

func (rl *RateLimiter) check(ip string, consume bool) (allowed bool, remaining int, retryAfter int) {
	now := rl.now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[ip]
	if !ok || !now.Before(b.resetAt) {
		b = bucket{count: 0, resetAt: now.Add(rl.window)}
	}
	if b.count >= rl.limit {
		retry := max(1, int(b.resetAt.Sub(now).Seconds()))
		rl.buckets[ip] = b
		return false, 0, retry
	}
	if consume {
		b.count++
	}
	rl.buckets[ip] = b
	return true, max(0, rl.limit-b.count), 0
}

func (rl *RateLimiter) recordFailure(ip string) {
	now := rl.now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[ip]
	if !ok || !now.Before(b.resetAt) {
		b = bucket{count: 0, resetAt: now.Add(rl.window)}
	}
	b.count++
	rl.buckets[ip] = b
}

// Wrap applies the rate limit to next.
func (rl *RateLimiter) Wrap(next http.Handler, isProduction bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ClientIP(r, rl.trustProxy)
		allowed, remaining, retryAfter := rl.check(ip, !rl.skipSuccessful)
		w.Header().Set("RateLimit-Limit", strconv.Itoa(rl.limit))
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			WriteError(w, r, NewError(http.StatusTooManyRequests, "RATE_LIMITED", rl.message), isProduction)
			return
		}
		if !rl.skipSuccessful {
			next.ServeHTTP(w, r)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.status >= 400 {
			rl.recordFailure(ip)
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
