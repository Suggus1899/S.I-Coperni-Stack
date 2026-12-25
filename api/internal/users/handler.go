package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"copernico-api/internal/config"
	"copernico-api/internal/httpx"
	"copernico-api/internal/platform/filetypes"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/platform/storage"
)

const (
	MaxDocumentsPerRequest = 5
	MaxDocumentsPerUser    = 20
	BcryptCost             = 10

	cleanUserCols = `id, email, role, status, personal_info, academic_profile, tutor_profile,
		student_profile, communication_settings, email_verified, last_login,
		created_by, updated_by, deleted_at, created_at, updated_at`
)

// Handler serves /api/users/* routes including private avatar and document endpoints.
type Handler struct {
	Pool         *pgxpool.Pool
	Storage      storage.Storage
	IsProduction bool
}

// NewHandler creates a users Handler. Storage may be nil when unconfigured (returns 503).
func NewHandler(pool *pgxpool.Pool, s storage.Storage, isProduction bool) *Handler {
	return &Handler{Pool: pool, Storage: s, IsProduction: isProduction}
}

func (h *Handler) requireStorage() (storage.Storage, error) {
	if h.Storage == nil {
		return nil, storage.ErrNotConfigured
	}
	return h.Storage, nil
}

// ScanCleanUser decodes the standard cleanUserCols row into User.
func ScanCleanUser(row pgx.Row) (User, error) {
	var u User
	var piRaw, apRaw, tpRaw, spRaw, csRaw []byte
	err := row.Scan(
		&u.ID, &u.Email, &u.Role, &u.Status, &piRaw, &apRaw, &tpRaw,
		&spRaw, &csRaw, &u.EmailVerified, &u.LastLogin,
		&u.CreatedBy, &u.UpdatedBy, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return User{}, err
	}
	decodeOpt(piRaw, &u.PersonalInfo)
	decodeOpt(apRaw, &u.AcademicProfile)
	decodeOpt(tpRaw, &u.TutorProfile)
	decodeOpt(spRaw, &u.StudentProfile)
	decodeOpt(csRaw, &u.CommunicationSettings)
	return u, nil
}

// ApplyProfilePatch merges validated section maps into users JSONB columns atomically.
func ApplyProfilePatch(ctx context.Context, db pgplatform.DBTX, targetID, actorID string, patch ProfilePatch, now time.Time) (User, error) {
	sets := []string{"updated_by = $1", "updated_at = $2"}
	args := []any{actorID, now}
	addMerge := func(col string, val map[string]any) {
		if len(val) == 0 {
			return
		}
		raw, _ := json.Marshal(val)
		args = append(args, raw)
		sets = append(sets, fmt.Sprintf("%s = COALESCE(%s, '{}'::jsonb) || $%d::jsonb", col, col, len(args)))
	}
	addMerge("personal_info", patch.PersonalInfo)
	addMerge("academic_profile", patch.AcademicProfile)
	addMerge("student_profile", patch.StudentProfile)
	addMerge("tutor_profile", patch.TutorProfile)
	addMerge("communication_settings", patch.CommunicationSettings)

	args = append(args, targetID)
	q := fmt.Sprintf(
		"UPDATE users SET %s WHERE id = $%d AND status <> 'deleted' RETURNING %s",
		strings.Join(sets, ", "), len(args), cleanUserCols,
	)
	return ScanCleanUser(db.QueryRow(ctx, q, args...))
}

// InsertUser persists a new user row.
func InsertUser(ctx context.Context, db pgplatform.DBTX, u User) error {
	_, err := db.Exec(ctx, `
		INSERT INTO users (
			id, email, password, role, status, personal_info, academic_profile,
			tutor_profile, student_profile, communication_settings, email_verified,
			created_by, updated_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`,
		u.ID, u.Email, u.Password, u.Role, u.Status,
		marshalJSON(u.PersonalInfo, "{}"), marshalOptJSON(u.AcademicProfile),
		marshalOptJSON(u.TutorProfile), marshalOptJSON(u.StudentProfile),
		marshalJSON(u.CommunicationSettings, "{}"), u.EmailVerified,
		u.CreatedBy, u.UpdatedBy, u.CreatedAt, u.UpdatedAt,
	)
	return err
}

