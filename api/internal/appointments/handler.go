package appointments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"copernico-api/internal/httpx"
	"copernico-api/internal/notifications"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

const (
	defaultDurationMinutes = 60
	upcomingLimit          = 20
	courseListLimit        = 100

	apptCols = `id, student_id, tutor_id, course_id, topic, starts_at, ends_at,
		duration_minutes, location, meeting_link, status, cancelled_by,
		cancellation_reason, completed_at, internal_notes, student_rating,
		student_feedback, tutor_rating, tutor_feedback, created_at, updated_at`
)

var (
	AllStatuses    = []string{"pending", "confirmed", "rejected", "cancelled", "completed"}
	ActiveStatuses = []string{"pending", "confirmed"}
)

type InternalNote struct {
	AuthorID  string    `json:"authorId"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

type Appointment struct {
	ID                 string         `json:"_id"`
	StudentID          string         `json:"studentId"`
	TutorID            string         `json:"tutorId"`
	CourseID           string         `json:"courseId"`
	Topic              string         `json:"topic,omitempty"`
	StartsAt           time.Time      `json:"startsAt"`
	EndsAt             time.Time      `json:"endsAt"`
	DurationMinutes    int            `json:"durationMinutes"`
	Location           string         `json:"location"`
	MeetingLink        string         `json:"meetingLink,omitempty"`
	Status             string         `json:"status"`
	CancelledBy        *string        `json:"cancelledBy,omitempty"`
	CancellationReason *string        `json:"cancellationReason,omitempty"`
	CompletedAt        *time.Time     `json:"completedAt,omitempty"`
	InternalNotes      []InternalNote `json:"internalNotes,omitempty"`
	StudentRating      *int           `json:"studentRating,omitempty"`
	StudentFeedback    *string        `json:"studentFeedback,omitempty"`
	TutorRating        *int           `json:"tutorRating,omitempty"`
	TutorFeedback      *string        `json:"tutorFeedback,omitempty"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
}

type Handler struct {
	Pool         *pgxpool.Pool
	IsProduction bool
}

func NewHandler(pool *pgxpool.Pool, isProduction bool) *Handler {
	return &Handler{Pool: pool, IsProduction: isProduction}
}

func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	role := func(roles []string, fn http.HandlerFunc) http.Handler {
		return auth(httpx.RequireRole(h.IsProduction, roles...)(fn))
	}
	mux.Handle("GET /api/appointments", auth(http.HandlerFunc(h.List)))
	mux.Handle("GET /api/appointments/upcoming", auth(http.HandlerFunc(h.Upcoming)))
	mux.Handle("GET /api/appointments/my-students", role([]string{"tutor"}, h.MyStudents))
	mux.Handle("GET /api/appointments/tutors/{tutorId}/courses", role([]string{"student"}, h.TutorCourses))
	mux.Handle("POST /api/appointments", role([]string{"student"}, h.Create))

	mux.Handle("GET /api/appointments/{id}", auth(http.HandlerFunc(h.GetByID)))
	mux.Handle("POST /api/appointments/{id}/confirm", role([]string{"tutor"}, h.Confirm))
	mux.Handle("POST /api/appointments/{id}/reject", role([]string{"tutor"}, h.Reject))
	mux.Handle("POST /api/appointments/{id}/cancel", role([]string{"student", "tutor"}, h.Cancel))
	mux.Handle("POST /api/appointments/{id}/complete", role([]string{"tutor"}, h.Complete))
	mux.Handle("POST /api/appointments/{id}/notes", role([]string{"tutor", "admin"}, h.AddInternalNote))
	mux.Handle("POST /api/appointments/{id}/rate", role([]string{"student", "tutor"}, h.Rate))
}

func notFound() *httpx.AppError {
	return httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Cita no encontrada")
}

func invalidTransition() *httpx.AppError {
	return httpx.NewError(http.StatusConflict, "INVALID_TRANSITION", "La cita no admite esta acción en su estado actual")
}

