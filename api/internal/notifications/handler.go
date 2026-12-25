package notifications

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
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

const (
	defaultExpiry = 30 * 24 * time.Hour

	notifCols = `id, user_id, title, message, type, priority, category, action_url, action_label,
		related_appointment_id, related_user_id, allow_response, response_options,
		user_response, responded_at, response_data, read, sent, delivered,
		delivery_method, delivery_log, scheduled_for, expires_at, sent_at, batch_id,
		is_reminder, reminder_for, reminder_count, max_reminders, interaction_log,
		created_by, updated_by, created_at, updated_at`
)

var (
	validTypes = []string{
		"appointment_reminder", "assignment_due", "new_material", "grade_posted",
		"progress_update", "system_alert", "message_received", "appointment_confirmed",
		"appointment_cancelled", "appointment_requested", "appointment_rejected",
		"extension_approved", "report_ready", "welcome", "announcement", "custom",
	}
	validPriorities = []string{"low", "medium", "high", "urgent"}
	validCategories = []string{"academic", "appointment", "assignment", "system", "communication", "marketing"}
)

type Interaction struct {
	Action    string    `json:"action"`
	Timestamp time.Time `json:"timestamp"`
	Details   any       `json:"details,omitempty"`
}

type DeliveryLog struct {
	Method string    `json:"method"`
	SentAt time.Time `json:"sentAt"`
	Status string    `json:"status"`
	Error  string    `json:"error,omitempty"`
}

type Notification struct {
	ID                 string        `json:"_id"`
	UserID             string        `json:"userId"`
	Title              string        `json:"title"`
	Message            string        `json:"message"`
	Type               string        `json:"type"`
	Priority           string        `json:"priority"`
	Category           string        `json:"category"`
	ActionURL          string        `json:"actionUrl,omitempty"`
	ActionLabel        string        `json:"actionLabel,omitempty"`
	RelatedAppointment *string       `json:"relatedAppointment,omitempty"`
	RelatedUser        *string       `json:"relatedUser,omitempty"`
	AllowResponse      bool          `json:"allowResponse"`
	ResponseOptions    []string      `json:"responseOptions,omitempty"`
	UserResponse       string        `json:"userResponse,omitempty"`
	RespondedAt        *time.Time    `json:"respondedAt,omitempty"`
	ResponseData       any           `json:"responseData,omitempty"`
	Read               bool          `json:"read"`
	Sent               bool          `json:"sent"`
	Delivered          bool          `json:"delivered"`
	DeliveryMethod     []string      `json:"deliveryMethod,omitempty"`
	DeliveryLog        []DeliveryLog `json:"deliveryLog,omitempty"`
	ScheduledFor       *time.Time    `json:"scheduledFor,omitempty"`
	ExpiresAt          time.Time     `json:"expiresAt"`
	SentAt             *time.Time    `json:"sentAt,omitempty"`
	BatchID            string        `json:"batchId,omitempty"`
	IsReminder         bool          `json:"isReminder,omitempty"`
	ReminderFor        *string       `json:"reminderFor,omitempty"`
	ReminderCount      int           `json:"reminderCount,omitempty"`
	MaxReminders       int           `json:"maxReminders,omitempty"`
	InteractionLog     []Interaction `json:"interactionLog,omitempty"`
	CreatedBy          *string       `json:"createdBy,omitempty"`
	UpdatedBy          *string       `json:"updatedBy,omitempty"`
	CreatedAt          time.Time     `json:"createdAt"`
	UpdatedAt          time.Time     `json:"updatedAt"`
}

