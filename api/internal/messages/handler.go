package messages

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"copernico-api/internal/access"
	"copernico-api/internal/httpx"
	"copernico-api/internal/notifications"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/users"
)

type Message struct {
	ID        string     `json:"_id"`
	Sender    string     `json:"sender"`
	Receiver  string     `json:"receiver"`
	Text      string     `json:"text"`
	Read      bool       `json:"read"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type Handler struct {
	Pool         *pgxpool.Pool
	IsProduction bool
}

func NewHandler(pool *pgxpool.Pool, isProduction bool) *Handler {
	return &Handler{Pool: pool, IsProduction: isProduction}
}

func (h *Handler) Register(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	mux.Handle("GET /api/messages/conversations", auth(http.HandlerFunc(h.Conversations)))
	mux.Handle("GET /api/messages/{otherUserId}", auth(http.HandlerFunc(h.History)))
	mux.Handle("POST /api/messages", auth(http.HandlerFunc(h.Create)))
	mux.Handle("PATCH /api/messages/{otherUserId}/read", auth(http.HandlerFunc(h.MarkRead)))
}

func (h *Handler) loadPartner(ctx context.Context, actor *httpx.Principal, rawID string) (*users.PublicRef, error) {
	otherID, err := httpx.ParseObjectID(rawID, "otherUserId")
	if err != nil {
		return nil, err
	}
	uMap := users.LoadPublicRefs(ctx, h.Pool, []string{otherID})
	other, ok := uMap[otherID]
	if !ok {
		return nil, httpx.NewError(http.StatusNotFound, "USER_NOT_FOUND", "Usuario no encontrado.")
	}
	if !access.CanUsersChat(actor.Role, other.Role) {
		return nil, httpx.NewError(http.StatusForbidden, "MESSAGING_NOT_ALLOWED", "La mensajería solo está disponible entre estudiantes y tutores.")
	}
	allowed, err := access.HasMessagingRelationship(ctx, h.Pool, actor.ID, other.ID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, httpx.NewError(http.StatusForbidden, "MESSAGING_NOT_ALLOWED", "No hay un curso ni una cita confirmada que habilite la mensajería con este usuario.")
	}
	return &other, nil
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	var body struct {
		To   string `json:"to"`
		Text string `json:"text"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes, false); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" || len([]rune(text)) > 2000 {
		httpx.WriteError(w, r, httpx.ValidationError(httpx.Detail{Path: "text", Message: "El mensaje debe tener entre 1 y 2000 caracteres"}), h.IsProduction)
		return
	}
	if body.To == actor.IDHex {
		httpx.WriteError(w, r, httpx.NewError(http.StatusBadRequest, "SELF_MESSAGE", "No puedes enviarte mensajes a ti mismo."), h.IsProduction)
		return
	}
	receiver, err := h.loadPartner(r.Context(), actor, body.To)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	now := time.Now().UTC()
	msg := Message{
		ID:        httpx.NewID(),
		Sender:    actor.ID,
		Receiver:  receiver.ID,
		Text:      text,
		Read:      false,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if _, err := h.Pool.Exec(r.Context(), `
		INSERT INTO messages (id, sender_id, receiver_id, text, read, created_at, updated_at)
		VALUES ($1,$2,$3,$4,FALSE,$5,$5)
	`, msg.ID, msg.Sender, msg.Receiver, msg.Text, now); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}

	senderName := strings.TrimSpace(actor.FirstName + " " + actor.LastName)
	if senderName == "" {
		senderName = "Un usuario"
	}
	preview := text
	if runes := []rune(text); len(runes) > 100 {
		preview = string(runes[:100]) + "..."
	}
	senderID := actor.ID
	if err := notifications.CreateSystem(r.Context(), h.Pool, notifications.Notification{
		UserID:      receiver.ID,
		Title:       "💬 Nuevo mensaje de " + senderName,
		Message:     preview,
		Type:        "message_received",
		Priority:    "medium",
		Category:    "communication",
		RelatedUser: &senderID,
		ActionURL:   "/dashboard/mensajes?userId=" + actor.IDHex,
		ActionLabel: "Responder",
		CreatedBy:   &senderID,
		UpdatedBy:   &senderID,
	}); err != nil {
		slog.Warn("no se pudo crear notificación de mensaje", "error", err)
	}

	senderRef := users.LoadPublicRefs(r.Context(), h.Pool, []string{actor.ID})[actor.ID]
	httpx.WriteData(w, http.StatusCreated, map[string]any{
		"_id": msg.ID, "sender": senderRef, "receiver": receiver, "text": msg.Text,
		"read": msg.Read, "createdAt": msg.CreatedAt, "updatedAt": msg.UpdatedAt,
	})
}

