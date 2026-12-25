package videoprogress

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"copernico-api/internal/access"
	"copernico-api/internal/httpx"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
	"copernico-api/internal/videos"
)

const (
	CompletionThreshold  = 90
	idempotencyRetention = 7 * 24 * time.Hour

	vpCols = `id, student_id, video_id, watch_time, total_duration, progress_percentage,
		status, is_completed, completed_at, viewing_sessions, total_sessions,
		average_session_duration, last_watched_at, video_title, video_subject,
		video_topic, uploaded_by, created_at, updated_at`
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type ViewingSession struct {
	ID             string    `json:"_id"`
	StartTime      time.Time `json:"startTime"`
	EndTime        time.Time `json:"endTime"`
	WatchedSeconds float64   `json:"watchedSeconds"`
	LastPosition   float64   `json:"lastPosition"`
}

type VideoProgress struct {
	ID                     string           `json:"_id"`
	StudentID              string           `json:"studentId"`
	VideoID                string           `json:"videoId"`
	WatchTime              float64          `json:"watchTime"`
	TotalDuration          float64          `json:"totalDuration"`
	ProgressPercentage     int              `json:"progressPercentage"`
	Status                 string           `json:"status"`
	IsCompleted            bool             `json:"isCompleted"`
	CompletedAt            *time.Time       `json:"completedAt,omitempty"`
	ViewingSessions        []ViewingSession `json:"viewingSessions"`
	TotalSessions          int              `json:"totalSessions"`
	AverageSessionDuration int              `json:"averageSessionDuration"`
	LastWatchedAt          time.Time        `json:"lastWatchedAt"`
	VideoTitle             string           `json:"videoTitle,omitempty"`
	VideoSubject           string           `json:"videoSubject,omitempty"`
	VideoTopic             string           `json:"videoTopic,omitempty"`
	UploadedBy             string           `json:"uploadedBy"`
	CreatedAt              time.Time        `json:"createdAt"`
	UpdatedAt              time.Time        `json:"updatedAt"`
}

type ProgressResult struct {
	ProgressPercentage int     `json:"progressPercentage"`
	IsCompleted        bool    `json:"isCompleted"`
	WatchTime          float64 `json:"watchTime"`
	Status             string  `json:"status"`
}

type IdempotencyRecord struct {
	RequestID   string
	StudentID   string
	VideoID     string
	PayloadHash string
	Result      ProgressResult
}

// ComputeMetrics calculates percentage, permanent completion, status, and average session duration.
func ComputeMetrics(vp *VideoProgress, now time.Time) {
	if vp.TotalDuration > 0 {
		watchPct := (vp.WatchTime / vp.TotalDuration) * 100
		posPct := 0.0
		if n := len(vp.ViewingSessions); n > 0 && vp.ViewingSessions[n-1].LastPosition > 0 {
			posPct = (vp.ViewingSessions[n-1].LastPosition / vp.TotalDuration) * 100
		}
		vp.ProgressPercentage = min(100, int(math.Round(max(watchPct, posPct))))
	}
	if !vp.IsCompleted && vp.ProgressPercentage >= CompletionThreshold {
		vp.IsCompleted = true
		vp.CompletedAt = &now
	}
	switch {
	case vp.IsCompleted:
		vp.Status = "completed"
	case vp.ProgressPercentage > 0:
		vp.Status = "in_progress"
	default:
		vp.Status = "not_started"
	}
	if n := len(vp.ViewingSessions); n > 0 {
		sum := 0.0
		for _, s := range vp.ViewingSessions {
			sum += s.WatchedSeconds
		}
		vp.AverageSessionDuration = int(math.Round(sum / float64(n)))
	}
	vp.TotalSessions = len(vp.ViewingSessions)
}

// ComputeUnderstandingLevel averages present metrics (distinguishing nil from 0) and clamps to [1,5].
func ComputeUnderstandingLevel(assignmentGrades, examScores, participation *float64) (int, bool) {
	var vals []float64
	for _, m := range []*float64{assignmentGrades, examScores, participation} {
		if m != nil {
			vals = append(vals, *m)
		}
	}
	if len(vals) == 0 {
		return 0, false
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	level := int(math.Round((sum / float64(len(vals))) / 20.0))
	return max(1, min(5, level)), true
}

type Handler struct {
	Pool         *pgxpool.Pool
	IsProduction bool
}

func NewHandler(pool *pgxpool.Pool, isProduction bool) *Handler {
	return &Handler{Pool: pool, IsProduction: isProduction}
}

func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	student := func(fn http.HandlerFunc) http.Handler {
		return auth(httpx.RequireRole(h.IsProduction, "student")(fn))
	}
	staff := func(fn http.HandlerFunc) http.Handler {
		return auth(httpx.RequireRole(h.IsProduction, "tutor", "admin")(fn))
	}
	mux.Handle("POST /api/video-progress/videos/{videoId}/start", auth(http.HandlerFunc(h.StartSession)))
	mux.Handle("POST /api/video-progress/videos/{videoId}/progress", auth(http.HandlerFunc(h.UpdateProgress)))
	mux.Handle("GET /api/video-progress/videos/{videoId}/progress", auth(http.HandlerFunc(h.GetProgress)))
	mux.Handle("GET /api/video-progress/my-stats", student(h.StudentStats))
	mux.Handle("GET /api/video-progress/my-dashboard", student(h.Dashboard))
	mux.Handle("GET /api/video-progress/my-most-watched", student(h.MostWatched))
	mux.Handle("GET /api/video-progress/student-stats", staff(h.StudentStats))
	mux.Handle("GET /api/video-progress/student-dashboard", staff(h.Dashboard))
	mux.Handle("GET /api/video-progress/student-most-watched", staff(h.MostWatched))
	mux.Handle("GET /api/video-progress/subject/{subject}/progress", auth(http.HandlerFunc(h.BySubject)))
}

func scanVP(row pgx.Row) (VideoProgress, error) {
	var vp VideoProgress
	var sessRaw []byte
	err := row.Scan(
		&vp.ID, &vp.StudentID, &vp.VideoID, &vp.WatchTime, &vp.TotalDuration, &vp.ProgressPercentage,
		&vp.Status, &vp.IsCompleted, &vp.CompletedAt, &sessRaw, &vp.TotalSessions,
		&vp.AverageSessionDuration, &vp.LastWatchedAt, &vp.VideoTitle, &vp.VideoSubject,
		&vp.VideoTopic, &vp.UploadedBy, &vp.CreatedAt, &vp.UpdatedAt,
	)
	if err != nil {
		return VideoProgress{}, err
	}
	if len(sessRaw) > 0 {
		_ = json.Unmarshal(sessRaw, &vp.ViewingSessions)
	}
	if vp.ViewingSessions == nil {
		vp.ViewingSessions = []ViewingSession{}
	}
	return vp, nil
}

func (h *Handler) loadAccessibleVideo(ctx context.Context, videoID string, actor *httpx.Principal, notFoundOnDenied bool) (*videos.ClassVideo, error) {
	var v videos.ClassVideo
	err := h.Pool.QueryRow(ctx, `
		SELECT id, title, subject, topic, duration, uploaded_by, visibility, allowed_students, status
		FROM class_videos WHERE id = $1
	`, videoID).Scan(&v.ID, &v.Title, &v.Subject, &v.Topic, &v.Duration, &v.UploadedBy, &v.Visibility, &v.AllowedStudents, &v.Status)
	if pgplatform.IsNoRows(err) {
		return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Vídeo no encontrado")
	}
	if err != nil {
		return nil, err
	}
	if !v.CanAccess(actor) {
		if notFoundOnDenied {
			return nil, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Vídeo no encontrado")
		}
		return nil, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No puedes acceder a este vídeo")
	}
	return &v, nil
}

func (h *Handler) lookupRequest(ctx context.Context, db pgplatform.DBTX, requestID string) (*IdempotencyRecord, error) {
	var rec IdempotencyRecord
	var resRaw []byte
	err := db.QueryRow(ctx, `
		SELECT request_id, student_id, video_id, payload_hash, result
		FROM video_progress_requests WHERE request_id = $1
	`, requestID).Scan(&rec.RequestID, &rec.StudentID, &rec.VideoID, &rec.PayloadHash, &resRaw)
	if pgplatform.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(resRaw, &rec.Result)
	return &rec, nil
}

func checkPrior(rec *IdempotencyRecord, studentID, videoID, hash string) (ProgressResult, error) {
	if rec.StudentID != studentID || rec.VideoID != videoID || rec.PayloadHash != hash {
		return ProgressResult{}, httpx.NewError(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "El identificador ya se usó con otra operación")
	}
	return rec.Result, nil
}

func upsertVP(ctx context.Context, db pgplatform.DBTX, vp VideoProgress, isNew bool) error {
	sessRaw, _ := json.Marshal(vp.ViewingSessions)
	if isNew {
		_, err := db.Exec(ctx, `
			INSERT INTO video_progresses (
				id, student_id, video_id, watch_time, total_duration, progress_percentage,
				status, is_completed, completed_at, viewing_sessions, total_sessions,
				average_session_duration, last_watched_at, video_title, video_subject,
				video_topic, uploaded_by, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		`, vp.ID, vp.StudentID, vp.VideoID, vp.WatchTime, vp.TotalDuration, vp.ProgressPercentage,
			vp.Status, vp.IsCompleted, vp.CompletedAt, sessRaw, vp.TotalSessions,
			vp.AverageSessionDuration, vp.LastWatchedAt, vp.VideoTitle, vp.VideoSubject,
			vp.VideoTopic, vp.UploadedBy, vp.CreatedAt, vp.UpdatedAt)
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE video_progresses
		SET watch_time = $1, total_duration = $2, progress_percentage = $3,
		    status = $4, is_completed = $5, completed_at = $6, viewing_sessions = $7,
		    total_sessions = $8, average_session_duration = $9, last_watched_at = $10, updated_at = $11
		WHERE id = $12
	`, vp.WatchTime, vp.TotalDuration, vp.ProgressPercentage,
		vp.Status, vp.IsCompleted, vp.CompletedAt, sessRaw,
		vp.TotalSessions, vp.AverageSessionDuration, vp.LastWatchedAt, vp.UpdatedAt, vp.ID)
	return err
}

func (h *Handler) UpdateProgress(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	videoID, err := httpx.ParseObjectID(r.PathValue("videoId"), "videoId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var body struct {
		RequestID      string   `json:"requestId"`
		CurrentTime    *float64 `json:"currentTime"`
		WatchedSeconds *float64 `json:"watchedSeconds"`
		TotalDuration  *float64 `json:"totalDuration"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if !uuidRe.MatchString(body.RequestID) || body.CurrentTime == nil || *body.CurrentTime < 0 || *body.CurrentTime > 86400 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "requestId o currentTime inválidos"}), h.IsProduction)
		return
	}
	watched := 0.0
	if body.WatchedSeconds != nil {
		if *body.WatchedSeconds < 0 || *body.WatchedSeconds > 3600 {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "watchedSeconds", Message: "watchedSeconds inválido"}), h.IsProduction)
			return
		}
		watched = *body.WatchedSeconds
	}
	if body.TotalDuration != nil && (*body.TotalDuration <= 0 || *body.TotalDuration > 86400) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "totalDuration", Message: "totalDuration inválido"}), h.IsProduction)
		return
	}

	video, err := h.loadAccessibleVideo(r.Context(), videoID, actor, true)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	rawPayload, _ := json.Marshal(map[string]any{
		"currentTime":    *body.CurrentTime,
		"watchedSeconds": body.WatchedSeconds,
		"totalDuration":  body.TotalDuration,
	})
	sum := sha256.Sum256(rawPayload)
	payloadHash := hex.EncodeToString(sum[:])

	var result ProgressResult
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		result, lastErr = pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (ProgressResult, error) {
			prior, err := h.lookupRequest(r.Context(), tx, body.RequestID)
			if err != nil {
				return ProgressResult{}, err
			}
			if prior != nil {
				return checkPrior(prior, actor.ID, videoID, payloadHash)
			}
			now := time.Now().UTC()
			// Prune expired idempotency records opportunistically without a background cron.
			_, _ = tx.Exec(r.Context(), "DELETE FROM video_progress_requests WHERE expires_at < $1", now)

			vp, err := scanVP(tx.QueryRow(r.Context(), "SELECT "+vpCols+" FROM video_progresses WHERE student_id = $1 AND video_id = $2 FOR UPDATE", actor.ID, videoID))
			isNew := false
			if pgplatform.IsNoRows(err) {
				isNew = true
				dur := 0.0
				if video.Duration != nil {
					dur = float64(*video.Duration) * 60
				}
				if body.TotalDuration != nil {
					dur = *body.TotalDuration
				}
				vp = VideoProgress{
					ID:              httpx.NewID(),
					StudentID:       actor.ID,
					VideoID:         videoID,
					TotalDuration:   dur,
					VideoTitle:      video.Title,
					VideoSubject:    video.Subject,
					VideoTopic:      video.Topic,
					UploadedBy:      video.UploadedBy,
					ViewingSessions: []ViewingSession{},
					CreatedAt:       now,
				}
			} else if err != nil {
				return ProgressResult{}, err
			} else if body.TotalDuration != nil {
				vp.TotalDuration = *body.TotalDuration
			}

			wasCompleted := vp.IsCompleted
			vp.WatchTime += watched
			if n := len(vp.ViewingSessions); n > 0 {
				vp.ViewingSessions[n-1].EndTime = now
				vp.ViewingSessions[n-1].LastPosition = *body.CurrentTime
				vp.ViewingSessions[n-1].WatchedSeconds += watched
			} else {
				vp.ViewingSessions = append(vp.ViewingSessions, ViewingSession{
					ID:             httpx.NewID(),
					StartTime:      now,
					EndTime:        now,
					WatchedSeconds: watched,
					LastPosition:   *body.CurrentTime,
				})
			}
			vp.LastWatchedAt = now
			vp.UpdatedAt = now
			ComputeMetrics(&vp, now)

			if err := upsertVP(r.Context(), tx, vp, isNew); err != nil {
				return ProgressResult{}, err
			}
			if !wasCompleted && vp.IsCompleted {
				if err := h.syncProgressTracking(r.Context(), tx, actor.ID, video, now); err != nil {
					return ProgressResult{}, err
				}
			}
			res := ProgressResult{
				ProgressPercentage: vp.ProgressPercentage,
				IsCompleted:        vp.IsCompleted,
				WatchTime:          vp.WatchTime,
				Status:             vp.Status,
			}
			resRaw, _ := json.Marshal(res)
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO video_progress_requests (request_id, student_id, video_id, payload_hash, result, expires_at, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7)
			`, body.RequestID, actor.ID, videoID, payloadHash, resRaw, now.Add(idempotencyRetention), now); err != nil {
				return ProgressResult{}, err
			}
			return res, nil
		})
		if lastErr == nil || !pgplatform.IsDuplicateKey(lastErr) || attempt == 1 {
			break
		}
		if committed, err := h.lookupRequest(r.Context(), h.Pool, body.RequestID); err == nil && committed != nil {
			result, lastErr = checkPrior(committed, actor.ID, videoID, payloadHash)
			break
		}
	}
	if lastErr != nil {
		httpx.WriteError(w, r, lastErr, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Progreso de vídeo actualizado", "data": result})
}

func (h *Handler) syncProgressTracking(ctx context.Context, tx pgx.Tx, studentID string, video *videos.ClassVideo, now time.Time) error {
	var completed, total int64
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FILTER (WHERE is_completed), COUNT(*) FROM video_progresses WHERE student_id = $1 AND video_subject = $2", studentID, video.Subject).Scan(&completed, &total); err != nil {
		return err
	}
	rate := 0
	if total > 0 {
		rate = int(math.Round(float64(completed) / float64(total) * 100))
	}
	level, comp := 2, "beginner"
	switch {
	case rate >= 90:
		level, comp = 5, "advanced"
	case rate >= 70:
		level, comp = 4, "intermediate"
	case rate >= 50:
		level, comp = 3, "intermediate"
	}
	metricsRaw, _ := json.Marshal(map[string]any{"completionRate": rate, "understandingLevel": level})
	histEntry, _ := json.Marshal(map[string]any{
		"date":            now,
		"metricsSnapshot": map[string]any{"completionRate": rate, "understandingLevel": level},
		"notes":           `Video completado: "` + video.Title + `" - Progreso de videos en ` + video.Subject,
		"recordedBy":      video.UploadedBy,
	})
	var existingID string
	err := tx.QueryRow(ctx, "SELECT id FROM progress_trackings WHERE student_id = $1 AND subject = $2 ORDER BY created_at DESC LIMIT 1 FOR UPDATE", studentID, video.Subject).Scan(&existingID)
	if err == nil {
		_, err = tx.Exec(ctx, `
			UPDATE progress_trackings
			SET metrics = COALESCE(metrics, '{}'::jsonb) || $1::jsonb,
			    competency_level = $2, updated_by = $3, updated_at = $4,
			    progress_history = COALESCE(progress_history, '[]'::jsonb) || jsonb_build_array($5::jsonb)
			WHERE id = $6
		`, metricsRaw, comp, video.UploadedBy, now, histEntry, existingID)
		return err
	}
	if !pgplatform.IsNoRows(err) {
		return err
	}
	periodRaw, _ := json.Marshal(map[string]any{"startDate": now, "endDate": now.Add(30 * 24 * time.Hour)})
	_, err = tx.Exec(ctx, `
		INSERT INTO progress_trackings (
			id, student_id, tracked_by, subject, metrics, observations, competency_level,
			tracking_period, progress_history, created_by, updated_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,jsonb_build_array($9::jsonb),$3,$3,$10,$10)
	`, httpx.NewID(), studentID, video.UploadedBy, video.Subject, metricsRaw,
		"Progreso automático basado en visualización de videos", comp, periodRaw, histEntry, now)
	return err
}

func (h *Handler) StartSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	videoID, err := httpx.ParseObjectID(r.PathValue("videoId"), "videoId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	video, err := h.loadAccessibleVideo(r.Context(), videoID, actor, false)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	sessionID := httpx.NewID()
	vp, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (VideoProgress, error) {
		now := time.Now().UTC()
		cur, err := scanVP(tx.QueryRow(r.Context(), "SELECT "+vpCols+" FROM video_progresses WHERE student_id = $1 AND video_id = $2 FOR UPDATE", actor.ID, videoID))
		isNew := false
		if pgplatform.IsNoRows(err) {
			isNew = true
			dur := 0.0
			if video.Duration != nil {
				dur = float64(*video.Duration) * 60
			}
			cur = VideoProgress{
				ID:              httpx.NewID(),
				StudentID:       actor.ID,
				VideoID:         videoID,
				TotalDuration:   dur,
				VideoTitle:      video.Title,
				VideoSubject:    video.Subject,
				VideoTopic:      video.Topic,
				UploadedBy:      video.UploadedBy,
				ViewingSessions: []ViewingSession{},
				CreatedAt:       now,
			}
		} else if err != nil {
			return VideoProgress{}, err
		}
		cur.ViewingSessions = append(cur.ViewingSessions, ViewingSession{ID: sessionID, StartTime: now, EndTime: now})
		cur.LastWatchedAt = now
		cur.UpdatedAt = now
		ComputeMetrics(&cur, now)
		if err := upsertVP(r.Context(), tx, cur, isNew); err != nil {
			return VideoProgress{}, err
		}
		return cur, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	lastPos := 0.0
	if len(vp.ViewingSessions) > 1 {
		lastPos = vp.ViewingSessions[len(vp.ViewingSessions)-2].LastPosition
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Sesión de vídeo iniciada",
		"data": map[string]any{
			"sessionId":       sessionID,
			"currentProgress": vp.ProgressPercentage,
			"lastPosition":    lastPos,
			"totalDuration":   vp.TotalDuration,
		},
	})
}

func (h *Handler) GetProgress(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	videoID, err := httpx.ParseObjectID(r.PathValue("videoId"), "videoId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	vp, err := scanVP(h.Pool.QueryRow(r.Context(), "SELECT "+vpCols+" FROM video_progresses WHERE student_id = $1 AND video_id = $2", actor.ID, videoID))
	if pgplatform.IsNoRows(err) {
		httpx.WriteData(w, http.StatusOK, ProgressResult{Status: "not_started"})
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.populateVideos(r.Context(), []VideoProgress{vp})[0])
}

func (h *Handler) resolveTargetStudent(w http.ResponseWriter, r *http.Request) (string, bool) {
	actor, _ := httpx.UserFromContext(r.Context())
	if actor.Role == "student" {
		return actor.ID, true
	}
	raw := strings.TrimSpace(r.URL.Query().Get("studentId"))
	if raw == "" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "Se requiere el identificador del estudiante"), h.IsProduction)
		return "", false
	}
	sid, err := httpx.ParseObjectID(raw, "Identificador de estudiante")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return "", false
	}
	if err := access.AssertStudentAccess(r.Context(), h.Pool, actor, sid); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return "", false
	}
	return sid, true
}

func (h *Handler) subjectStats(ctx context.Context, studentID string) ([]map[string]any, error) {
	rows, err := h.Pool.Query(ctx, `
		SELECT video_subject,
		       COUNT(*)::int,
		       COUNT(*) FILTER (WHERE is_completed)::int,
		       ROUND(((COUNT(*) FILTER (WHERE is_completed))::numeric / NULLIF(COUNT(*), 0)) * 100, 1)::double precision,
		       ROUND((SUM(watch_time) / 3600.0)::numeric, 2)::double precision,
		       ROUND(AVG(progress_percentage)::numeric, 1)::double precision,
		       MAX(last_watched_at)
		FROM video_progresses
		WHERE student_id = $1
		GROUP BY video_subject
		ORDER BY 4 DESC
	`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var subject string
		var total, completed int
		var compRate, hours, avgProg float64
		var lastWatched time.Time
		if err := rows.Scan(&subject, &total, &completed, &compRate, &hours, &avgProg, &lastWatched); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"subject":             subject,
			"totalVideos":         total,
			"completedVideos":     completed,
			"completionRate":      compRate,
			"totalWatchTimeHours": hours,
			"averageProgress":     avgProg,
			"lastWatched":         lastWatched,
		})
	}
	return out, nil
}

func (h *Handler) populateVideos(ctx context.Context, items []VideoProgress) []map[string]any {
	vidIDs := make([]string, 0, len(items))
	upIDs := make([]string, 0, len(items))
	for _, vp := range items {
		vidIDs = append(vidIDs, vp.VideoID)
		upIDs = append(upIDs, vp.UploadedBy)
	}
	vMap := map[string]map[string]any{}
	if len(vidIDs) > 0 {
		rows, err := h.Pool.Query(ctx, "SELECT id, title, subject, topic, duration, views, likes, youtube_id FROM class_videos WHERE id = ANY($1)", vidIDs)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, title, subject, topic, ytID string
				var dur *int
				var views, likes int
				if rows.Scan(&id, &title, &subject, &topic, &dur, &views, &likes, &ytID) == nil {
					vMap[id] = map[string]any{
						"_id": id, "title": title, "subject": subject, "topic": topic,
						"duration": dur, "views": views, "likes": likes,
						"youtubeId": ytID, "thumbnailUrl": httpx.YouTubeThumbnailURL(ytID),
					}
				}
			}
		}
	}
	uMap := users.LoadPublicRefs(ctx, h.Pool, upIDs)
	out := make([]map[string]any, 0, len(items))
	for _, vp := range items {
		out = append(out, map[string]any{
			"_id":                vp.ID,
			"studentId":          vp.StudentID,
			"videoId":            vMap[vp.VideoID],
			"watchTime":          vp.WatchTime,
			"totalDuration":      vp.TotalDuration,
			"progressPercentage": vp.ProgressPercentage,
			"status":             vp.Status,
			"isCompleted":        vp.IsCompleted,
			"completedAt":        vp.CompletedAt,
			"lastWatchedAt":      vp.LastWatchedAt,
			"videoTitle":         vp.VideoTitle,
			"videoSubject":       vp.VideoSubject,
			"videoTopic":         vp.VideoTopic,
			"uploadedBy":         uMap[vp.UploadedBy],
		})
	}
	return out
}

func (h *Handler) StudentStats(w http.ResponseWriter, r *http.Request) {
	sid, ok := h.resolveTargetStudent(w, r)
	if !ok {
		return
	}
	bySubject, err := h.subjectStats(r.Context(), sid)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var total, completed int
	var watchSum, avg float64
	if err := h.Pool.QueryRow(r.Context(), `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE is_completed)::int,
		       COALESCE(SUM(watch_time), 0)::double precision,
		       COALESCE(ROUND(AVG(progress_percentage)::numeric, 1), 0)::double precision
		FROM video_progresses WHERE student_id = $1
	`, sid).Scan(&total, &completed, &watchSum, &avg); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, map[string]any{
		"bySubject": bySubject,
		"overall": map[string]any{
			"totalVideosWatched":    total,
			"totalCompletedVideos":  completed,
			"totalWatchTimeHours":   math.Round(watchSum/3600*100) / 100,
			"averageCompletionRate": avg,
		},
	})
}

func (h *Handler) BySubject(w http.ResponseWriter, r *http.Request) {
	sid, ok := h.resolveTargetStudent(w, r)
	if !ok {
		return
	}
	subject := strings.TrimSpace(r.PathValue("subject"))
	if subject == "" || len([]rune(subject)) > 100 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "subject", Message: "Materia inválida"}), h.IsProduction)
		return
	}
	items, err := h.queryList(r.Context(), "WHERE student_id = $1 AND video_subject = $2 ORDER BY last_watched_at DESC", sid, subject)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.populateVideos(r.Context(), items))
}

func (h *Handler) MostWatched(w http.ResponseWriter, r *http.Request) {
	sid, ok := h.resolveTargetStudent(w, r)
	if !ok {
		return
	}
	_, limit := httpx.ParsePagination(r, 10, 50)
	items, err := h.queryList(r.Context(), "WHERE student_id = $1 ORDER BY watch_time DESC, progress_percentage DESC LIMIT $2", sid, limit)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.populateVideos(r.Context(), items))
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	sid, ok := h.resolveTargetStudent(w, r)
	if !ok {
		return
	}
	stats, err := h.subjectStats(r.Context(), sid)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	most, err := h.queryList(r.Context(), "WHERE student_id = $1 ORDER BY watch_time DESC, progress_percentage DESC LIMIT 5", sid)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	recent, err := h.queryList(r.Context(), "WHERE student_id = $1 ORDER BY last_watched_at DESC LIMIT 10", sid)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	completed, err := h.queryList(r.Context(), "WHERE student_id = $1 AND is_completed ORDER BY completed_at DESC LIMIT 5", sid)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, map[string]any{
		"subjectStats":      stats,
		"mostWatched":       h.populateVideos(r.Context(), most),
		"recentProgress":    h.populateVideos(r.Context(), recent),
		"recentlyCompleted": h.populateVideos(r.Context(), completed),
	})
}

func (h *Handler) queryList(ctx context.Context, suffix string, args ...any) ([]VideoProgress, error) {
	rows, err := h.Pool.Query(ctx, "SELECT "+vpCols+" FROM video_progresses "+suffix, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]VideoProgress, 0)
	for rows.Next() {
		vp, err := scanVP(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, vp)
	}
	return items, nil
}