func scanAppt(row pgx.Row) (Appointment, error) {
	var a Appointment
	var notesRaw []byte
	err := row.Scan(
		&a.ID, &a.StudentID, &a.TutorID, &a.CourseID, &a.Topic, &a.StartsAt, &a.EndsAt,
		&a.DurationMinutes, &a.Location, &a.MeetingLink, &a.Status, &a.CancelledBy,
		&a.CancellationReason, &a.CompletedAt, &notesRaw, &a.StudentRating,
		&a.StudentFeedback, &a.TutorRating, &a.TutorFeedback, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return Appointment{}, err
	}
	if len(notesRaw) > 0 {
		_ = json.Unmarshal(notesRaw, &a.InternalNotes)
	}
	return a, nil
}

func scopeClause(actor *httpx.Principal, args *[]any) string {
	switch actor.Role {
	case "admin":
		return "TRUE"
	case "tutor":
		*args = append(*args, actor.ID)
		return fmt.Sprintf("tutor_id = $%d", len(*args))
	default:
		*args = append(*args, actor.ID)
		return fmt.Sprintf("student_id = $%d", len(*args))
	}
}

func (h *Handler) loadAppointment(ctx context.Context, id string) (*Appointment, error) {
	a, err := scanAppt(h.Pool.QueryRow(ctx, "SELECT "+apptCols+" FROM appointments WHERE id = $1", id))
	if pgplatform.IsNoRows(err) {
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func canView(a *Appointment, actor *httpx.Principal) bool {
	return actor.Role == "admin" || a.StudentID == actor.ID || a.TutorID == actor.ID
}

func (h *Handler) toResponse(ctx context.Context, a *Appointment, actor *httpx.Principal) map[string]any {
	return h.toResponses(ctx, []Appointment{*a}, actor)[0]
}

func (h *Handler) toResponses(ctx context.Context, items []Appointment, actor *httpx.Principal) []map[string]any {
	userIDs := map[string]struct{}{}
	courseIDs := map[string]struct{}{}
	for _, a := range items {
		userIDs[a.StudentID] = struct{}{}
		userIDs[a.TutorID] = struct{}{}
		courseIDs[a.CourseID] = struct{}{}
	}
	uMap := users.LoadPublicRefs(ctx, h.Pool, keys(userIDs))
	cMap := map[string]map[string]any{}
	if len(courseIDs) > 0 {
		rows, err := h.Pool.Query(ctx, "SELECT id, title FROM courses WHERE id = ANY($1)", keys(courseIDs))
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, title string
				if rows.Scan(&id, &title) == nil {
					cMap[id] = map[string]any{"_id": id, "title": title}
				}
			}
		}
	}

	out := make([]map[string]any, 0, len(items))
	for _, a := range items {
		m := map[string]any{
			"_id":             a.ID,
			"studentId":       uMap[a.StudentID],
			"tutorId":         uMap[a.TutorID],
			"courseId":        cMap[a.CourseID],
			"startsAt":        a.StartsAt,
			"endsAt":          a.EndsAt,
			"durationMinutes": a.DurationMinutes,
			"location":        a.Location,
			"status":          a.Status,
			"createdAt":       a.CreatedAt,
			"updatedAt":       a.UpdatedAt,
		}
		if a.Topic != "" {
			m["topic"] = a.Topic
		}
		if a.MeetingLink != "" {
			m["meetingLink"] = a.MeetingLink
		}
		if a.CancelledBy != nil {
			m["cancelledBy"] = a.CancelledBy
		}
		if a.CancellationReason != nil {
			m["cancellationReason"] = a.CancellationReason
		}
		if a.CompletedAt != nil {
			m["completedAt"] = a.CompletedAt
		}
		if actor.Role == "admin" || a.TutorID == actor.ID {
			if a.InternalNotes == nil {
				m["internalNotes"] = []InternalNote{}
			} else {
				m["internalNotes"] = a.InternalNotes
			}
		}
		if a.StudentRating != nil {
			m["studentRating"] = *a.StudentRating
		}
		if a.StudentFeedback != nil {
			m["studentFeedback"] = *a.StudentFeedback
		}
		if a.TutorRating != nil {
			m["tutorRating"] = *a.TutorRating
		}
		if a.TutorFeedback != nil {
			m["tutorFeedback"] = *a.TutorFeedback
		}
		out = append(out, m)
	}
	return out
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		TutorID         string `json:"tutorId"`
		CourseID        string `json:"courseId"`
		StartsAt        string `json:"startsAt"`
		DurationMinutes *int   `json:"durationMinutes"`
		Location        string `json:"location"`
		Topic           string `json:"topic"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	tutorID, err := httpx.ParseObjectID(body.TutorID, "tutorId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	courseID, err := httpx.ParseObjectID(body.CourseID, "courseId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(body.StartsAt))
	if err != nil || !startsAt.After(time.Now()) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "startsAt", Message: "La cita debe ser en el futuro (ISO 8601 con zona horaria)"}), h.IsProduction)
		return
	}
	location := body.Location
	if location == "" {
		location = "virtual"
	}
	if location != "virtual" && location != "presencial" {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "location", Message: "Modalidad no válida"}), h.IsProduction)
		return
	}
	topic := strings.TrimSpace(body.Topic)
	if len([]rune(topic)) > 500 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "topic", Message: "Tema demasiado largo"}), h.IsProduction)
		return
	}

	var tpRaw []byte
	err = h.Pool.QueryRow(r.Context(), "SELECT tutor_profile FROM users WHERE id = $1 AND role = 'tutor' AND status = 'active'", tutorID).Scan(&tpRaw)
	var tp *users.TutorProfile
	if len(tpRaw) > 0 {
		_ = json.Unmarshal(tpRaw, &tp)
	}
	if err != nil || (tp != nil && tp.Available != nil && !*tp.Available) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusUnprocessableEntity, "TUTOR_UNAVAILABLE", "El tutor no está disponible para citas"), h.IsProduction)
		return
	}
	var courseOK bool
	if err := h.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM courses WHERE id = $1 AND instructor_id = $2 AND is_published)", courseID, tutorID).Scan(&courseOK); err != nil || !courseOK {
		httpx.WriteError(w, r, httpx.NewError(http.StatusUnprocessableEntity, "COURSE_UNAVAILABLE", "El curso no está disponible con este tutor"), h.IsProduction)
		return
	}

	duration := defaultDurationMinutes
	if tp != nil && tp.AppointmentDuration != nil {
		duration = *tp.AppointmentDuration
	}
	if body.DurationMinutes != nil {
		if *body.DurationMinutes < 15 || *body.DurationMinutes > 240 {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "durationMinutes", Message: "La duración debe estar entre 15 y 240 minutos"}), h.IsProduction)
			return
		}
		duration = *body.DurationMinutes
	}
	endsAt := startsAt.Add(time.Duration(duration) * time.Minute)

	created, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (*Appointment, error) {
		// Row lock on the tutor strictly serializes concurrent bookings.
		var sv int
		if err := tx.QueryRow(r.Context(), "SELECT schedule_version FROM users WHERE id = $1 FOR UPDATE", tutorID).Scan(&sv); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(r.Context(), "UPDATE users SET schedule_version = schedule_version + 1 WHERE id = $1", tutorID); err != nil {
			return nil, err
		}
		var overlap int
		if err := tx.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM appointments
			WHERE tutor_id = $1 AND status = ANY($2) AND starts_at < $3 AND ends_at > $4
		`, tutorID, ActiveStatuses, endsAt.UTC(), startsAt.UTC()).Scan(&overlap); err != nil {
			return nil, err
		}
		if overlap > 0 {
			return nil, httpx.NewError(http.StatusConflict, "SLOT_UNAVAILABLE", "El tutor ya tiene una cita en ese horario")
		}
		now := time.Now().UTC()
		a := &Appointment{
			ID:              httpx.NewID(),
			StudentID:       actor.ID,
			TutorID:         tutorID,
			CourseID:        courseID,
			Topic:           topic,
			StartsAt:        startsAt.UTC(),
			EndsAt:          endsAt.UTC(),
			DurationMinutes: duration,
			Location:        location,
			Status:          "pending",
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO appointments (
				id, student_id, tutor_id, course_id, topic, starts_at, ends_at,
				duration_minutes, location, status, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		`, a.ID, a.StudentID, a.TutorID, a.CourseID, a.Topic, a.StartsAt, a.EndsAt, a.DurationMinutes, a.Location, a.Status, a.CreatedAt, a.UpdatedAt); err != nil {
			return nil, err
		}
		aid := a.ID
		if err := notifications.CreateSystem(r.Context(), tx, notifications.Notification{
			UserID:             tutorID,
			RelatedAppointment: &aid,
			Category:           "appointment",
			Type:               "appointment_requested",
			Title:              "Nueva solicitud de cita",
			Message:            "Tienes una solicitud de cita pendiente de confirmar.",
			AllowResponse:      true,
			ResponseOptions:    []string{"confirm", "decline"},
		}); err != nil {
			return nil, err
		}
		return a, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusCreated, h.toResponse(r.Context(), created, actor))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	q := r.URL.Query()
	args := []any{}
	conds := []string{scopeClause(actor, &args)}
	if st := q.Get("status"); st != "" {
		if !slices.Contains(AllStatuses, st) {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "status", Message: "Estado inválido"}), h.IsProduction)
			return
		}
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	if from := q.Get("from"); from != "" {
		t, err := time.Parse(time.RFC3339, from)
		if err != nil {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "from", Message: "Fecha inválida"}), h.IsProduction)
			return
		}
		args = append(args, t)
		conds = append(conds, fmt.Sprintf("starts_at >= $%d", len(args)))
	}
	if to := q.Get("to"); to != "" {
		t, err := time.Parse(time.RFC3339, to)
		if err != nil {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "to", Message: "Fecha inválida"}), h.IsProduction)
			return
		}
		args = append(args, t)
		conds = append(conds, fmt.Sprintf("starts_at <= $%d", len(args)))
	}
	_, limit := httpx.ParsePagination(r, 50, 100)
	args = append(args, limit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM appointments WHERE %s ORDER BY starts_at ASC LIMIT $%d", apptCols, strings.Join(conds, " AND "), len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	items := make([]Appointment, 0)
	for rows.Next() {
		a, err := scanAppt(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		items = append(items, a)
	}
	httpx.WriteData(w, http.StatusOK, h.toResponses(r.Context(), items, actor))
}

func (h *Handler) Upcoming(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	args := []any{}
	scope := scopeClause(actor, &args)
	args = append(args, ActiveStatuses, time.Now().UTC(), upcomingLimit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM appointments WHERE %s AND status = ANY($%d) AND starts_at >= $%d ORDER BY starts_at ASC LIMIT $%d",
			apptCols, scope, len(args)-2, len(args)-1, len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	items := make([]Appointment, 0)
	for rows.Next() {
		a, err := scanAppt(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		items = append(items, a)
	}
	httpx.WriteData(w, http.StatusOK, h.toResponses(r.Context(), items, actor))
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	a, err := h.loadAppointment(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if !canView(a, actor) {
		httpx.WriteError(w, r, notFound(), h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.toResponse(r.Context(), a, actor))
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	a, err := h.loadAppointment(r.Context(), id)
	if err != nil || a.TutorID != actor.ID {
		httpx.WriteError(w, r, notFound(), h.IsProduction)
		return
	}
	var body struct {
		MeetingLink string `json:"meetingLink"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, true); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	link := strings.TrimSpace(body.MeetingLink)
	if link != "" && (len([]rune(link)) > 500 || !httpx.IsValidHTTPURL(link)) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "meetingLink", Message: "El enlace debe usar HTTP o HTTPS"}), h.IsProduction)
		return
	}

	updated, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (*Appointment, error) {
		now := time.Now().UTC()
		doc, err := scanAppt(tx.QueryRow(r.Context(), `
			UPDATE appointments
			SET status = 'confirmed',
			    meeting_link = CASE WHEN $1 <> '' THEN $1 ELSE meeting_link END,
			    updated_at = $2
			WHERE id = $3 AND status = 'pending' AND starts_at > $2
			RETURNING `+apptCols, link, now, a.ID))
		if pgplatform.IsNoRows(err) {
			return nil, invalidTransition()
		}
		if err != nil {
			return nil, err
		}
		enrollEntry, _ := json.Marshal(map[string]any{"student": doc.StudentID, "enrolledAt": now, "progress": 0, "completed": false})
		if _, err := tx.Exec(r.Context(), `
			UPDATE courses
			SET enrolled_students = COALESCE(enrolled_students, '[]'::jsonb) || jsonb_build_array($1::jsonb),
			    updated_at = $2
			WHERE id = $3
			  AND NOT (COALESCE(enrolled_students, '[]'::jsonb) @> jsonb_build_array(jsonb_build_object('student', $4::text)))
		`, enrollEntry, now, doc.CourseID, doc.StudentID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE users
			SET student_profile = jsonb_set(
				COALESCE(student_profile, '{}'::jsonb),
				'{enrolledCourses}',
				CASE
					WHEN COALESCE(student_profile->'enrolledCourses', '[]'::jsonb) @> to_jsonb($1::text)
					THEN COALESCE(student_profile->'enrolledCourses', '[]'::jsonb)
					ELSE COALESCE(student_profile->'enrolledCourses', '[]'::jsonb) || to_jsonb($1::text)
				END,
				true
			)
			WHERE id = $2
		`, doc.CourseID, doc.StudentID); err != nil {
			return nil, err
		}
		aid := doc.ID
		if err := notifications.CreateSystem(r.Context(), tx, notifications.Notification{
			UserID:             doc.StudentID,
			RelatedAppointment: &aid,
			Category:           "appointment",
			Type:               "appointment_confirmed",
			Title:              "Cita confirmada",
			Message:            "Tu cita fue confirmada y el curso se añadió a tus cursos.",
		}); err != nil {
			return nil, err
		}
		return &doc, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.toResponse(r.Context(), updated, actor))
}

func (h *Handler) closeAppt(w http.ResponseWriter, r *http.Request, from []string, to string, tutorOnly bool) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	a, err := h.loadAppointment(r.Context(), id)
	if err != nil || (tutorOnly && a.TutorID != actor.ID) || (!tutorOnly && !canView(a, actor)) {
		httpx.WriteError(w, r, notFound(), h.IsProduction)
		return
	}
	var body struct {
		Reason *string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, true); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var reason *string
	if body.Reason != nil {
		trimmed := strings.TrimSpace(*body.Reason)
		if len([]rune(trimmed)) > 500 {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "reason", Message: "Motivo demasiado largo"}), h.IsProduction)
			return
		}
		reason = &trimmed
	}
	notifyUser := a.StudentID
	notifyType, notifyTitle, notifyMsg := "appointment_rejected", "Cita rechazada", "Tu solicitud de cita fue rechazada."
	if to == "cancelled" {
		if actor.ID == a.StudentID {
			notifyUser = a.TutorID
		}
		notifyType, notifyTitle, notifyMsg = "appointment_cancelled", "Cita cancelada", "Una de tus citas fue cancelada."
	}

	updated, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (*Appointment, error) {
		now := time.Now().UTC()
		doc, err := scanAppt(tx.QueryRow(r.Context(), `
			UPDATE appointments
			SET status = $1, cancelled_by = $2, cancellation_reason = $3, updated_at = $4
			WHERE id = $5 AND status = ANY($6)
			RETURNING `+apptCols, to, actor.ID, reason, now, a.ID, from))
		if pgplatform.IsNoRows(err) {
			return nil, invalidTransition()
		}
		if err != nil {
			return nil, err
		}
		aid := doc.ID
		if err := notifications.CreateSystem(r.Context(), tx, notifications.Notification{
			UserID:             notifyUser,
			RelatedAppointment: &aid,
			Category:           "appointment",
			Type:               notifyType,
			Title:              notifyTitle,
			Message:            notifyMsg,
		}); err != nil {
			return nil, err
		}
		return &doc, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.toResponse(r.Context(), updated, actor))
}

func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) {
	h.closeAppt(w, r, []string{"pending"}, "rejected", true)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	h.closeAppt(w, r, ActiveStatuses, "cancelled", false)
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	a, err := h.loadAppointment(r.Context(), id)
	if err != nil || a.TutorID != actor.ID {
		httpx.WriteError(w, r, notFound(), h.IsProduction)
		return
	}
	if a.Status != "confirmed" {
		httpx.WriteError(w, r, invalidTransition(), h.IsProduction)
		return
	}
	now := time.Now().UTC()
	if a.StartsAt.After(now) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusConflict, "NOT_STARTED", "La cita solo puede completarse después de su inicio"), h.IsProduction)
		return
	}
	updated, err := scanAppt(h.Pool.QueryRow(r.Context(), `
		UPDATE appointments SET status = 'completed', completed_at = $1, updated_at = $1
		WHERE id = $2 AND status = 'confirmed'
		RETURNING `+apptCols, now, a.ID))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, invalidTransition(), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.toResponse(r.Context(), &updated, actor))
}

func (h *Handler) AddInternalNote(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	a, err := h.loadAppointment(r.Context(), id)
	if err != nil || !canView(a, actor) {
		httpx.WriteError(w, r, notFound(), h.IsProduction)
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	note := strings.TrimSpace(body.Note)
	if note == "" || len([]rune(note)) > 1000 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "note", Message: "La nota es obligatoria (máximo 1000 caracteres)"}), h.IsProduction)
		return
	}
	now := time.Now().UTC()
	entry, _ := json.Marshal(InternalNote{AuthorID: actor.ID, Note: note, CreatedAt: now})
	updated, err := scanAppt(h.Pool.QueryRow(r.Context(), `
		UPDATE appointments
		SET internal_notes = COALESCE(internal_notes, '[]'::jsonb) || jsonb_build_array($1::jsonb),
		    updated_at = $2
		WHERE id = $3
		RETURNING `+apptCols, entry, now, a.ID))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusCreated, h.toResponse(r.Context(), &updated, actor))
}

func (h *Handler) Rate(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	a, err := h.loadAppointment(r.Context(), id)
	if err != nil || !canView(a, actor) {
		httpx.WriteError(w, r, notFound(), h.IsProduction)
		return
	}
	if a.Status != "completed" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusConflict, "NOT_COMPLETED", "Solo puedes calificar citas completadas"), h.IsProduction)
		return
	}
	var body struct {
		Rating   int    `json:"rating"`
		Feedback string `json:"feedback"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if body.Rating < 1 || body.Rating > 5 || len([]rune(body.Feedback)) > 500 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "rating", Message: "Calificación entre 1 y 5"}), h.IsProduction)
		return
	}
	ratingCol, fbCol := "tutor_rating", "tutor_feedback"
	if a.StudentID == actor.ID {
		ratingCol, fbCol = "student_rating", "student_feedback"
	}
	updated, err := scanAppt(h.Pool.QueryRow(r.Context(),
		fmt.Sprintf("UPDATE appointments SET %s = $1, %s = $2, updated_at = $3 WHERE id = $4 AND status = 'completed' AND %s IS NULL RETURNING %s",
			ratingCol, fbCol, ratingCol, apptCols),
		body.Rating, strings.TrimSpace(body.Feedback), time.Now().UTC(), a.ID,
	))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusConflict, "ALREADY_RATED", "Ya calificaste esta cita"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.toResponse(r.Context(), &updated, actor))
}