// CreateSystem inserts an in-app notification inside or outside a PostgreSQL transaction.
func CreateSystem(ctx context.Context, db pgplatform.DBTX, n Notification) error {
	now := time.Now().UTC()
	if n.ID == "" {
		n.ID = httpx.NewID()
	}
	if n.Priority == "" {
		n.Priority = "medium"
	}
	if n.Category == "" {
		n.Category = "system"
	}
	if len(n.DeliveryMethod) == 0 {
		n.DeliveryMethod = []string{"in_app"}
	}
	if n.ExpiresAt.IsZero() {
		n.ExpiresAt = now.Add(defaultExpiry)
	}
	if n.MaxReminders == 0 {
		n.MaxReminders = 3
	}
	n.CreatedAt = now
	n.UpdatedAt = now
	_, err := db.Exec(ctx, `
		INSERT INTO notifications (
			id, user_id, title, message, type, priority, category, action_url, action_label,
			related_appointment_id, related_user_id, allow_response, response_options,
			user_response, responded_at, response_data, read, sent, delivered,
			delivery_method, delivery_log, scheduled_for, expires_at, sent_at, batch_id,
			is_reminder, reminder_for, reminder_count, max_reminders, interaction_log,
			created_by, updated_by, created_at, updated_at
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34
		)
	`,
		n.ID, n.UserID, n.Title, n.Message, n.Type, n.Priority, n.Category, n.ActionURL, n.ActionLabel,
		n.RelatedAppointment, n.RelatedUser, n.AllowResponse, n.ResponseOptions,
		n.UserResponse, n.RespondedAt, marshalOpt(n.ResponseData), n.Read, n.Sent, n.Delivered,
		n.DeliveryMethod, marshalArr(n.DeliveryLog), n.ScheduledFor, n.ExpiresAt, n.SentAt, n.BatchID,
		n.IsReminder, n.ReminderFor, n.ReminderCount, n.MaxReminders, marshalArr(n.InteractionLog),
		n.CreatedBy, n.UpdatedBy, n.CreatedAt, n.UpdatedAt,
	)
	return err
}

// BuildReminder builds a follow-up reminder without the legacy remarkCount NaN bug.
func BuildReminder(src Notification, now time.Time) *Notification {
	if src.MaxReminders > 0 && src.ReminderCount >= src.MaxReminders {
		return nil
	}
	sched := now.Add(24 * time.Hour)
	parent := src.ID
	return &Notification{
		ID:                 httpx.NewID(),
		UserID:             src.UserID,
		Title:              src.Title,
		Message:            src.Message,
		Type:               src.Type,
		Priority:           src.Priority,
		Category:           src.Category,
		RelatedAppointment: src.RelatedAppointment,
		RelatedUser:        src.RelatedUser,
		DeliveryMethod:     src.DeliveryMethod,
		IsReminder:         true,
		ReminderFor:        &parent,
		ReminderCount:      src.ReminderCount + 1,
		MaxReminders:       src.MaxReminders,
		ScheduledFor:       &sched,
		ExpiresAt:          now.Add(defaultExpiry),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
}

type Handler struct {
	Pool         *pgxpool.Pool
	IsProduction bool
}

func NewHandler(pool *pgxpool.Pool, isProduction bool) *Handler {
	return &Handler{Pool: pool, IsProduction: isProduction}
}

func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	admin := func(fn http.HandlerFunc) http.Handler {
		return auth(httpx.RequireRole(h.IsProduction, "admin")(fn))
	}
	mux.Handle("GET /api/notifications", auth(http.HandlerFunc(h.List)))
	mux.Handle("GET /api/notifications/unread-count", auth(http.HandlerFunc(h.UnreadCount)))
	mux.Handle("GET /api/notifications/stats", auth(http.HandlerFunc(h.Stats)))
	mux.Handle("PATCH /api/notifications/read-all", auth(http.HandlerFunc(h.MarkAllRead)))
	mux.Handle("GET /api/notifications/{id}", auth(http.HandlerFunc(h.GetByID)))
	mux.Handle("PATCH /api/notifications/{id}/read", auth(http.HandlerFunc(h.MarkRead)))
	mux.Handle("PATCH /api/notifications/{id}/click", auth(http.HandlerFunc(h.RecordClick)))
	mux.Handle("POST /api/notifications/{id}/respond", auth(http.HandlerFunc(h.Respond)))
	mux.Handle("DELETE /api/notifications/{id}", auth(http.HandlerFunc(h.Delete)))
	mux.Handle("POST /api/notifications", admin(h.Create))
	mux.Handle("POST /api/notifications/bulk", admin(h.CreateBulk))
}

