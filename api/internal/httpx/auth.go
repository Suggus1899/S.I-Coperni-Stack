package httpx

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	SessionCookie = "copernico_session"
	JWTIssuer     = "copernico-api"
	JWTAudience   = "copernico-web"
)

// SessionClaims mirrors the Express JWT payload (HS256, sub, sv, role, iss, aud).
type SessionClaims struct {
	SessionVersion int    `json:"sv"`
	Role           string `json:"role"`
	jwt.RegisteredClaims
}

// Principal represents the authenticated user attached to the request context.
type Principal struct {
	ID              string
	IDHex           string
	Email           string
	Role            string
	Status          string
	FirstName       string
	LastName        string
	EnrolledCourses []string
}

type principalKey struct{}

// UserFromContext returns the authenticated Principal if present.
func UserFromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}

// WithUser attaches principal to ctx (also useful in tests).
func WithUser(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// SessionManager issues, verifies, and clears HttpOnly session cookies.
type SessionManager struct {
	Secret       []byte
	MaxAge       time.Duration
	IsProduction bool
}

// Issue writes the signed session JWT into the HttpOnly cookie.
func (sm *SessionManager) Issue(w http.ResponseWriter, userID, role string, sessionVersion int) error {
	now := time.Now()
	claims := SessionClaims{
		SessionVersion: sessionVersion,
		Role:           role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    JWTIssuer,
			Audience:  jwt.ClaimStrings{JWTAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(sm.MaxAge)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(sm.Secret)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    signed,
		Path:     "/",
		MaxAge:   int(sm.MaxAge.Seconds()),
		HttpOnly: true,
		Secure:   sm.IsProduction,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// Clear expires the session cookie.
func (sm *SessionManager) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   sm.IsProduction,
		SameSite: http.SameSiteLaxMode,
	})
}

// Verify parses and validates the JWT signature, algorithm, issuer, audience, and expiry.
func (sm *SessionManager) Verify(raw string) (*SessionClaims, error) {
	var claims SessionClaims
	_, err := jwt.ParseWithClaims(
		raw,
		&claims,
		func(t *jwt.Token) (any, error) { return sm.Secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(JWTIssuer),
		jwt.WithAudience(JWTAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}
	if claims.Subject == "" {
		return nil, errors.New("missing subject")
	}
	return &claims, nil
}

// UserLoader resolves a user by ID and checks sessionVersion.
// Return nil, nil when the user does not exist or sessionVersion mismatches.
type UserLoader func(ctx context.Context, id string, sessionVersion int) (*Principal, error)

// AuthMiddleware validates the session cookie and attaches Principal to request context.
func (sm *SessionManager) AuthMiddleware(load UserLoader) func(http.Handler) http.Handler {
	invalid := func() *AppError {
		return NewError(http.StatusUnauthorized, "SESSION_INVALID", "Tu sesión no es válida o ha expirado. Inicia sesión nuevamente.")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookie)
			if err != nil || cookie.Value == "" {
				WriteError(w, r, NewError(http.StatusUnauthorized, "UNAUTHENTICATED", "Debes iniciar sesión para continuar."), sm.IsProduction)
				return
			}
			claims, err := sm.Verify(cookie.Value)
			if err != nil {
				WriteError(w, r, invalid(), sm.IsProduction)
				return
			}
			userID, err := ParseObjectID(claims.Subject, "userId")
			if err != nil {
				WriteError(w, r, invalid(), sm.IsProduction)
				return
			}
			principal, err := load(r.Context(), userID, claims.SessionVersion)
			if err != nil {
				WriteError(w, r, err, sm.IsProduction)
				return
			}
			if principal == nil {
				WriteError(w, r, invalid(), sm.IsProduction)
				return
			}
			if principal.Status != "active" {
				WriteError(w, r, NewError(http.StatusForbidden, "ACCOUNT_UNAVAILABLE", "Tu cuenta no está disponible. Contacta al administrador."), sm.IsProduction)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), principal)))
		})
	}
}

// RequireRole rejects requests whose authenticated user role is not in roles.
func RequireRole(isProduction bool, roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := UserFromContext(r.Context())
			if !ok {
				WriteError(w, r, NewError(http.StatusUnauthorized, "UNAUTHENTICATED", "Debes iniciar sesión"), isProduction)
				return
			}
			if len(roles) > 0 && !slices.Contains(roles, user.Role) {
				WriteError(w, r, NewError(http.StatusForbidden, "FORBIDDEN", "No tienes permisos para esta acción"), isProduction)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
