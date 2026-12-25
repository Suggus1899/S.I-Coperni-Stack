package auth

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"copernico-api/internal/httpx"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

const (
	maxLoginAttempts = 5
	lockDuration     = 30 * time.Minute

	cleanCols = `id, email, role, status, personal_info, academic_profile, tutor_profile,
		student_profile, communication_settings, email_verified, last_login,
		created_by, updated_by, deleted_at, created_at, updated_at`
)

var (
	refHashOnce sync.Once
	refHash     []byte
)

// referenceHash equalizes bcrypt cost when email does not exist or account is locked.
func getReferenceHash() []byte {
	refHashOnce.Do(func() {
		refHash, _ = bcrypt.GenerateFromPassword([]byte("copernico-reference-password"), users.BcryptCost)
	})
	return refHash
}

// Limiters groups auth-specific rate limiters.
type Limiters struct {
	Signin    *httpx.RateLimiter
	Signup    *httpx.RateLimiter
	Sensitive *httpx.RateLimiter
}

// Handler serves /api/auth/* routes.
type Handler struct {
	Pool         *pgxpool.Pool
	Sessions     *httpx.SessionManager
	Limiters     Limiters
	IsProduction bool
}

// NewHandler creates an auth Handler.
func NewHandler(pool *pgxpool.Pool, sessions *httpx.SessionManager, limiters Limiters, isProduction bool) *Handler {
	return &Handler{Pool: pool, Sessions: sessions, Limiters: limiters, IsProduction: isProduction}
}

// Register mounts /api/auth/* routes onto mux.
func (h *Handler) Register(mux *http.ServeMux, authMW func(http.Handler) http.Handler) {
	wrapLimit := func(rl *httpx.RateLimiter, next http.Handler) http.Handler {
		if rl == nil {
			return next
		}
		return rl.Wrap(next, h.IsProduction)
	}
	mux.Handle("POST /api/auth/signup", wrapLimit(h.Limiters.Signup, http.HandlerFunc(h.Signup)))
	mux.Handle("POST /api/auth/signin", wrapLimit(h.Limiters.Signin, http.HandlerFunc(h.Signin)))
	mux.HandleFunc("POST /api/auth/signout", h.Signout)
	mux.Handle("GET /api/auth/profile", authMW(http.HandlerFunc(h.Profile)))
	mux.Handle("PATCH /api/auth/profile", authMW(http.HandlerFunc(h.UpdateProfile)))
	mux.Handle("POST /api/auth/change-password", wrapLimit(h.Limiters.Sensitive, authMW(http.HandlerFunc(h.ChangePassword))))
	mux.Handle("POST /api/auth/change-email", wrapLimit(h.Limiters.Sensitive, authMW(http.HandlerFunc(h.ChangeEmail))))
	mux.Handle("POST /api/auth/deactivate", wrapLimit(h.Limiters.Sensitive, authMW(http.HandlerFunc(h.Deactivate))))
}

func invalidCredentials() *httpx.AppError {
	return httpx.NewError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Correo o contraseña incorrectos.")
}

func invalidCurrentPassword() *httpx.AppError {
	return httpx.NewError(http.StatusBadRequest, "INVALID_CURRENT_PASSWORD", "La contraseña actual no es correcta.")
}

func emailAlreadyRegistered() *httpx.AppError {
	return httpx.NewError(http.StatusConflict, "EMAIL_ALREADY_REGISTERED", "Ya existe una cuenta con ese correo.")
}

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var dto users.CreateUserDTO
	if err := httpx.DecodeJSON(w, r, &dto, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if err := users.ValidateCreateUser(&dto, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), users.BcryptCost)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	now := time.Now().UTC()
	allow := true
	u := users.User{
		ID:       httpx.NewID(),
		Email:    dto.Email,
		Password: string(hash),
		Role:     dto.Role,
		Status:   "active",
		PersonalInfo: &users.PersonalInfo{
			FirstName: dto.PersonalInfo.FirstName,
			LastName:  dto.PersonalInfo.LastName,
			Phone:     dto.PersonalInfo.Phone,
		},
		CommunicationSettings: &users.CommunicationSettings{AllowNotifications: &allow, EmailNotifications: &allow},
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if dto.Role == "student" && dto.StudentProfile != nil {
		u.StudentProfile = &users.StudentProfile{StudentID: dto.StudentProfile.StudentID}
	}
	if dto.Role == "tutor" && dto.TutorProfile != nil {
		u.TutorProfile = &users.TutorProfile{Specialties: dto.TutorProfile.Specialties}
	}
	if err := users.InsertUser(r.Context(), h.Pool, u); err != nil {
		if pgplatform.IsDuplicateKey(err) {
			httpx.WriteError(w, r, emailAlreadyRegistered(), h.IsProduction)
			return
		}
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if err := h.Sessions.Issue(w, u.ID, u.Role, u.SessionVersion); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusCreated, u)
}

