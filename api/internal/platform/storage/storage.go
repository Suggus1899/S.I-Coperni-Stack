package storage

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const DefaultSignedURLTTL = 300 * time.Second

// ErrNotConfigured is returned when private object storage credentials are absent.
var ErrNotConfigured = errors.New("storage not configured")

// SignedURLOptions customizes signed download URLs.
type SignedURLOptions struct {
	ExpiresIn    time.Duration
	DownloadName string
}

// Storage abstracts private object storage operations.
type Storage interface {
	Upload(ctx context.Context, key string, body []byte, contentType string) error
	CreateSignedURL(ctx context.Context, key string, opts SignedURLOptions) (string, error)
	Remove(ctx context.Context, keys []string) error
}

// RemoveQuietly removes objects after a DB write; failures only leave orphans and are logged.
func RemoveQuietly(ctx context.Context, s Storage, keys []string) {
	if s == nil || len(keys) == 0 {
		return
	}
	if err := s.Remove(ctx, keys); err != nil {
		slog.Warn("no se pudo eliminar archivo del almacenamiento", "error", err)
	}
}
