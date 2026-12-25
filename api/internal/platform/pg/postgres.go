package pgplatform

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"copernico-api/internal/config"
)

//go:embed schema.sql
var schemaSQL string

// DBTX is satisfied by both *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Connection groups the active PostgreSQL pool and database name.
type Connection struct {
	Pool *pgxpool.Pool
	Name string
}

// ExtractDBName parses the database name from a PostgreSQL URI, falling back to "copernico".
func ExtractDBName(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return "copernico"
	}
	name := strings.TrimPrefix(u.Path, "/")
	if idx := strings.Index(name, "/"); idx >= 0 {
		name = name[:idx]
	}
	if name == "" {
		return "copernico"
	}
	return name
}

// ReplaceDBName returns uri with its database path replaced by dbName.
func ReplaceDBName(uri, dbName string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("invalid postgres uri: %w", err)
	}
	u.Path = "/" + dbName
	return u.String(), nil
}

// Connect opens a pgxpool, verifies connectivity, and applies the idempotent SQL schema.
func Connect(ctx context.Context, uri, dbOverride string) (*Connection, error) {
	targetURI := uri
	if dbOverride != "" {
		var err error
		targetURI, err = ReplaceDBName(uri, dbOverride)
		if err != nil {
			return nil, err
		}
	}
	cfg, err := pgxpool.ParseConfig(targetURI)
	if err != nil {
		return nil, fmt.Errorf("configuración de PostgreSQL inválida (%s): %w", config.RedactURI(targetURI), err)
	}
	cfg.MaxConns = 15
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("no se pudo conectar a PostgreSQL (%s): %w", config.RedactURI(targetURI), err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("no se pudo conectar a PostgreSQL (%s): %w", config.RedactURI(targetURI), err)
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("error aplicando esquema PostgreSQL: %w", err)
	}
	return &Connection{Pool: pool, Name: ExtractDBName(targetURI)}, nil
}

// EnsureSchema creates all required tables and indexes idempotently.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schemaSQL)
	return err
}

// Close closes the underlying connection pool cleanly.
func (c *Connection) Close() {
	if c != nil && c.Pool != nil {
		c.Pool.Close()
	}
}

// Ping verifies PostgreSQL connectivity for readiness probes.
func (c *Connection) Ping(ctx context.Context) error {
	if c == nil || c.Pool == nil {
		return errors.New("postgres pool not initialized")
	}
	return c.Pool.Ping(ctx)
}

// WithTx executes fn inside a PostgreSQL transaction and returns its typed result.
func WithTx[T any](ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := pool.Begin(ctx)
	if err != nil {
		return zero, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	val, err := fn(tx)
	if err != nil {
		return zero, err
	}
	if err := tx.Commit(ctx); err != nil {
		return zero, fmt.Errorf("commit tx: %w", err)
	}
	return val, nil
}

// IsDuplicateKey reports whether err is PostgreSQL unique_violation (23505).
func IsDuplicateKey(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// IsNoRows reports pgx.ErrNoRows cleanly across packages.
func IsNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