func scanNotif(row pgx.Row) (Notification, error) {
	var n Notification
	var respDataRaw, delLogRaw, intLogRaw []byte
	err := row.Scan(
		&n.ID, &n.UserID, &n.Title, &n.Message, &n.Type, &n.Priority, &n.Category, &n.ActionURL, &n.ActionLabel,
		&n.RelatedAppointment, &n.RelatedUser, &n.AllowResponse, &n.ResponseOptions,
		&n.UserResponse, &n.RespondedAt, &respDataRaw, &n.Read, &n.Sent, &n.Delivered,
		&n.DeliveryMethod, &delLogRaw, &n.ScheduledFor, &n.ExpiresAt, &n.SentAt, &n.BatchID,
		&n.IsReminder, &n.ReminderFor, &n.ReminderCount, &n.MaxReminders, &intLogRaw,
		&n.CreatedBy, &n.UpdatedBy, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return Notification{}, err
	}
	if len(respDataRaw) > 0 && string(respDataRaw) != "null" {
		_ = json.Unmarshal(respDataRaw, &n.ResponseData)
	}
	if len(delLogRaw) > 0 {
		_ = json.Unmarshal(delLogRaw, &n.DeliveryLog)
	}
	if len(intLogRaw) > 0 {
		_ = json.Unmarshal(intLogRaw, &n.InteractionLog)
	}
	return n, nil
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	page, limit := httpx.ParsePagination(r, 20, 100)
	q := r.URL.Query()
	conds := []string{"user_id = $1"}
	args := []any{actor.ID}
	if read := q.Get("read"); read != "" {
		args = append(args, read == "true")
		conds = append(conds, fmt.Sprintf("read = $%d", len(args)))
	}
	if typ := q.Get("type"); typ != "" {
		args = append(args, typ)
		conds = append(conds, fmt.Sprintf("type = $%d", len(args)))
	}
	if pr := q.Get("priority"); pr != "" {
		args = append(args, pr)
		conds = append(conds, fmt.Sprintf("priority = $%d", len(args)))
	}
	if cat := q.Get("category"); cat != "" {
		args = append(args, cat)
		conds = append(conds, fmt.Sprintf("category = $%d", len(args)))
	}
	where := "WHERE " + strings.Join(conds, " AND ")

	var total, unread int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM notifications "+where, args...).Scan(&total); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND NOT read", actor.ID).Scan(&unread); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := h.Pool.Query(r.Context(),
		fmt.Sprintf("SELECT %s FROM notifications %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d", notifCols, where, len(args)-1, len(args)),
		args...,
	)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		n, err := scanNotif(rows)
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		items = append(items, n)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success":     true,
		"data":        h.populateViews(r.Context(), items),
		"unreadCount": unread,
		"pagination":  httpx.NewPagination(page, limit, total),
	})
}

func (h *Handler) populateViews(ctx context.Context, items []Notification) []map[string]any {
	userIDs := map[string]struct{}{}
	apptIDs := map[string]struct{}{}
	for _, n := range items {
		if n.RelatedUser != nil {
			userIDs[*n.RelatedUser] = struct{}{}
		}
		if n.CreatedBy != nil {
			userIDs[*n.CreatedBy] = struct{}{}
		}
		if n.RelatedAppointment != nil {
			apptIDs[*n.RelatedAppointment] = struct{}{}
		}
	}

	apptMap := map[string]map[string]any{}
	if len(apptIDs) > 0 {
		rows, err := h.Pool.Query(ctx, `SELECT id, topic, starts_at, status, student_id FROM appointments WHERE id = ANY($1)`, mapKeys(apptIDs))
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, topic, status, studentID string
				var startsAt time.Time
				if rows.Scan(&id, &topic, &startsAt, &status, &studentID) == nil {
					userIDs[studentID] = struct{}{}
					apptMap[id] = map[string]any{"_id": id, "topic": topic, "startsAt": startsAt, "status": status, "studentId": studentID}
				}
			}
		}
	}

	userMap := users.LoadPublicRefs(ctx, h.Pool, mapKeys(userIDs))
	out := make([]map[string]any, 0, len(items))
	for _, n := range items {
		m := map[string]any{
			"_id": n.ID, "userId": n.UserID, "title": n.Title, "message": n.Message,
			"type": n.Type, "priority": n.Priority, "category": n.Category,
			"read": n.Read, "sent": n.Sent, "delivered": n.Delivered,
			"allowResponse": n.AllowResponse, "responseOptions": n.ResponseOptions,
			"createdAt": n.CreatedAt, "updatedAt": n.UpdatedAt,
		}
		if n.ActionURL != "" {
			m["actionUrl"] = n.ActionURL
		}
		if n.ActionLabel != "" {
			m["actionLabel"] = n.ActionLabel
		}
		if n.UserResponse != "" {
			m["userResponse"] = n.UserResponse
			m["respondedAt"] = n.RespondedAt
		}
		if n.RelatedAppointment != nil {
			if a, ok := apptMap[*n.RelatedAppointment]; ok {
				if sid, ok := a["studentId"].(string); ok {
					if su, ok := userMap[sid]; ok {
						a = map[string]any{"_id": a["_id"], "topic": a["topic"], "startsAt": a["startsAt"], "status": a["status"], "studentId": su}
					}
				}
				m["relatedAppointment"] = a
			}
		}
		if n.RelatedUser != nil {
			if u, ok := userMap[*n.RelatedUser]; ok {
				m["relatedUser"] = u
			}
		}
		if n.CreatedBy != nil {
			if u, ok := userMap[*n.CreatedBy]; ok {
				m["createdBy"] = u
			}
		}
		out = append(out, m)
	}
	return out
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	n, err := scanNotif(h.Pool.QueryRow(r.Context(), "SELECT "+notifCols+" FROM notifications WHERE id = $1", id))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Notificación no encontrada"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if n.UserID != actor.ID && actor.Role != "admin" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "Acceso denegado a esta notificación"), h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, h.populateViews(r.Context(), []Notification{n})[0])
}