func (h *Handler) TutorCourses(w http.ResponseWriter, r *http.Request) {
	tutorID, err := httpx.ParseObjectID(r.PathValue("tutorId"), "tutorId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	rows, err := h.Pool.Query(r.Context(), `
		SELECT id, title, category, level FROM courses
		WHERE instructor_id = $1 AND is_published
		ORDER BY title ASC LIMIT $2
	`, tutorID, courseListLimit)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	courses := make([]map[string]any, 0)
	for rows.Next() {
		var id, title, category, level string
		if err := rows.Scan(&id, &title, &category, &level); err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		courses = append(courses, map[string]any{"_id": id, "title": title, "category": category, "level": level})
	}
	httpx.WriteData(w, http.StatusOK, courses)
}

func (h *Handler) MyStudents(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	rows, err := h.Pool.Query(r.Context(), `
		SELECT DISTINCT u.id FROM appointments a
		JOIN users u ON u.id = a.student_id
		WHERE a.tutor_id = $1 AND a.status = ANY($2) AND u.status = 'active'
	`, actor.ID, []string{"confirmed", "completed"})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	uMap := users.LoadPublicRefs(r.Context(), h.Pool, ids)
	students := make([]users.PublicRef, 0, len(ids))
	for _, id := range ids {
		if u, ok := uMap[id]; ok {
			students = append(students, u)
		}
	}
	httpx.WriteData(w, http.StatusOK, students)
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
