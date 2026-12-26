package httpx

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// RateLimitStore persists fixed-window rate-limit counters across requests and replicas.
type RateLimitStore interface {
	Check(ctx context.Context, key, ip string, window time.Duration, limit int, consume bool) (allowed bool, remaining int, retryAfter int, err error)
	RecordFailure(ctx context.Context, key, ip string, window time.Duration, limit int) error
}

// RateLimiter implements a fixed-window per-IP limiter backed by RateLimitStore.
type RateLimiter struct {
	key            string
	store          RateLimitStore
	window         time.Duration
	limit          int
	skipSuccessful bool
	message        string
	trustProxy     int
}

// NewRateLimiter constructs a limiter using the provided shared store.
func NewRateLimiter(key string, store RateLimitStore, window time.Duration, limit int, skipSuccessful bool, trustProxy int, message string) *RateLimiter {
	return &RateLimiter{
		key:            key,
		store:          store,
		window:         window,
		limit:          limit,
		skipSuccessful: skipSuccessful,
		message:        message,
		trustProxy:     trustProxy,
	}
}

// Wrap applies the rate limit to next.
func (rl *RateLimiter) Wrap(next http.Handler, isProduction bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ClientIP(r, rl.trustProxy)
		allowed, remaining, retryAfter, err := rl.store.Check(r.Context(), rl.key, ip, rl.window, rl.limit, !rl.skipSuccessful)
		if err != nil {
			WriteError(w, r, NewError(http.StatusServiceUnavailable, "RATE_LIMIT_UNAVAILABLE", "No se pudo validar el límite de peticiones."), isProduction)
			return
		}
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
			_ = rl.store.RecordFailure(r.Context(), rl.key, ip, rl.window, rl.limit)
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
