package videos

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"copernico-api/internal/httpx"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

const videoCols = `id, title, description, subject, topic, grade, duration, youtube_id,
	uploaded_by, visibility, allowed_students, views, likes, liked_by,
	status, tags, updated_by, created_at, updated_at`

var (
	ValidVisibilities = []string{"private", "students", "public"}
	ValidStatuses     = []string{"published", "archived"}
)

type ClassVideo struct {
	ID              string    `json:"_id"`
	Title           string    `json:"title"`
	Description     string    `json:"description,omitempty"`
	Subject         string    `json:"subject"`
	Topic           string    `json:"topic,omitempty"`
	Grade           string    `json:"grade,omitempty"`
	Duration        *int      `json:"duration,omitempty"`
	YouTubeID       string    `json:"youtubeId"`
	UploadedBy      string    `json:"uploadedBy"`
	Visibility      string    `json:"visibility"`
	AllowedStudents []string  `json:"allowedStudents,omitempty"`
	Views           int       `json:"views"`
	Likes           int       `json:"likes"`
	LikedBy         []string  `json:"likedBy,omitempty"`
	Status          string    `json:"status"`
	Tags            []string  `json:"tags,omitempty"`
	UpdatedBy       *string   `json:"updatedBy,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// CanAccess enforces video visibility: admin/owner always; others only if published and allowed.
func (v *ClassVideo) CanAccess(actor *httpx.Principal) bool {
	if actor == nil {
		return false
	}
	if actor.Role == "admin" || v.UploadedBy == actor.ID {
		return true
	}
	if v.Status != "published" {
		return false
	}
	if slices.Contains(v.AllowedStudents, actor.ID) || v.Visibility == "public" {
		return true
	}
	return v.Visibility == "students" && (actor.Role == "student" || actor.Role == "tutor")
}

func (v *ClassVideo) canManage(actor *httpx.Principal) bool {
	return actor.Role == "admin" || v.UploadedBy == actor.ID
}

type Handler struct {
	Pool         *pgxpool.Pool
	IsProduction bool
}

func NewHandler(pool *pgxpool.Pool, isProduction bool) *Handler {
	return &Handler{Pool: pool, IsProduction: isProduction}
}

func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	teachers := func(fn http.HandlerFunc) http.Handler {
		return auth(httpx.RequireRole(h.IsProduction, "tutor", "admin")(fn))
	}
	mux.Handle("GET /api/videos", auth(http.HandlerFunc(h.List)))
	mux.Handle("GET /api/videos/popular", auth(http.HandlerFunc(h.Popular)))
	mux.Handle("GET /api/videos/my/videos", teachers(h.Mine))
	mux.Handle("GET /api/videos/{id}", auth(http.HandlerFunc(h.GetByID)))
	mux.Handle("POST /api/videos", teachers(h.Create))
	mux.Handle("PUT /api/videos/{id}", teachers(h.Update))
	mux.Handle("DELETE /api/videos/{id}", teachers(h.Delete))
	mux.Handle("POST /api/videos/{id}/like", auth(http.HandlerFunc(h.ToggleLike)))
}

func scanVideo(row pgx.Row) (ClassVideo, error) {
	var v ClassVideo
	err := row.Scan(
		&v.ID, &v.Title, &v.Description, &v.Subject, &v.Topic, &v.Grade, &v.Duration, &v.YouTubeID,
		&v.UploadedBy, &v.Visibility, &v.AllowedStudents, &v.Views, &v.Likes, &v.LikedBy,
		&v.Status, &v.Tags, &v.UpdatedBy, &v.CreatedAt, &v.UpdatedAt,
	)
	return v, err
}

func visibleCond(actor *httpx.Principal, args *[]any) string {
	if actor.Role == "admin" {
		return "TRUE"
	}
	*args = append(*args, actor.ID)
	p := len(*args)
	return fmt.Sprintf("(uploaded_by = $%d OR (status = 'published' AND (visibility IN ('public', 'students') OR $%d = ANY(allowed_students))))", p, p)
}

func (h *Handler) loadVisible(ctx context.Context, id string, actor *httpx.Principal) (*ClassVideo, error) {
	v, err := scanVideo(h.Pool.QueryRow(ctx, "SELECT "+videoCols+" FROM class_videos WHERE id = $1", id))
	if pgplatform.IsNoRows(err) {
		return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Vídeo no encontrado")
	}
	if err != nil {
		return nil, err
	}
	if !v.CanAccess(actor) {
		return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Vídeo no encontrado")
	}
	return &v, nil
}

func toMap(v ClassVideo, actor *httpx.Principal, author any, includePrivate bool) map[string]any {
	m := map[string]any{
		"_id":          v.ID,
		"title":        v.Title,
		"subject":      v.Subject,
		"youtubeId":    v.YouTubeID,
		"thumbnailUrl": httpx.YouTubeThumbnailURL(v.YouTubeID),
		"uploadedBy":   author,
		"visibility":   v.Visibility,
		"views":        v.Views,
		"likes":        v.Likes,
		"status":       v.Status,
		"tags":         nonNil(v.Tags),
		"createdAt":    v.CreatedAt,
		"updatedAt":    v.UpdatedAt,
	}
	if v.Description != "" {
		m["description"] = v.Description
	}
	if v.Topic != "" {
		m["topic"] = v.Topic
	}
	if v.Grade != "" {
		m["grade"] = v.Grade
	}
	if v.Duration != nil {
		m["duration"] = *v.Duration
	}
	if includePrivate && v.canManage(actor) {
		m["allowedStudents"] = nonNil(v.AllowedStudents)
		m["likedBy"] = nonNil(v.LikedBy)
	}
	return m
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	page, limit := httpx.ParsePagination(r, 20, 50)
	args := []any{}
	conds := []string{visibleCond(actor, &args)}
	q := r.URL.Query()
	if s := strings.TrimSpace(q.Get("subject")); s != "" {
		args = append(args, "%"+httpx.EscapeLike(s)+"%")
		conds = append(conds, fmt.Sprintf("subject ILIKE $%d ESCAPE '\\'", len(args)))
	}
	if st := q.Get("status"); st != "" && slices.Contains(ValidStatuses, st) {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	if vis := q.Get("visibility"); vis != "" && slices.Contains(ValidVisibilities, vis) {
		args = append(args, vis)
		conds = append(conds, fmt.Sprintf("visibility = $%d", len(args)))
	}
	if up := q.Get("uploadedBy"); up != "" {
		uid, err := httpx.ParseObjectID(up, "uploadedBy")
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		args = append(args, uid)
		conds = append(conds, fmt.Sprintf("uploaded_by = $%d", len(args)))
	}
	if tag := strings.ToLower(strings.TrimSpace(q.Get("tag"))); tag != "" {
		args = append(args, tag)
		conds = append(conds, fmt.Sprintf("$%d = ANY(tags)", len(args)))
	}
	where := "WHERE " + strings.Join(conds, " AND ")
	var total int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM class_videos "+where, args...).Scan(&total); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM class_videos %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d", videoCols, where, len(args)-1, len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	list := make([]ClassVideo, 0)
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		list = append(list, v)
	}
	authors := users.LoadPublicRefs(r.Context(), h.Pool, collectAuthors(list))
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		out = append(out, toMap(v, actor, authors[v.UploadedBy], false))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"data":       out,
		"pagination": httpx.NewPagination(page, limit, total),
	})
}

func (h *Handler) Popular(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	_, limit := httpx.ParsePagination(r, 10, 50)
	args := []any{}
	conds := []string{visibleCond(actor, &args), "status = 'published'"}
	if s := strings.TrimSpace(r.URL.Query().Get("subject")); s != "" {
		args = append(args, "%"+httpx.EscapeLike(s)+"%")
		conds = append(conds, fmt.Sprintf("subject ILIKE $%d ESCAPE '\\'", len(args)))
	}
	args = append(args, limit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM class_videos WHERE %s ORDER BY views DESC, likes DESC LIMIT $%d", videoCols, strings.Join(conds, " AND "), len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	list := make([]ClassVideo, 0)
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		list = append(list, v)
	}
	authors := users.LoadPublicRefs(r.Context(), h.Pool, collectAuthors(list))
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		out = append(out, toMap(v, actor, authors[v.UploadedBy], false))
	}
	httpx.WriteData(w, http.StatusOK, out)
}

func (h *Handler) Mine(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	page, limit := httpx.ParsePagination(r, 20, 50)
	args := []any{actor.ID}
	conds := []string{"uploaded_by = $1"}
	if st := r.URL.Query().Get("status"); st != "" && slices.Contains(ValidStatuses, st) {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	where := "WHERE " + strings.Join(conds, " AND ")
	var total int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM class_videos "+where, args...).Scan(&total); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM class_videos %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d", videoCols, where, len(args)-1, len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	list := make([]ClassVideo, 0)
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		list = append(list, v)
	}
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		out = append(out, toMap(v, actor, v.UploadedBy, true))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"data":       out,
		"pagination": httpx.NewPagination(page, limit, total),
	})
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	v, err := h.loadVisible(r.Context(), id, actor)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	_, _ = h.Pool.Exec(r.Context(), "UPDATE class_videos SET views = views + 1 WHERE id = $1", v.ID)
	v.Views++
	authors := users.LoadPublicRefs(r.Context(), h.Pool, []string{v.UploadedBy})
	data := toMap(*v, actor, authors[v.UploadedBy], true)
	data["likedByMe"] = slices.Contains(v.LikedBy, actor.ID)

	if actor.Role == "student" {
		var prog struct {
			ProgressPercentage int       `json:"progressPercentage"`
			IsCompleted        bool      `json:"isCompleted"`
			WatchTime          float64   `json:"watchTime"`
			Status             string    `json:"status"`
			LastWatchedAt      time.Time `json:"lastWatchedAt"`
		}
		if err := h.Pool.QueryRow(r.Context(), `
			SELECT progress_percentage, is_completed, watch_time, status, last_watched_at
			FROM video_progresses WHERE student_id = $1 AND video_id = $2
		`, actor.ID, v.ID).Scan(&prog.ProgressPercentage, &prog.IsCompleted, &prog.WatchTime, &prog.Status, &prog.LastWatchedAt); err == nil {
			data["progress"] = prog
		} else {
			data["progress"] = nil
		}
	}
	httpx.WriteData(w, http.StatusOK, data)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		Title           string   `json:"title"`
		Description     string   `json:"description"`
		Subject         string   `json:"subject"`
		Topic           string   `json:"topic"`
		Grade           string   `json:"grade"`
		Duration        *int     `json:"duration"`
		YouTubeURL      string   `json:"youtubeUrl"`
		Visibility      string   `json:"visibility"`
		AllowedStudents []string `json:"allowedStudents"`
		Tags            []string `json:"tags"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	title := strings.TrimSpace(body.Title)
	subject := strings.TrimSpace(body.Subject)
	ytID, ok := httpx.ParseYouTubeID(body.YouTubeURL)
	if title == "" || len([]rune(title)) > 200 || subject == "" || len([]rune(subject)) > 100 || !ok {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "Título, asignatura o URL de YouTube no válidos"}), h.IsProduction)
		return
	}
	if body.Duration != nil && (*body.Duration < 0 || *body.Duration > 1440) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "duration", Message: "Duración inválida"}), h.IsProduction)
		return
	}
	vis := body.Visibility
	if vis == "" {
		vis = "students"
	}
	if !slices.Contains(ValidVisibilities, vis) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "visibility", Message: "Visibilidad inválida"}), h.IsProduction)
		return
	}
	allowed, err := parseIDList(body.AllowedStudents, 500)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	now := time.Now().UTC()
	v := ClassVideo{
		ID:              httpx.NewID(),
		Title:           title,
		Description:     strings.TrimSpace(body.Description),
		Subject:         subject,
		Topic:           strings.TrimSpace(body.Topic),
		Grade:           strings.TrimSpace(body.Grade),
		Duration:        body.Duration,
		YouTubeID:       ytID,
		UploadedBy:      actor.ID,
		Visibility:      vis,
		AllowedStudents: allowed,
		LikedBy:         []string{},
		Status:          "published",
		Tags:            normalizeTags(body.Tags),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if _, err := h.Pool.Exec(r.Context(), `
		INSERT INTO class_videos (
			id, title, description, subject, topic, grade, duration, youtube_id,
			uploaded_by, visibility, allowed_students, views, likes, liked_by,
			status, tags, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,0,0,'{}'::text[],$12,$13,$14,$15)
	`, v.ID, v.Title, v.Description, v.Subject, v.Topic, v.Grade, v.Duration, v.YouTubeID,
		v.UploadedBy, v.Visibility, v.AllowedStudents, v.Status, v.Tags, v.CreatedAt, v.UpdatedAt); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"success": true, "message": "Vídeo creado", "data": toMap(v, actor, v.UploadedBy, true)})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	v, err := h.loadVisible(r.Context(), id, actor)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if !v.canManage(actor) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No puedes modificar este vídeo"), h.IsProduction)
		return
	}
	var body struct {
		Title           *string   `json:"title"`
		Description     *string   `json:"description"`
		Subject         *string   `json:"subject"`
		Topic           *string   `json:"topic"`
		Grade           *string   `json:"grade"`
		Duration        *int      `json:"duration"`
		YouTubeURL      *string   `json:"youtubeUrl"`
		Visibility      *string   `json:"visibility"`
		AllowedStudents *[]string `json:"allowedStudents"`
		Tags            *[]string `json:"tags"`
		Status          *string   `json:"status"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	sets := []string{}
	args := []any{}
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
	if body.Description != nil {
		add("description", strings.TrimSpace(*body.Description))
	}
	if body.Subject != nil {
		s := strings.TrimSpace(*body.Subject)
		if s == "" || len([]rune(s)) > 100 {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "subject", Message: "Asignatura inválida"}), h.IsProduction)
			return
		}
		add("subject", s)
	}
	if body.Topic != nil {
		add("topic", strings.TrimSpace(*body.Topic))
	}
	if body.Grade != nil {
		add("grade", strings.TrimSpace(*body.Grade))
	}
	if body.Duration != nil {
		if *body.Duration < 0 || *body.Duration > 1440 {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "duration", Message: "Duración inválida"}), h.IsProduction)
			return
		}
		add("duration", *body.Duration)
	}
	if body.YouTubeURL != nil {
		ytID, ok := httpx.ParseYouTubeID(*body.YouTubeURL)
		if !ok {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "youtubeUrl", Message: "Introduce una URL de YouTube válida"}), h.IsProduction)
			return
		}
		add("youtube_id", ytID)
	}
	if body.Visibility != nil {
		if !slices.Contains(ValidVisibilities, *body.Visibility) {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "visibility", Message: "Visibilidad inválida"}), h.IsProduction)
			return
		}
		add("visibility", *body.Visibility)
	}
	if body.Status != nil {
		if !slices.Contains(ValidStatuses, *body.Status) {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "status", Message: "Estado inválido"}), h.IsProduction)
			return
		}
		add("status", *body.Status)
	}
	if body.AllowedStudents != nil {
		ids, err := parseIDList(*body.AllowedStudents, 500)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		add("allowed_students", ids)
	}
	if body.Tags != nil {
		add("tags", normalizeTags(*body.Tags))
	}
	if len(sets) == 0 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "No hay campos para actualizar"}), h.IsProduction)
		return
	}
	add("updated_by", actor.ID)
	add("updated_at", time.Now().UTC())
	args = append(args, v.ID)
	updated, err := scanVideo(h.Pool.QueryRow(r.Context(),
		fmt.Sprintf("UPDATE class_videos SET %s WHERE id = $%d RETURNING %s", strings.Join(sets, ", "), len(args), videoCols),
		args...,
	))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Vídeo actualizado", "data": toMap(updated, actor, updated.UploadedBy, true)})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	v, err := h.loadVisible(r.Context(), id, actor)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if !v.canManage(actor) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No puedes modificar este vídeo"), h.IsProduction)
		return
	}
	if _, err := h.Pool.Exec(r.Context(), "DELETE FROM class_videos WHERE id = $1", v.ID); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Vídeo eliminado"})
}

func (h *Handler) ToggleLike(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	type likeRes struct {
		likes int
		liked bool
	}
	res, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (likeRes, error) {
		v, err := scanVideo(tx.QueryRow(r.Context(), "SELECT "+videoCols+" FROM class_videos WHERE id = $1 FOR UPDATE", id))
		if pgplatform.IsNoRows(err) || (err == nil && !v.CanAccess(actor)) {
			return likeRes{}, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Vídeo no encontrado")
		}
		if err != nil {
			return likeRes{}, err
		}
		if v.UploadedBy == actor.ID {
			return likeRes{}, httpx.NewError(http.StatusBadRequest, "OWN_VIDEO", "No puedes dar like a tu propio vídeo")
		}
		idx := slices.Index(v.LikedBy, actor.ID)
		liked := false
		if idx >= 0 {
			v.LikedBy = slices.Delete(v.LikedBy, idx, idx+1)
		} else {
			v.LikedBy = append(v.LikedBy, actor.ID)
			liked = true
		}
		v.Likes = len(v.LikedBy)
		if _, err := tx.Exec(r.Context(), "UPDATE class_videos SET liked_by = $1, likes = $2, updated_at = $3 WHERE id = $4",
			nonNil(v.LikedBy), v.Likes, time.Now().UTC(), v.ID); err != nil {
			return likeRes{}, err
		}
		return likeRes{likes: v.Likes, liked: liked}, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, map[string]any{"likes": res.likes, "likedByMe": res.liked})
}

func collectAuthors(rows []ClassVideo) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if _, ok := seen[r.UploadedBy]; !ok {
			seen[r.UploadedBy] = struct{}{}
			out = append(out, r.UploadedBy)
		}
	}
	return out
}

func parseIDList(raw []string, maxItems int) ([]string, error) {
	if len(raw) > maxItems {
		return nil, httpx.ValidationError(httpx.Detail{Message: "Demasiados estudiantes"})
	}
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		id, err := httpx.ParseObjectID(s, "studentId")
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func normalizeTags(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		if len(out) >= 20 {
			break
		}
		if s := strings.ToLower(strings.TrimSpace(t)); s != "" && len([]rune(s)) <= 50 {
			out = append(out, s)
		}
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
