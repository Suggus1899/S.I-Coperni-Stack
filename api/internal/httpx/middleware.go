package httpx

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Recover catches panics and returns a clean 500 INTERNAL_ERROR JSON response.
func Recover(isProduction bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					WriteError(w, r, fmt.Errorf("panic recovered: %v", rec), isProduction)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders applies helmet-equivalent defaults and disables caching for /api/*.
func SecurityHeaders(isProduction bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "SAMEORIGIN")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			if isProduction {
				h.Set("Strict-Transport-Security", "max-age=15552000; includeSubDomains")
			}
			if strings.HasPrefix(r.URL.Path, "/api") {
				h.Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CORS permits configured frontend origins with credentials.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && slices.Contains(allowedOrigins, origin) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Add("Vary", "Origin")
				h.Set("Access-Control-Allow-Credentials", "true")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				h.Set("Access-Control-Max-Age", "600")
			}
			if r.Method == http.MethodOptions {
				if origin == "" || slices.Contains(allowedOrigins, origin) {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				WriteError(w, r, NewError(http.StatusForbidden, "FORBIDDEN_ORIGIN", "Origen no permitido."), true)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// OriginCheck rejects unsafe API methods whose Origin header is not allowed (CSRF defense-in-depth).
func OriginCheck(allowedOrigins []string, isProduction bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, "/api") || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			origin := r.Header.Get("Origin")
			if origin != "" && !slices.Contains(allowedOrigins, origin) {
				WriteError(w, r, NewError(http.StatusForbidden, "FORBIDDEN_ORIGIN", "Origen no permitido."), isProduction)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Chain wraps handler with middlewares from outermost (first) to innermost (last).
func Chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
