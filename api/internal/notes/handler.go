package notes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"copernico-api/internal/httpx"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

const noteCols = `id, title, content, subject, tags, author, user_id, shared_with, is_favorite, date, created_at, updated_at`

type Share struct {
	User       string    `json:"user"`
	Permission string    `json:"permission"`
	SharedAt   time.Time `json:"sharedAt"`
}

type Note struct {
	ID         string    `json:"_id"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	Subject    string    `json:"subject,omitempty"`
	Tags       []string  `json:"tags"`
	Author     string    `json:"author"`
	UserID     string    `json:"userId"`
	SharedWith []Share   `json:"sharedWith"`
	IsFavorite bool      `json:"isFavorite"`
	Date       time.Time `json:"date"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type Handler struct {
	Pool         *pgxpool.Pool
	IsProduction bool
}

func NewHandler(pool *pgxpool.Pool, isProduction bool) *Handler {
	return &Handler{Pool: pool, IsProduction: isProduction}
}

func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	mux.Handle("GET /api/notes", auth(http.HandlerFunc(h.List)))
	mux.Handle("POST /api/notes", auth(http.HandlerFunc(h.Create)))
	mux.Handle("GET /api/notes/{id}", auth(http.HandlerFunc(h.GetByID)))
	mux.Handle("PUT /api/notes/{id}", auth(http.HandlerFunc(h.Update)))
	mux.Handle("DELETE /api/notes/{id}", auth(http.HandlerFunc(h.Delete)))
	mux.Handle("POST /api/notes/{id}/share", auth(http.HandlerFunc(h.Share)))
	mux.Handle("DELETE /api/notes/{id}/share/{userId}", auth(http.HandlerFunc(h.Unshare)))
}

func scanNote(row pgx.Row) (Note, error) {
	var n Note
	var sharesRaw []byte
	err := row.Scan(
		&n.ID, &n.Title, &n.Content, &n.Subject, &n.Tags, &n.Author, &n.UserID,
		&sharesRaw, &n.IsFavorite, &n.Date, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return Note{}, err
	}
	if len(sharesRaw) > 0 {
		_ = json.Unmarshal(sharesRaw, &n.SharedWith)
	}
	if n.SharedWith == nil {
		n.SharedWith = []Share{}
	}
	if n.Tags == nil {
		n.Tags = []string{}
	}
	return n, nil
}