// LoadPrincipal satisfies httpx.UserLoader for AuthMiddleware.
func (h *Handler) LoadPrincipal(ctx context.Context, id string, sessionVersion int) (*httpx.Principal, error) {
	var p httpx.Principal
	var sv int
	var piRaw, spRaw []byte
	err := h.Pool.QueryRow(ctx, `
		SELECT id, email, role, status, session_version, personal_info, student_profile
		FROM users WHERE id = $1
	`, id).Scan(&p.ID, &p.Email, &p.Role, &p.Status, &sv, &piRaw, &spRaw)
	if pgplatform.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if sv != sessionVersion {
		return nil, nil
	}
	p.IDHex = p.ID
	var pi *PersonalInfo
	decodeOpt(piRaw, &pi)
	if pi != nil {
		p.FirstName = pi.FirstName
		p.LastName = pi.LastName
	}
	var sp *StudentProfile
	decodeOpt(spRaw, &sp)
	if sp != nil {
		p.EnrolledCourses = sp.EnrolledCourses
	}
	return &p, nil
}

// Register mounts authenticated /api/users routes onto mux.
func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	wrap := func(roles []string, fn http.HandlerFunc) http.Handler {
		if len(roles) > 0 {
			return auth(httpx.RequireRole(h.IsProduction, roles...)(fn))
		}
		return auth(fn)
	}

	mux.Handle("GET /api/users/profile", wrap(nil, h.GetProfile))
	mux.Handle("PUT /api/users/profile", wrap(nil, h.UpdateProfile))
	mux.Handle("POST /api/users/profile/avatar", wrap(nil, h.UploadAvatar))
	mux.Handle("DELETE /api/users/profile/avatar", wrap(nil, h.DeleteAvatar))
	mux.Handle("GET /api/users/profile/documents", wrap(nil, h.ListDocuments))
	mux.Handle("POST /api/users/profile/documents", wrap(nil, h.UploadDocuments))
	mux.Handle("GET /api/users/profile/documents/{docId}/download", wrap(nil, h.DownloadDocument))
	mux.Handle("PATCH /api/users/profile/documents/{docId}", wrap(nil, h.UpdateDocument))
	mux.Handle("DELETE /api/users/profile/documents/{docId}", wrap(nil, h.DeleteDocument))
	mux.Handle("GET /api/users/available-educators", wrap([]string{"student"}, h.AvailableEducators))

	mux.Handle("GET /api/users", wrap([]string{"admin", "tutor", "student"}, h.List))
	mux.Handle("POST /api/users", wrap([]string{"admin"}, h.Create))
	mux.Handle("GET /api/users/{id}/avatar", wrap(nil, h.GetAvatar))
	mux.Handle("GET /api/users/{id}", wrap([]string{"admin"}, h.GetByID))
	mux.Handle("PUT /api/users/{id}", wrap(nil, h.Update))
	mux.Handle("DELETE /api/users/{id}", wrap([]string{"admin"}, h.Delete))
}

