package server

import (
	"context"
	"net/http"
	"time"

	"copernico-api/internal/appointments"
	"copernico-api/internal/auth"
	"copernico-api/internal/config"
	"copernico-api/internal/httpx"
	"copernico-api/internal/messages"
	"copernico-api/internal/notes"
	"copernico-api/internal/notifications"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/platform/storage"
	"copernico-api/internal/users"
	"copernico-api/internal/videoprogress"
	"copernico-api/internal/videos"
)

// New builds the complete HTTP handler with middlewares, rate limiters, and domain routes.
func New(ctx context.Context, cfg config.Config, conn *pgplatform.Connection, store storage.Storage) http.Handler {
	mux := http.NewServeMux()
	sessions := &httpx.SessionManager{
		Secret:       []byte(cfg.JWTSecret),
		MaxAge:       cfg.SessionMaxAge,
		IsProduction: cfg.IsProduction,
	}

	rlStore := pgplatform.NewRateLimitStore(ctx, conn.Pool, 5*time.Minute)
	globalRL := httpx.NewRateLimiter("global", rlStore, 15*time.Minute, 1000, false, cfg.TrustProxy, "Demasiadas peticiones. Inténtalo más tarde.")
	limiters := auth.Limiters{
		Signin:    httpx.NewRateLimiter("signin", rlStore, 15*time.Minute, 20, true, cfg.TrustProxy, "Demasiados intentos de inicio de sesión. Inténtalo de nuevo más tarde."),
		Signup:    httpx.NewRateLimiter("signup", rlStore, time.Hour, 10, false, cfg.TrustProxy, "Demasiados registros desde esta dirección. Inténtalo más tarde."),
		Sensitive: httpx.NewRateLimiter("sensitive", rlStore, 15*time.Minute, 10, false, cfg.TrustProxy, "Demasiadas solicitudes de cambio sensible. Inténtalo más tarde."),
	}

	usersH := users.NewHandler(conn.Pool, store, cfg.IsProduction)
	authMW := sessions.AuthMiddleware(usersH.LoadPrincipal)

	auth.NewHandler(conn.Pool, sessions, limiters, cfg.IsProduction).Register(mux, authMW)
	usersH.Register(mux, authMW)
	notes.NewHandler(conn.Pool, cfg.IsProduction).Register(mux, authMW)
	appointments.NewHandler(conn.Pool, cfg.IsProduction).Register(mux, authMW)
	videos.NewHandler(conn.Pool, cfg.IsProduction).Register(mux, authMW)
	videoprogress.NewHandler(conn.Pool, cfg.IsProduction).Register(mux, authMW)
	notifications.NewHandler(conn.Pool, cfg.IsProduction).Register(mux, authMW)
	messages.NewHandler(conn.Pool, cfg.IsProduction).Register(mux, authMW)

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "status": "ok"})
	})
	mux.HandleFunc("GET /api/health/ready", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		ready := conn.Ping(pingCtx) == nil
		status, label := http.StatusOK, "ready"
		if !ready {
			status, label = http.StatusServiceUnavailable, "unavailable"
		}
		httpx.WriteJSON(w, status, map[string]any{"success": ready, "status": label})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"name": "copernico-api", "health": "/api/health"})
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	// Catch-all 404 matching the uniform API error envelope.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "No existe la ruta "+r.Method+" "+r.URL.Path+"."), cfg.IsProduction)
	})

	return httpx.Chain(
		mux,
		httpx.Recover(cfg.IsProduction),
		httpx.SecurityHeaders(cfg.IsProduction),
		httpx.CORS(cfg.FrontendOrigins),
		func(next http.Handler) http.Handler { return globalRL.Wrap(next, cfg.IsProduction) },
		httpx.OriginCheck(cfg.FrontendOrigins, cfg.IsProduction),
	)
}