func (h *Handler) populate(ctx context.Context, items []Note) []map[string]any {
	userIDs := map[string]struct{}{}
	for _, n := range items {
		userIDs[n.UserID] = struct{}{}
		for _, s := range n.SharedWith {
			userIDs[s.User] = struct{}{}
		}
	}
	ids := make([]string, 0, len(userIDs))
	for id := range userIDs {
		ids = append(ids, id)
	}
	uMap := users.LoadPublicRefs(ctx, h.Pool, ids)
	out := make([]map[string]any, 0, len(items))
	for _, n := range items {
		shares := make([]map[string]any, 0, len(n.SharedWith))
		for _, s := range n.SharedWith {
			shares = append(shares, map[string]any{"user": uMap[s.User], "permission": s.Permission, "sharedAt": s.SharedAt})
		}
		out = append(out, map[string]any{
			"_id": n.ID, "title": n.Title, "content": n.Content, "subject": n.Subject,
			"tags": n.Tags, "author": n.Author, "userId": uMap[n.UserID], "sharedWith": shares,
			"isFavorite": n.IsFavorite, "date": n.Date, "createdAt": n.CreatedAt, "updatedAt": n.UpdatedAt,
		})
	}
	return out
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	rows, err := h.Pool.Query(r.Context(), `
		SELECT `+noteCols+` FROM notes
		WHERE user_id = $1
		   OR shared_with @> jsonb_build_array(jsonb_build_object('user', $1::text))
		ORDER BY created_at DESC
	`, actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	items := make([]Note, 0)
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		items = append(items, n)
	}
	httpx.WriteData(w, http.StatusOK, h.populate(r.Context(), items))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		Title   string   `json:"title"`
		Content string   `json:"content"`
		Subject string   `json:"subject"`
		Tags    []string `json:"tags"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	title := strings.TrimSpace(body.Title)
	content := strings.TrimSpace(body.Content)
	subject := strings.TrimSpace(body.Subject)
	if title == "" || len([]rune(title)) > 200 || content == "" || len([]rune(subject)) > 100 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "Título y contenido son obligatorios"}), h.IsProduction)
		return
	}
	author := strings.TrimSpace(actor.FirstName + " " + actor.LastName)
	if author == "" {
		author = actor.Email
	}
	now := time.Now().UTC()
	n := Note{
		ID:         httpx.NewID(),
		Title:      title,
		Content:    content,
		Subject:    subject,
		Tags:       normalizeTags(body.Tags),
		Author:     author,
		UserID:     actor.ID,
		SharedWith: []Share{},
		Date:       now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if _, err := h.Pool.Exec(r.Context(), `
		INSERT INTO notes (id, title, content, subject, tags, author, user_id, shared_with, is_favorite, date, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'[]'::jsonb,FALSE,$8,$8,$8)
	`, n.ID, n.Title, n.Content, n.Subject, n.Tags, n.Author, n.UserID, now); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"success": true, "message": "Note created successfully", "data": h.populate(r.Context(), []Note{n})[0]})
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	n, err := scanNote(h.Pool.QueryRow(r.Context(), "SELECT "+noteCols+" FROM notes WHERE id = $1", id))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Note not found"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	perm := ""
	switch {
	case n.UserID == actor.ID:
		perm = "owner"
	case actor.Role == "admin":
		perm = "admin"
	default:
		for _, s := range n.SharedWith {
			if s.User == actor.ID {
				perm = s.Permission
				break
			}
		}
	}
	if perm == "" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "Not authorized"), h.IsProduction)
		return
	}
	data := h.populate(r.Context(), []Note{n})[0]
	data["permission"] = perm
	httpx.WriteData(w, http.StatusOK, data)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	n, err := scanNote(h.Pool.QueryRow(r.Context(), "SELECT "+noteCols+" FROM notes WHERE id = $1", id))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Note not found"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	isOwnerOrAdmin := n.UserID == actor.ID || actor.Role == "admin"
	canWrite := isOwnerOrAdmin
	if !canWrite {
		for _, s := range n.SharedWith {
			if s.User == actor.ID && s.Permission == "write" {
				canWrite = true
				break
			}
		}
	}
	if !canWrite {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "Not authorized to update this note"), h.IsProduction)
		return
	}
	var body struct {
		Title      *string   `json:"title"`
		Content    *string   `json:"content"`
		Subject    *string   `json:"subject"`
		Tags       *[]string `json:"tags"`
		IsFavorite *bool     `json:"isFavorite"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	sets := []string{"updated_at = $1"}
	args := []any{time.Now().UTC()}
	add := func(col string, val any) {
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	if body.Title != nil {
		t := strings.TrimSpace(*body.Title)
		if t == "" || len([]rune(t)) > 200 {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "title", Message: "Título inválido"}), h.IsProduction)
			return
		}
		add("title", t)
	}
	if body.Content != nil {
		c := strings.TrimSpace(*body.Content)
		if c == "" {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "content", Message: "Contenido requerido"}), h.IsProduction)
			return
		}
		add("content", c)
	}
	if isOwnerOrAdmin {
		if body.Subject != nil {
			s := strings.TrimSpace(*body.Subject)
			if len([]rune(s)) > 100 {
				httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "subject", Message: "Materia demasiado larga"}), h.IsProduction)
				return
			}
			add("subject", s)
		}
		if body.Tags != nil {
			add("tags", normalizeTags(*body.Tags))
		}
		if body.IsFavorite != nil {
			add("is_favorite", *body.IsFavorite)
		}
	}
	args = append(args, id)
	updated, err := scanNote(h.Pool.QueryRow(r.Context(),
		fmt.Sprintf("UPDATE notes SET %s WHERE id = $%d RETURNING %s", strings.Join(sets, ", "), len(args), noteCols),
		args...,
	))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Note updated successfully", "data": h.populate(r.Context(), []Note{updated})[0]})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var ownerID string
	err = h.Pool.QueryRow(r.Context(), "SELECT user_id FROM notes WHERE id = $1", id).Scan(&ownerID)
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Note not found"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if ownerID != actor.ID && actor.Role != "admin" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "Not authorized to delete this note"), h.IsProduction)
		return
	}
	if _, err := h.Pool.Exec(r.Context(), "DELETE FROM notes WHERE id = $1", id); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Note deleted successfully"})
}

