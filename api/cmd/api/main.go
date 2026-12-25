package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"copernico-api/internal/config"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/platform/storage"
	"copernico-api/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("no se pudo iniciar la API", "error", err)
		os.Exit(1)
	}
}

func run() error {
	_ = config.LoadDotEnv(".env")
	cfg, warnings, err := config.Build(os.Getenv)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		slog.Warn(w)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	connCtx, cancelConn := context.WithTimeout(ctx, 15*time.Second)
	conn, err := pgplatform.Connect(connCtx, cfg.DatabaseURL, "")
	cancelConn()
	if err != nil {
		return err
	}
	defer conn.Close()
	slog.Info("PostgreSQL conectado", "db", conn.Name)

	var store storage.Storage
	if cfg.SupabaseURL != "" && cfg.SupabaseServiceKey != "" {
		store = storage.NewSupabase(cfg.SupabaseURL, cfg.SupabaseServiceKey, cfg.SupabaseBucket, nil)
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           server.New(ctx, cfg, conn, store),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       65 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("API escuchando", "port", cfg.Port, "env", cfg.NodeEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("cerrando servidor")
	}

	shutCtx, cancelShut := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShut()
	return srv.Shutdown(shutCtx)
}