func (h *Handler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var n int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND NOT read", actor.ID).Scan(&n); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, map[string]any{"unreadCount": n})
}

func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var ownerID string
	err = h.Pool.QueryRow(r.Context(), "SELECT user_id FROM notifications WHERE id = $1", id).Scan(&ownerID)
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Notificación no encontrada"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if ownerID != actor.ID {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No autorizado"), h.IsProduction)
		return
	}
	now := time.Now().UTC()
	entry, _ := json.Marshal(Interaction{Action: "viewed", Timestamp: now})
	if _, err := h.Pool.Exec(r.Context(), `
		UPDATE notifications
		SET read = TRUE, updated_at = $1,
		    interaction_log = COALESCE(interaction_log, '[]'::jsonb) || jsonb_build_array($2::jsonb)
		WHERE id = $3
	`, now, entry, id); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var unread int64
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND NOT read", actor.ID).Scan(&unread)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Notification marked as read", "unreadCount": unread})
}

func (h *Handler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	now := time.Now().UTC()
	entry, _ := json.Marshal(Interaction{Action: "viewed", Timestamp: now})
	q := `
		UPDATE notifications
		SET read = TRUE, updated_by = $1, updated_at = $2,
		    interaction_log = COALESCE(interaction_log, '[]'::jsonb) || jsonb_build_array($3::jsonb)
		WHERE user_id = $1 AND NOT read`
	args := []any{actor.ID, now, entry}
	if typ := r.URL.Query().Get("type"); typ != "" {
		args = append(args, typ)
		q += fmt.Sprintf(" AND type = $%d", len(args))
	}
	tag, err := h.Pool.Exec(r.Context(), q, args...)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Notifications marked as read", "updated": tag.RowsAffected()})
}

func (h *Handler) RecordClick(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var ownerID string
	err = h.Pool.QueryRow(r.Context(), "SELECT user_id FROM notifications WHERE id = $1", id).Scan(&ownerID)
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Notificación no encontrada"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if ownerID != actor.ID {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No autorizado"), h.IsProduction)
		return
	}
	now := time.Now().UTC()
	entry, _ := json.Marshal(Interaction{Action: "clicked", Timestamp: now})
	_, err = h.Pool.Exec(r.Context(), `
		UPDATE notifications
		SET updated_at = $1,
		    interaction_log = COALESCE(interaction_log, '[]'::jsonb) || jsonb_build_array($2::jsonb)
		WHERE id = $3
	`, now, entry, id)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Click recorded"})
}

