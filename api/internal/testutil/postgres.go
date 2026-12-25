package testutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pgplatform "copernico-api/internal/platform/pg"
)

// OpenTestPostgres creates an isolated *_test database from TEST_DATABASE_URL,
// applies the schema, and drops the database on cleanup.
func OpenTestPostgres(t *testing.T) *pgplatform.Connection {
	t.Helper()

	uri := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if uri == "" {
		t.Skip("integración PostgreSQL omitida: define TEST_DATABASE_URL (*_test)")
	}
	baseDB := pgplatform.ExtractDBName(uri)
	if !strings.HasSuffix(baseDB, "_test") && baseDB != "test" {
		t.Fatalf("TEST_DATABASE_URL debe usar una base terminada en _test, recibido: %q", baseDB)
	}

	adminURI, err := pgplatform.ReplaceDBName(uri, "postgres")
	if err != nil {
		t.Fatalf("replace db name: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	adminPool, err := pgxpool.New(ctx, adminURI)
	if err != nil {
		t.Fatalf("connect postgres admin: %v", err)
	}
	dbName := uniqueTestDB()
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		adminPool.Close()
		t.Fatalf("create test db %s: %v", dbName, err)
	}

	conn, err := pgplatform.Connect(ctx, uri, dbName)
	if err != nil {
		_, _ = adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
		adminPool.Close()
		t.Fatalf("connect test postgres: %v", err)
	}

	t.Cleanup(func() {
		conn.Close()
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = adminPool.Exec(cleanCtx, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
		adminPool.Close()
	})
	return conn
}

func uniqueTestDB() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("copernico_%s_test", hex.EncodeToString(b[:]))
}