func (h *Handler) Signin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	email := httpx.NormalizeEmail(body.Email)
	if !httpx.ValidEmail(email) || body.Password == "" {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "Correo o contraseña inválidos"}), h.IsProduction)
		return
	}

	var u users.User
	var piRaw, apRaw, tpRaw, spRaw, csRaw []byte
	err := h.Pool.QueryRow(r.Context(), `
		SELECT id, email, password, role, status, personal_info, academic_profile, tutor_profile,
		       student_profile, communication_settings, email_verified, last_login,
		       locked_until, session_version, created_by, updated_by, deleted_at, created_at, updated_at
		FROM users WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Email, &u.Password, &u.Role, &u.Status, &piRaw, &apRaw, &tpRaw,
		&spRaw, &csRaw, &u.EmailVerified, &u.LastLogin,
		&u.LockedUntil, &u.SessionVersion, &u.CreatedBy, &u.UpdatedBy, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	locked := err == nil && u.LockedUntil != nil && u.LockedUntil.After(time.Now())
	if pgplatform.IsNoRows(err) || locked {
		_ = bcrypt.CompareHashAndPassword(getReferenceHash(), []byte(body.Password))
		httpx.WriteError(w, r, invalidCredentials(), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	unmarshalOpt(piRaw, &u.PersonalInfo)
	unmarshalOpt(apRaw, &u.AcademicProfile)
	unmarshalOpt(tpRaw, &u.TutorProfile)
	unmarshalOpt(spRaw, &u.StudentProfile)
	unmarshalOpt(csRaw, &u.CommunicationSettings)

	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(body.Password)); err != nil {
		var attempts int
		if err := h.Pool.QueryRow(r.Context(), "UPDATE users SET login_attempts = login_attempts + 1 WHERE id = $1 RETURNING login_attempts", u.ID).Scan(&attempts); err == nil && attempts >= maxLoginAttempts {
			_, _ = h.Pool.Exec(r.Context(), "UPDATE users SET login_attempts = 0, locked_until = $1 WHERE id = $2", time.Now().UTC().Add(lockDuration), u.ID)
		}
		httpx.WriteError(w, r, invalidCredentials(), h.IsProduction)
		return
	}

	if u.Status != "active" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "ACCOUNT_UNAVAILABLE", "La cuenta no está disponible."), h.IsProduction)
		return
	}

	now := time.Now().UTC()
	_, _ = h.Pool.Exec(r.Context(), "UPDATE users SET login_attempts = 0, locked_until = NULL, last_login = $1, updated_at = $1 WHERE id = $2", now, u.ID)
	if err := h.Sessions.Issue(w, u.ID, u.Role, u.SessionVersion); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, u)
}

func (h *Handler) Signout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(httpx.SessionCookie); err == nil && cookie.Value != "" {
		if claims, err := h.Sessions.Verify(cookie.Value); err == nil {
			if id, err := httpx.ParseObjectID(claims.Subject, "userId"); err == nil {
				_, _ = h.Pool.Exec(r.Context(), "UPDATE users SET session_version = session_version + 1 WHERE id = $1 AND session_version = $2", id, claims.SessionVersion)
			}
		}
	}
	h.Sessions.Clear(w)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	u, err := users.ScanCleanUser(h.Pool.QueryRow(r.Context(), "SELECT "+cleanCols+" FROM users WHERE id = $1", actor.ID))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado."), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, u)
}

func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var dto users.ProfileUpdateDTO
	if err := httpx.DecodeJSON(w, r, &dto, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	patch, err := users.ValidateAndBuildProfilePatch(dto)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	updated, err := users.ApplyProfilePatch(r.Context(), h.Pool, actor.ID, actor.ID, patch, time.Now().UTC())
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado."), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, updated)
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if body.CurrentPassword == "" || !httpx.IsStrongPassword(body.NewPassword) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "newPassword", Message: httpx.PasswordPolicyMessage}), h.IsProduction)
		return
	}
	var currentHash, role string
	var sv int
	if err := h.Pool.QueryRow(r.Context(), "SELECT password, role, session_version FROM users WHERE id = $1", actor.ID).Scan(&currentHash, &role, &sv); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado."), h.IsProduction)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(body.CurrentPassword)); err != nil {
		httpx.WriteError(w, r, invalidCurrentPassword(), h.IsProduction)
		return
	}
	if body.NewPassword == body.CurrentPassword {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "PASSWORD_UNCHANGED", "La nueva contraseña debe ser distinta a la actual."), h.IsProduction)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), users.BcryptCost)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	updated, err := users.ScanCleanUser(h.Pool.QueryRow(r.Context(), `
		UPDATE users SET password = $1, updated_at = $2, session_version = session_version + 1
		WHERE id = $3 RETURNING `+cleanCols, string(hash), time.Now().UTC(), actor.ID))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if err := h.Sessions.Issue(w, actor.ID, role, sv+1); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, updated)
}

func (h *Handler) ChangeEmail(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewEmail        string `json:"newEmail"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	newEmail := httpx.NormalizeEmail(body.NewEmail)
	if body.CurrentPassword == "" || !httpx.ValidEmail(newEmail) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "newEmail", Message: "El correo no es válido"}), h.IsProduction)
		return
	}
	var currentHash, currentEmail, role string
	var sv int
	if err := h.Pool.QueryRow(r.Context(), "SELECT password, email, role, session_version FROM users WHERE id = $1", actor.ID).Scan(&currentHash, &currentEmail, &role, &sv); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado."), h.IsProduction)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(body.CurrentPassword)); err != nil {
		httpx.WriteError(w, r, invalidCurrentPassword(), h.IsProduction)
		return
	}
	if newEmail == currentEmail {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "EMAIL_UNCHANGED", "El nuevo correo es igual al actual."), h.IsProduction)
		return
	}
	updated, err := users.ScanCleanUser(h.Pool.QueryRow(r.Context(), `
		UPDATE users SET email = $1, updated_at = $2, session_version = session_version + 1
		WHERE id = $3 RETURNING `+cleanCols, newEmail, time.Now().UTC(), actor.ID))
	if err != nil {
		if pgplatform.IsDuplicateKey(err) {
			httpx.WriteError(w, r, emailAlreadyRegistered(), h.IsProduction)
			return
		}
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if err := h.Sessions.Issue(w, actor.ID, role, sv+1); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, updated)
}

func (h *Handler) Deactivate(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		CurrentPassword string `json:"currentPassword"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if body.CurrentPassword == "" {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "currentPassword", Message: "La contraseña actual es obligatoria"}), h.IsProduction)
		return
	}
	var currentHash string
	if err := h.Pool.QueryRow(r.Context(), "SELECT password FROM users WHERE id = $1", actor.ID).Scan(&currentHash); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado."), h.IsProduction)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(body.CurrentPassword)); err != nil {
		httpx.WriteError(w, r, invalidCurrentPassword(), h.IsProduction)
		return
	}
	if _, err := h.Pool.Exec(r.Context(), "UPDATE users SET status = 'inactive', updated_at = $1, session_version = session_version + 1 WHERE id = $2", time.Now().UTC(), actor.ID); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	h.Sessions.Clear(w)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

func unmarshalOpt(raw []byte, dst any) {
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	_ = json.Unmarshal(raw, dst)
}