func (h *Handler) Respond(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var body struct {
		Response string `json:"response"`
		Data     any    `json:"data"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	body.Response = strings.TrimSpace(body.Response)
	if body.Response == "" {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "response", Message: "Response is required"}), h.IsProduction)
		return
	}
	n, err := scanNotif(h.Pool.QueryRow(r.Context(), "SELECT "+notifCols+" FROM notifications WHERE id = $1", id))
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Notificación no encontrada"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if n.UserID != actor.ID {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No autorizado"), h.IsProduction)
		return
	}
	if !n.AllowResponse {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "This notification does not allow responses"), h.IsProduction)
		return
	}
	if len(n.ResponseOptions) > 0 && !slices.Contains(n.ResponseOptions, body.Response) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "BAD_REQUEST", "Invalid response"), h.IsProduction)
		return
	}
	now := time.Now().UTC()
	entry, _ := json.Marshal(Interaction{Action: "responded", Timestamp: now, Details: map[string]any{"response": body.Response, "data": body.Data}})
	updated, err := scanNotif(h.Pool.QueryRow(r.Context(), `
		UPDATE notifications
		SET read = TRUE, user_response = $1, responded_at = $2, response_data = $3, updated_at = $2,
		    interaction_log = COALESCE(interaction_log, '[]'::jsonb) || jsonb_build_array($4::jsonb)
		WHERE id = $5
		RETURNING `+notifCols, body.Response, now, marshalOpt(body.Data), entry, id))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Response recorded successfully", "data": updated})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	id, err := httpx.ParseObjectID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var ownerID string
	err = h.Pool.QueryRow(r.Context(), "SELECT user_id FROM notifications WHERE id = $1", id).Scan(&ownerID)
	if pgplatform.IsNoRows(err) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Notificación no encontrada"), h.IsProduction)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if ownerID != actor.ID && actor.Role != "admin" {
		httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, "FORBIDDEN", "No autorizado"), h.IsProduction)
		return
	}
	if _, err := h.Pool.Exec(r.Context(), "DELETE FROM notifications WHERE id = $1", id); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	var unread int64
	_ = h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND NOT read", actor.ID).Scan(&unread)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Notification deleted successfully", "unreadCount": unread})
}

// Stats aggregates notification counts per type and priority for actor.ID.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	runGroup := func(col string) ([]map[string]any, error) {
		rows, err := h.Pool.Query(r.Context(),
			fmt.Sprintf("SELECT %s, COUNT(*), COUNT(*) FILTER (WHERE read) FROM notifications WHERE user_id = $1 GROUP BY %s", col, col),
			actor.ID,
		)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			var key string
			var count, readCount int64
			if err := rows.Scan(&key, &count, &readCount); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{"_id": key, "count": count, "read": readCount})
		}
		return out, nil
	}
	byType, err := runGroup("type")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	byPriority, err := runGroup("priority")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteData(w, http.StatusOK, map[string]any{"byType": byType, "byPriority": byPriority})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		UserID             string   `json:"userId"`
		Title              string   `json:"title"`
		Message            string   `json:"message"`
		Type               string   `json:"type"`
		Priority           string   `json:"priority"`
		Category           string   `json:"category"`
		ActionURL          string   `json:"actionUrl"`
		ActionLabel        string   `json:"actionLabel"`
		RelatedAppointment string   `json:"relatedAppointment"`
		AllowResponse      bool     `json:"allowResponse"`
		ResponseOptions    []string `json:"responseOptions"`
		ScheduledFor       string   `json:"scheduledFor"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	uid, err := httpx.ParseObjectID(body.UserID, "userId")
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if strings.TrimSpace(body.Title) == "" || len([]rune(body.Title)) > 200 || strings.TrimSpace(body.Message) == "" || len([]rune(body.Message)) > 1000 || !slices.Contains(validTypes, body.Type) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "Título, mensaje o tipo inválido"}), h.IsProduction)
		return
	}
	if body.Priority != "" && !slices.Contains(validPriorities, body.Priority) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "priority", Message: "Prioridad inválida"}), h.IsProduction)
		return
	}
	if body.Category != "" && !slices.Contains(validCategories, body.Category) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "category", Message: "Categoría inválida"}), h.IsProduction)
		return
	}
	if body.AllowResponse && len(body.ResponseOptions) == 0 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "responseOptions", Message: "Response options are required when allowResponse is true"}), h.IsProduction)
		return
	}
	var schedPtr *time.Time
	if body.ScheduledFor != "" {
		t, err := time.Parse(time.RFC3339, body.ScheduledFor)
		if err != nil || !t.After(time.Now()) {
			httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "scheduledFor", Message: "Scheduled time must be in the future"}), h.IsProduction)
			return
		}
		schedPtr = &t
	}
	var userExists bool
	if err := h.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)", uid).Scan(&userExists); err != nil || !userExists {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "User not found"), h.IsProduction)
		return
	}
	var apptPtr *string
	if body.RelatedAppointment != "" {
		aid, err := httpx.ParseObjectID(body.RelatedAppointment, "relatedAppointment")
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		var apptExists bool
		if err := h.Pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM appointments WHERE id = $1)", aid).Scan(&apptExists); err != nil || !apptExists {
			httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Related appointment not found"), h.IsProduction)
			return
		}
		apptPtr = &aid
	}
	now := time.Now().UTC()
	n := Notification{
		ID:                 httpx.NewID(),
		UserID:             uid,
		Title:              strings.TrimSpace(body.Title),
		Message:            strings.TrimSpace(body.Message),
		Type:               body.Type,
		Priority:           defaultStr(body.Priority, "medium"),
		Category:           defaultStr(body.Category, "system"),
		ActionURL:          body.ActionURL,
		ActionLabel:        body.ActionLabel,
		RelatedAppointment: apptPtr,
		AllowResponse:      body.AllowResponse,
		ResponseOptions:    body.ResponseOptions,
		ScheduledFor:       schedPtr,
		Sent:               true,
		SentAt:             &now,
		DeliveryMethod:     []string{"in_app"},
		DeliveryLog:        []DeliveryLog{{Method: "in_app", SentAt: now, Status: "sent"}},
		CreatedBy:          &actor.ID,
		UpdatedBy:          &actor.ID,
	}
	if err := CreateSystem(r.Context(), h.Pool, n); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"success": true, "message": "Notification created successfully", "data": h.populateViews(r.Context(), []Notification{n})[0]})
}