func (h *Handler) findCleanUser(ctx context.Context, id string) (*User, error) {
	u, err := ScanCleanUser(h.Pool.QueryRow(ctx, "SELECT "+cleanUserCols+" FROM users WHERE id = $1", id))
	if pgplatform.IsNoRows(err) || (err == nil && u.Status == "deleted") {
		return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (h *Handler) listTutorDirectory(w http.ResponseWriter, r *http.Request, defaultLimit int) {
	page, limit := httpx.ParsePagination(r, defaultLimit, 100)
	const where = `WHERE role = 'tutor' AND status = 'active' AND COALESCE((tutor_profile->>'available')::boolean, true) <> false`
	var total int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM users "+where).Scan(&total); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	rows, err := h.Pool.Query(r.Context(), `
		SELECT id, email, role, personal_info, academic_profile, tutor_profile, created_at, updated_at
		FROM users `+where+`
		ORDER BY created_at DESC LIMIT $1 OFFSET $2
	`, limit, (page-1)*limit)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()

	items := make([]DirectoryEntry, 0)
	for rows.Next() {
		var e DirectoryEntry
		var piRaw, apRaw, tpRaw []byte
		if err := rows.Scan(&e.ID, &e.Email, &e.Role, &piRaw, &apRaw, &tpRaw, &e.CreatedAt, &e.UpdatedAt); err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		// DirectoryPerson intentionally strips private fields (phone, address, city, country).
		decodeOpt(piRaw, &e.PersonalInfo)
		decodeOpt(apRaw, &e.AcademicProfile)
		decodeOpt(tpRaw, &e.TutorProfile)
		items = append(items, e)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"data":       items,
		"pagination": httpx.NewPagination(page, limit, total),
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	user, _ := httpx.UserFromContext(r.Context())
	if user.Role != "admin" {
		h.listTutorDirectory(w, r, 10)
		return
	}
	page, limit := httpx.ParsePagination(r, 10, 100)
	conds := []string{"status <> 'deleted'"}
	args := []any{}
	if role := r.URL.Query().Get("role"); role != "" {
		args = append(args, role)
		conds = append(conds, fmt.Sprintf("role = $%d", len(args)))
	}
	if status := r.URL.Query().Get("status"); status != "" {
		args = append(args, status)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	where := "WHERE " + strings.Join(conds, " AND ")
	var total int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM users "+where, args...).Scan(&total); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM users %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d", cleanUserCols, where, len(args)-1, len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()

	items := make([]User, 0)
	for rows.Next() {
		u, err := ScanCleanUser(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		items = append(items, u)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"data":       items,
		"pagination": httpx.NewPagination(page, limit, total),
	})
}

func (h *Handler) AvailableEducators(w http.ResponseWriter, r *http.Request) {
	h.listTutorDirectory(w, r, 50)
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.ParseObjectID(r.PathValue("id"), "User ID")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	u, err := h.findCleanUser(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, u)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var dto CreateUserDTO
	if err := httpx.DecodeJSON(w, r, &dto, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if err := ValidateCreateUser(&dto, true); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), BcryptCost)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	now := time.Now().UTC()
	u := User{
		ID:       httpx.NewID(),
		Email:    dto.Email,
		Password: string(hash),
		Role:     dto.Role,
		Status:   "active",
		PersonalInfo: &PersonalInfo{
			FirstName: dto.PersonalInfo.FirstName,
			LastName:  dto.PersonalInfo.LastName,
			Phone:     dto.PersonalInfo.Phone,
		},
		CommunicationSettings: &CommunicationSettings{AllowNotifications: ptr(true), EmailNotifications: ptr(true)},
		CreatedBy:             &actor.ID,
		UpdatedBy:             &actor.ID,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if dto.Role == "student" && dto.StudentProfile != nil {
		u.StudentProfile = &StudentProfile{StudentID: dto.StudentProfile.StudentID}
	}
	if dto.Role == "tutor" && dto.TutorProfile != nil {
		u.TutorProfile = &TutorProfile{Specialties: dto.TutorProfile.Specialties}
	}
	if err := InsertUser(r.Context(), h.Pool, u); err != nil {
		if pgplatform.IsDuplicateKey(err) {
			httpx.WriteError(w, r, httpx.NewError(http.StatusConflict, "CONFLICT", "The user already exists"), h.IsProduction)
			return
		}
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"success": true, "message": "User created successfully", "data": u})
}

func (h *Handler) GetProfile(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	u, err := h.findCleanUser(r.Context(), actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, u)
}

func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	h.applyProfileUpdate(w, r, actor.ID, actor.ID)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if actor.Role != "admin" && actor.ID != id {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No tienes permisos para este recurso"), h.IsProduction)
		return
	}
	h.applyProfileUpdate(w, r, id, actor.ID)
}

func (h *Handler) applyProfileUpdate(w http.ResponseWriter, r *http.Request, targetID, actorID string) {
	var dto ProfileUpdateDTO
	if err := httpx.DecodeJSON(w, r, &dto, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	patch, err := ValidateAndBuildProfilePatch(dto)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	updated, err := ApplyProfilePatch(r.Context(), h.Pool, targetID, actorID, patch, time.Now().UTC())
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Profile updated successfully", "data": updated})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	now := time.Now().UTC()
	deleted, err := ScanCleanUser(h.Pool.QueryRow(r.Context(), `
		UPDATE users
		SET status = 'deleted', deleted_at = $1, updated_by = $2, updated_at = $1, session_version = session_version + 1
		WHERE id = $3
		RETURNING `+cleanUserCols, now, actor.ID, id))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "User deleted successfully", "data": deleted})
}

// --- Avatar & private documents ---

func avatarPath(userID string) string { return "/api/users/" + userID + "/avatar" }

func (h *Handler) UploadAvatar(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	store, err := h.requireStorage()
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, config.AvatarMaxBytes+64*1024)
	if err := r.ParseMultipartForm(config.AvatarMaxBytes + 64*1024); err != nil {
		httpx.WriteError(w, r, uploadError(err, config.AvatarMaxBytes), h.IsProduction)
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "No se proporcionó ninguna imagen"), h.IsProduction)
		return
	}
	defer file.Close()
	buf, err := io.ReadAll(io.LimitReader(file, config.AvatarMaxBytes+1))
	if err != nil || int64(len(buf)) > config.AvatarMaxBytes {
		httpx.WriteError(w, r, httpx.NewError(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "El archivo supera el tamaño máximo de 2 MB"), h.IsProduction)
		return
	}
	kind, err := filetypes.Identify(header.Filename, buf, filetypes.ImageExtensions)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}

	var prevKey string
	if err := h.Pool.QueryRow(r.Context(), "SELECT avatar_key FROM users WHERE id = $1", actor.ID).Scan(&prevKey); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado"), h.IsProduction)
		return
	}

	key := filetypes.BuildObjectKey("avatars", kind.Ext, actor.IDHex)
	if err := store.Upload(r.Context(), key, buf, kind.Mime); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	path := avatarPath(actor.IDHex)
	if _, err := h.Pool.Exec(r.Context(), `
		UPDATE users
		SET personal_info = jsonb_set(COALESCE(personal_info, '{}'::jsonb), '{avatar}', to_jsonb($1::text), true),
		    avatar_key = $2, updated_by = $3, updated_at = $4
		WHERE id = $3
	`, path, key, actor.ID, time.Now().UTC()); err != nil {
		storage.RemoveQuietly(r.Context(), store, []string{key})
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if prevKey != "" {
		storage.RemoveQuietly(r.Context(), store, []string{prevKey})
	}
	u, err := h.findCleanUser(r.Context(), actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Avatar actualizado exitosamente",
		"data":    map[string]any{"avatar": path, "user": u},
	})
}

func (h *Handler) GetAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var avatarKey, status string
	err = h.Pool.QueryRow(r.Context(), "SELECT avatar_key, status FROM users WHERE id = $1", id).Scan(&avatarKey, &status)
	if pgplatform.IsNoRows(err) || avatarKey == "" || status == "deleted" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "El usuario no tiene avatar"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	store, err := h.requireStorage()
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	signed, err := store.CreateSignedURL(r.Context(), avatarKey, storage.SignedURLOptions{})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	http.Redirect(w, r, signed, http.StatusFound)
}

func (h *Handler) DeleteAvatar(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	store, err := h.requireStorage()
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var avatarKey string
	if err := h.Pool.QueryRow(r.Context(), "SELECT avatar_key FROM users WHERE id = $1", actor.ID).Scan(&avatarKey); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado"), h.IsProduction)
		return
	}
	if avatarKey == "" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "El usuario no tiene avatar para eliminar"), h.IsProduction)
		return
	}
	if _, err := h.Pool.Exec(r.Context(), `
		UPDATE users
		SET personal_info = COALESCE(personal_info, '{}'::jsonb) - 'avatar',
		    avatar_key = '', updated_by = $1, updated_at = $2
		WHERE id = $1
	`, actor.ID, time.Now().UTC()); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	storage.RemoveQuietly(r.Context(), store, []string{avatarKey})
	u, err := h.findCleanUser(r.Context(), actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Avatar eliminado exitosamente", "data": u})
}

func (h *Handler) getOwnDocuments(ctx context.Context, db pgplatform.DBTX, userID string, forUpdate bool) ([]Document, error) {
	q := "SELECT documents FROM users WHERE id = $1"
	if forUpdate {
		q += " FOR UPDATE"
	}
	var raw []byte
	err := db.QueryRow(ctx, q, userID).Scan(&raw)
	if pgplatform.IsNoRows(err) {
		return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Usuario no encontrado")
	}
	if err != nil {
		return nil, err
	}
	docs := make([]Document, 0)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &docs); err != nil {
			return nil, err
		}
	}
	return docs, nil
}

func (h *Handler) findOwnDocument(ctx context.Context, userID, docID string) (*Document, error) {
	docs, err := h.getOwnDocuments(ctx, h.Pool, userID, false)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		if docs[i].ID == docID {
			return &docs[i], nil
		}
	}
	return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Documento no encontrado")
}

func (h *Handler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	docs, err := h.getOwnDocuments(r.Context(), h.Pool, actor.ID, false)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, map[string]any{"documents": docs})
}

func (h *Handler) UploadDocuments(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	store, err := h.requireStorage()
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	const maxReqBytes = int64(MaxDocumentsPerRequest)*config.DocumentMaxBytes + 256*1024
	r.Body = http.MaxBytesReader(w, r.Body, maxReqBytes)
	if err := r.ParseMultipartForm(maxReqBytes); err != nil {
		httpx.WriteError(w, r, uploadError(err, config.DocumentMaxBytes), h.IsProduction)
		return
	}
	headers := r.MultipartForm.File["documents"]
	if len(headers) == 0 {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "No se proporcionó ningún documento"), h.IsProduction)
		return
	}
	if len(headers) > MaxDocumentsPerRequest {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "INVALID_UPLOAD", "Subida no válida: revisa el nombre del campo y el número de archivos"), h.IsProduction)
		return
	}

	type pendingDoc struct {
		doc Document
		buf []byte
	}
	pending := make([]pendingDoc, 0, len(headers))
	now := time.Now().UTC()
	for _, fh := range headers {
		f, err := fh.Open()
		if err != nil {
			httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "INVALID_UPLOAD", "No se pudo procesar el archivo"), h.IsProduction)
			return
		}
		buf, readErr := io.ReadAll(io.LimitReader(f, config.DocumentMaxBytes+1))
		_ = f.Close()
		if readErr != nil || int64(len(buf)) > config.DocumentMaxBytes {
			httpx.WriteError(w, r, httpx.NewError(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "El archivo supera el tamaño máximo de 10 MB"), h.IsProduction)
			return
		}
		kind, err := filetypes.Identify(fh.Filename, buf, filetypes.DocumentExtensions)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		pending = append(pending, pendingDoc{
			doc: Document{
				ID:         httpx.NewID(),
				Name:       filetypes.ToDisplayName(fh.Filename, kind.Ext),
				Key:        filetypes.BuildObjectKey("documents", kind.Ext, actor.IDHex),
				MimeType:   kind.Mime,
				Size:       int64(len(buf)),
				Tags:       []string{},
				UploadedAt: now,
			},
			buf: buf,
		})
	}

	uploadedKeys := make([]string, 0, len(pending))
	entries := make([]Document, 0, len(pending))
	for _, p := range pending {
		if err := store.Upload(r.Context(), p.doc.Key, p.buf, p.doc.MimeType); err != nil {
			storage.RemoveQuietly(r.Context(), store, uploadedKeys)
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		uploadedKeys = append(uploadedKeys, p.doc.Key)
		entries = append(entries, p.doc)
	}

	docs, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) ([]Document, error) {
		current, err := h.getOwnDocuments(r.Context(), tx, actor.ID, true)
		if err != nil {
			return nil, err
		}
		if len(current)+len(entries) > MaxDocumentsPerUser {
			return nil, httpx.NewError(http.StatusUnprocessableEntity, "DOCUMENT_LIMIT_REACHED", fmt.Sprintf("Solo puedes tener %d documentos", MaxDocumentsPerUser))
		}
		updated := append(current, entries...)
		raw, _ := json.Marshal(updated)
		if _, err := tx.Exec(r.Context(), "UPDATE users SET documents = $1, updated_by = $2, updated_at = $3 WHERE id = $2", raw, actor.ID, now); err != nil {
			return nil, err
		}
		return updated, nil
	})
	if err != nil {
		storage.RemoveQuietly(r.Context(), store, uploadedKeys)
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"success": true, "message": "Documentos subidos correctamente", "data": map[string]any{"documents": docs}})
}

func (h *Handler) UpdateDocument(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	docID, err := httpx.ParseObjectID(r.PathValue("docId"), "docId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var dto UpdateDocumentDTO
	if err := httpx.DecodeJSON(w, r, &dto, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	cleanName, cleanTags, err := ValidateDocumentUpdate(dto)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	docs, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) ([]Document, error) {
		current, err := h.getOwnDocuments(r.Context(), tx, actor.ID, true)
		if err != nil {
			return nil, err
		}
		found := false
		for i := range current {
			if current[i].ID == docID {
				if cleanName != nil {
					current[i].Name = *cleanName
				}
				if cleanTags != nil {
					current[i].Tags = *cleanTags
				}
				found = true
				break
			}
		}
		if !found {
			return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Documento no encontrado")
		}
		raw, _ := json.Marshal(current)
		if _, err := tx.Exec(r.Context(), "UPDATE users SET documents = $1, updated_by = $2, updated_at = $3 WHERE id = $2", raw, actor.ID, time.Now().UTC()); err != nil {
			return nil, err
		}
		return current, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Documento actualizado", "data": map[string]any{"documents": docs}})
}

func (h *Handler) DeleteDocument(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	store, err := h.requireStorage()
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	docID, err := httpx.ParseObjectID(r.PathValue("docId"), "docId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	type delResult struct {
		key  string
		docs []Document
	}
	res, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (delResult, error) {
		current, err := h.getOwnDocuments(r.Context(), tx, actor.ID, true)
		if err != nil {
			return delResult{}, err
		}
		filtered := make([]Document, 0, len(current))
		removedKey := ""
		for _, d := range current {
			if d.ID == docID {
				removedKey = d.Key
				continue
			}
			filtered = append(filtered, d)
		}
		if removedKey == "" {
			return delResult{}, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Documento no encontrado")
		}
		raw, _ := json.Marshal(filtered)
		if _, err := tx.Exec(r.Context(), "UPDATE users SET documents = $1, updated_by = $2, updated_at = $3 WHERE id = $2", raw, actor.ID, time.Now().UTC()); err != nil {
			return delResult{}, err
		}
		return delResult{key: removedKey, docs: filtered}, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	storage.RemoveQuietly(r.Context(), store, []string{res.key})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Documento eliminado", "data": map[string]any{"documents": res.docs}})
}

func (h *Handler) DownloadDocument(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	docID, err := httpx.ParseObjectID(r.PathValue("docId"), "docId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	doc, err := h.findOwnDocument(r.Context(), actor.ID, docID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	store, err := h.requireStorage()
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	signed, err := store.CreateSignedURL(r.Context(), doc.Key, storage.SignedURLOptions{DownloadName: doc.Name})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	http.Redirect(w, r, signed, http.StatusFound)
}

func uploadError(err error, maxBytes int64) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		mb := maxBytes / (1024 * 1024)
		return httpx.NewError(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", fmt.Sprintf("El archivo supera el tamaño máximo de %d MB", mb))
	}
	return httpx.NewError(http.StatusBadRequest, "INVALID_UPLOAD", "Subida no válida: revisa el nombre del campo y el número de archivos")
}

func decodeOpt(raw []byte, dst any) {
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	_ = json.Unmarshal(raw, dst)
}

func marshalJSON(v any, fallback string) []byte {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}

func marshalOptJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return nil
	}
	return b
}

func ptr[T any](v T) *T { return &v }
