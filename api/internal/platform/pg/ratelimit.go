package pgplatform

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RateLimitStore persists fixed-window rate-limit counters in PostgreSQL
// so limits are shared across API replicas and survive restarts.
type RateLimitStore struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewRateLimitStore builds a PostgreSQL-backed store and runs periodic cleanup until ctx ends.
func NewRateLimitStore(ctx context.Context, pool *pgxpool.Pool, cleanupInterval time.Duration) *RateLimitStore {
	s := &RateLimitStore{pool: pool, now: time.Now}
	if cleanupInterval > 0 {
		go s.cleanupLoop(ctx, cleanupInterval)
	}
	return s
}

func (s *RateLimitStore) cleanupLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, _ = s.Cleanup(cleanCtx)
			cancel()
		}
	}
}

// Cleanup deletes expired buckets and returns the number of removed rows.
func (s *RateLimitStore) Cleanup(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM rate_limit_buckets WHERE reset_at <= $1", s.now().UTC())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Check evaluates (and optionally increments) the bucket atomically.
func (s *RateLimitStore) Check(ctx context.Context, key, ip string, window time.Duration, limit int, consume bool) (bool, int, int, error) {
	now := s.now().UTC()
	if !consume {
		var hits int
		var resetAt time.Time
		err := s.pool.QueryRow(ctx,
			"SELECT hits, reset_at FROM rate_limit_buckets WHERE bucket_key = $1 AND ip = $2",
			key, ip,
		).Scan(&hits, &resetAt)
		if IsNoRows(err) || (err == nil && !now.Before(resetAt)) {
			return true, limit, 0, nil
		}
		if err != nil {
			return false, 0, 0, err
		}
		if hits >= limit {
			return false, 0, retryAfterSeconds(resetAt, now), nil
		}
		return true, max(0, limit-hits), 0, nil
	}

	hits, resetAt, err := s.increment(ctx, key, ip, now, window, limit)
	if err != nil {
		return false, 0, 0, err
	}
	if hits > limit {
		return false, 0, retryAfterSeconds(resetAt, now), nil
	}
	return true, max(0, limit-hits), 0, nil
}

// RecordFailure increments the bucket for skipSuccessful limiters.
func (s *RateLimitStore) RecordFailure(ctx context.Context, key, ip string, window time.Duration, limit int) error {
	_, _, err := s.increment(ctx, key, ip, s.now().UTC(), window, limit)
	return err
}

func (s *RateLimitStore) increment(ctx context.Context, key, ip string, now time.Time, window time.Duration, limit int) (int, time.Time, error) {
	var hits int
	var resetAt time.Time
	// Cap hits at limit+1 to avoid int32 overflow under sustained abuse.
	err := s.pool.QueryRow(ctx, `
		INSERT INTO rate_limit_buckets (bucket_key, ip, hits, reset_at)
		VALUES ($1, $2, 1, $3)
		ON CONFLICT (bucket_key, ip) DO UPDATE
		SET hits = CASE
		      WHEN rate_limit_buckets.reset_at <= $4 THEN 1
		      ELSE LEAST(rate_limit_buckets.hits + 1, $5)
		    END,
		    reset_at = CASE
		      WHEN rate_limit_buckets.reset_at <= $4 THEN $3
		      ELSE rate_limit_buckets.reset_at
		    END
		RETURNING hits, reset_at
	`, key, ip, now.Add(window), now, limit+1).Scan(&hits, &resetAt)
	return hits, resetAt, err
}

func retryAfterSeconds(resetAt, now time.Time) int {
	return max(1, int(math.Ceil(resetAt.Sub(now).Seconds())))
}