func (h *Handler) CreateBulk(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		Users    []string `json:"users"`
		Title    string   `json:"title"`
		Message  string   `json:"message"`
		Type     string   `json:"type"`
		Priority string   `json:"priority"`
		Category string   `json:"category"`
		BatchID  string   `json:"batchId"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if len(body.Users) == 0 || strings.TrimSpace(body.Title) == "" || strings.TrimSpace(body.Message) == "" || !slices.Contains(validTypes, body.Type) {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Message: "Datos inválidos para notificación masiva"}), h.IsProduction)
		return
	}
	ids := make([]string, 0, len(body.Users))
	seen := map[string]struct{}{}
	for _, raw := range body.Users {
		id, err := httpx.ParseObjectID(raw, "userId")
		if err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	var count int64
	if err := h.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM users WHERE id = ANY($1)", ids).Scan(&count); err != nil || count != int64(len(ids)) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Some users not found"), h.IsProduction)
		return
	}
	now := time.Now().UTC()
	batchID := body.BatchID
	if batchID == "" {
		batchID = fmt.Sprintf("bulk_%d", now.UnixMilli())
	}
	_, err := pgplatform.WithTx(r.Context(), h.Pool, func(tx pgx.Tx) (struct{}, error) {
		for _, uid := range ids {
			if err := CreateSystem(r.Context(), tx, Notification{
				ID:             httpx.NewID(),
				UserID:         uid,
				Title:          strings.TrimSpace(body.Title),
				Message:        strings.TrimSpace(body.Message),
				Type:           body.Type,
				Priority:       defaultStr(body.Priority, "medium"),
				Category:       defaultStr(body.Category, "system"),
				BatchID:        batchID,
				Sent:           true,
				SentAt:         &now,
				DeliveryMethod: []string{"in_app"},
				DeliveryLog:    []DeliveryLog{{Method: "in_app", SentAt: now, Status: "sent"}},
				ExpiresAt:      now.Add(defaultExpiry),
				CreatedBy:      &actor.ID,
				UpdatedBy:      &actor.ID,
			}); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"success": true,
		"message": fmt.Sprintf("%d notifications created successfully", len(ids)),
		"data":    map[string]any{"count": len(ids), "batchId": batchID},
	})
}

func defaultStr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func mapKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func marshalOpt(v any) []byte {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func marshalArr(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return []byte("[]")
	}
	return b
}