func (h *Handler) Conversations(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	related := map[string]struct{}{}

	aRows, err := h.Pool.Query(r.Context(), `
		SELECT student_id, tutor_id FROM appointments
		WHERE status = ANY($1) AND (student_id = $2 OR tutor_id = $2)
	`, access.MessagingStatuses, actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	for aRows.Next() {
		var sID, tID string
		if aRows.Scan(&sID, &tID) == nil {
			if sID == actor.ID {
				related[tID] = struct{}{}
			} else {
				related[sID] = struct{}{}
			}
		}
	}
	aRows.Close()

	cRows, err := h.Pool.Query(r.Context(), `
		SELECT instructor_id, enrolled_students FROM courses
		WHERE instructor_id = $1
		   OR enrolled_students @> jsonb_build_array(jsonb_build_object('student', $1::text))
	`, actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	for cRows.Next() {
		var instID string
		var enrolledRaw []byte
		if cRows.Scan(&instID, &enrolledRaw) != nil {
			continue
		}
		if instID == actor.ID {
			var list []struct {
				Student string `json:"student"`
			}
			_ = json.Unmarshal(enrolledRaw, &list)
			for _, e := range list {
				if e.Student != "" {
					related[e.Student] = struct{}{}
				}
			}
		} else {
			related[instID] = struct{}{}
		}
	}
	cRows.Close()

	type summary struct {
		lastAt   time.Time
		lastText string
		lastSend string
		unread   int
	}
	sumMap := map[string]summary{}
	// DISTINCT ON ordered by created_at DESC deterministically picks the newest message per partner.
	sRows, err := h.Pool.Query(r.Context(), `
		WITH scoped AS (
			SELECT id,
			       CASE WHEN sender_id = $1 THEN receiver_id ELSE sender_id END AS other_user,
			       sender_id, receiver_id, text, read, created_at
			FROM messages
			WHERE sender_id = $1 OR receiver_id = $1
		),
		latest AS (
			SELECT DISTINCT ON (other_user) other_user, created_at, text, sender_id
			FROM scoped
			ORDER BY other_user, created_at DESC, id DESC
		),
		unread AS (
			SELECT other_user, COUNT(*) FILTER (WHERE receiver_id = $1 AND NOT read)::int AS cnt
			FROM scoped
			GROUP BY other_user
		)
		SELECT l.other_user, l.created_at, l.text, l.sender_id, COALESCE(u.cnt, 0)
		FROM latest l
		LEFT JOIN unread u ON u.other_user = l.other_user
	`, actor.ID)
	if pgplatform.IsNoRows(err) {
		err = nil
	} else if err != nil {
		// Fall back if table scan references id missing in CTE — check query below.
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	if sRows != nil {
		for sRows.Next() {
			var otherID string
			var s summary
			if sRows.Scan(&otherID, &s.lastAt, &s.lastText, &s.lastSend, &s.unread) == nil {
				sumMap[otherID] = s
			}
		}
		sRows.Close()
	}

	relIDs := make([]string, 0, len(related))
	for id := range related {
		relIDs = append(relIDs, id)
	}
	type convItem struct {
		OtherUser     users.PublicRef `json:"otherUser"`
		LastMessageAt *time.Time      `json:"lastMessageAt"`
		LastMessage   string          `json:"lastMessage"`
		LastSender    *string         `json:"lastSender"`
		UnreadCount   int             `json:"unreadCount"`
	}
	out := make([]convItem, 0)
	for _, u := range users.LoadPublicRefs(r.Context(), h.Pool, relIDs) {
		if !access.CanUsersChat(actor.Role, u.Role) {
			continue
		}
		item := convItem{OtherUser: u}
		if s, ok := sumMap[u.ID]; ok {
			t := s.lastAt
			ls := s.lastSend
			item.LastMessageAt = &t
			item.LastMessage = s.lastText
			item.LastSender = &ls
			item.UnreadCount = s.unread
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastMessageAt == nil {
			return false
		}
		if out[j].LastMessageAt == nil {
			return true
		}
		return out[i].LastMessageAt.After(*out[j].LastMessageAt)
	})
	httpx.WriteData(w, http.StatusOK, out)
}

func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	other, err := h.loadPartner(r.Context(), actor, r.PathValue("otherUserId"))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	page, limit := httpx.ParsePagination(r, 50, 100)
	var total int64
	if err := h.Pool.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM messages
		WHERE (sender_id = $1 AND receiver_id = $2) OR (sender_id = $2 AND receiver_id = $1)
	`, actor.ID, other.ID).Scan(&total); err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	rows, err := h.Pool.Query(r.Context(), `
		SELECT id, sender_id, receiver_id, text, read, read_at, created_at, updated_at
		FROM messages
		WHERE (sender_id = $1 AND receiver_id = $2) OR (sender_id = $2 AND receiver_id = $1)
		ORDER BY created_at DESC LIMIT $3 OFFSET $4
	`, actor.ID, other.ID, limit, (page-1)*limit)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	defer rows.Close()
	list := make([]Message, 0)
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Sender, &m.Receiver, &m.Text, &m.Read, &m.ReadAt, &m.CreatedAt, &m.UpdatedAt); err != nil {
			httpx.WriteError(w, r, err, h.IsProduction)
			return
		}
		list = append(list, m)
	}
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	me := users.LoadPublicRefs(r.Context(), h.Pool, []string{actor.ID})[actor.ID]
	out := make([]map[string]any, 0, len(list))
	for _, m := range list {
		sRef, rRef := any(other), any(me)
		if m.Sender == actor.ID {
			sRef, rRef = me, other
		}
		out = append(out, map[string]any{
			"_id": m.ID, "sender": sRef, "receiver": rRef, "text": m.Text,
			"read": m.Read, "readAt": m.ReadAt, "createdAt": m.CreatedAt, "updatedAt": m.UpdatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"data":       out,
		"pagination": httpx.NewPagination(page, limit, total),
	})
}

func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.UserFromContext(r.Context())
	other, err := h.loadPartner(r.Context(), actor, r.PathValue("otherUserId"))
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	now := time.Now().UTC()
	tag, err := h.Pool.Exec(r.Context(), `
		UPDATE messages SET read = TRUE, read_at = $1, updated_at = $1
		WHERE sender_id = $2 AND receiver_id = $3 AND NOT read
	`, now, other.ID, actor.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.IsProduction)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true, "message": "Mensajes marcados como leídos", "updated": tag.RowsAffected(),
	})
}