func (h *Handler) Share(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var body struct {
		Email      string `json:"email"`
		Permission string `json:"permission"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	email := httpx.NormalizeEmail(body.Email)
	if !httpx.ValidEmail(email) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "email", Message: "El correo no es válido"}), h.IsProduction)
		return
	}
	perm := body.Permission
	if perm == "" {
		perm = "read"
	}
	if perm != "read" && perm != "write" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "Invalid permission. Must be 'read' or 'write'"), h.IsProduction)
		return
	}
	var targetID string
	if err := h.Pool.QueryRow(r.Context(), "SELECT id FROM users WHERE email = $1 AND status <> 'deleted'", email).Scan(&targetID); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "User not found"), h.IsProduction)
		return
	}
	if targetID == actor.ID {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "Cannot share with yourself"), h.IsProduction)
		return
	}
	updated, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (Note, error) {
		n, err := scanNote(tx.QueryRow(r.Context(), "SELECT "+noteCols+" FROM notes WHERE id = $1 FOR UPDATE", id))
		if pgplatform.IsNoRows(err) {
			return Note{}, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Note not found")
		}
		if err != nil {
			return Note{}, err
		}
		if n.UserID != actor.ID && actor.Role != "admin" {
			return Note{}, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "Not authorized to share this note")
		}
		now := time.Now().UTC()
		found := false
		for i := range n.SharedWith {
			if n.SharedWith[i].User == targetID {
				n.SharedWith[i].Permission = perm
				found = true
				break
			}
		}
		if !found {
			n.SharedWith = append(n.SharedWith, Share{User: targetID, Permission: perm, SharedAt: now})
		}
		n.UpdatedAt = now
		raw, _ := json.Marshal(n.SharedWith)
		if _, err := tx.Exec(r.Context(), "UPDATE notes SET shared_with = $1, updated_at = $2 WHERE id = $3", raw, now, id); err != nil {
			return Note{}, err
		}
		return n, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Note shared with " + email, "data": h.populate(r.Context(), []Note{updated})[0]})
}

func (h *Handler) Unshare(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	targetID, err := httpx.ParseObjectID(r.PathValue("userId"), "userId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	updated, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (Note, error) {
		n, err := scanNote(tx.QueryRow(r.Context(), "SELECT "+noteCols+" FROM notes WHERE id = $1 FOR UPDATE", id))
		if pgplatform.IsNoRows(err) {
			return Note{}, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Note not found")
		}
		if err != nil {
			return Note{}, err
		}
		if n.UserID != actor.ID && actor.Role != "admin" {
			return Note{}, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "Not authorized to unshare this note")
		}
		filtered := make([]Share, 0, len(n.SharedWith))
		for _, s := range n.SharedWith {
			if s.User != targetID {
				filtered = append(filtered, s)
			}
		}
		now := time.Now().UTC()
		n.SharedWith = filtered
		n.UpdatedAt = now
		raw, _ := json.Marshal(filtered)
		if _, err := tx.Exec(r.Context(), "UPDATE notes SET shared_with = $1, updated_at = $2 WHERE id = $3", raw, now, id); err != nil {
			return Note{}, err
		}
		return n, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Note access removed", "data": h.populate(r.Context(), []Note{updated})[0]})
}

func normalizeTags(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		if len(out) >= 20 {
			break
		}
		if s := strings.ToLower(strings.TrimSpace(t)); s != "" {
			out = append(out, s)
		}
	}
	return out
}
