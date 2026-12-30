package messages

import (
	"net/http"
	"strings"
	"time"

	"travel-backend/internal/middleware"
	"travel-backend/pkg/response"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db       *pgxpool.Pool
	msgLimit int
}

func NewHandler(db *pgxpool.Pool, preAcceptLimit int) *Handler {
	return &Handler{db: db, msgLimit: preAcceptLimit}
}

func (h *Handler) Send(w http.ResponseWriter, r *http.Request) {
	reqID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request id")
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if err := response.Decode(r, &body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	text := strings.TrimSpace(body.Body)
	if text == "" || len(text) > 1000 {
		response.Error(w, http.StatusBadRequest, "message must be 1-1000 characters")
		return
	}

	userID := middleware.UserID(r.Context())
	ctx := r.Context()

	var ownerID, passengerID uuid.UUID
	var status string
	err = h.db.QueryRow(ctx, `
		SELECT j.owner_id, jr.passenger_id, jr.status
		FROM journey_requests jr
		JOIN journeys j ON j.id = jr.journey_id
		WHERE jr.id = $1`, reqID,
	).Scan(&ownerID, &passengerID, &status)
	if err != nil {
		response.Error(w, http.StatusNotFound, "request not found")
		return
	}
	if userID != ownerID && userID != passengerID {
		response.Error(w, http.StatusForbidden, "not a participant in this request")
		return
	}
	if status != "pending" && status != "accepted" {
		response.Error(w, http.StatusForbidden, "messaging is closed for this request")
		return
	}

	var blocked bool
	_ = h.db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM blocked_users
			WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)
		)`, ownerID, passengerID,
	).Scan(&blocked)
	if blocked {
		response.Error(w, http.StatusForbidden, "messaging blocked")
		return
	}

	if status == "pending" {
		var sentCount int
		_ = h.db.QueryRow(ctx, `
			SELECT COUNT(*) FROM messages WHERE request_id = $1 AND sender_id = $2`,
			reqID, userID,
		).Scan(&sentCount)
		if sentCount >= h.msgLimit {
			response.Error(w, http.StatusTooManyRequests, "pre-acceptance message limit reached")
			return
		}
	}

	var msgID uuid.UUID
	var createdAt time.Time
	if err := h.db.QueryRow(ctx, `
		INSERT INTO messages (request_id, sender_id, body)
		VALUES ($1, $2, $3) RETURNING id, created_at`,
		reqID, userID, text,
	).Scan(&msgID, &createdAt); err != nil {
		response.Error(w, http.StatusInternalServerError, "could not send message")
		return
	}

	recipient := ownerID
	if userID == ownerID {
		recipient = passengerID
	}
	_, _ = h.db.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		VALUES ($1, 'new_message', 'New Journey Message', $2, jsonb_build_object('request_id', $3::text))`,
		recipient, text, reqID,
	)

	response.JSON(w, http.StatusCreated, map[string]any{"id": msgID, "created_at": createdAt})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	reqID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request id")
		return
	}
	userID := middleware.UserID(r.Context())

	var allowed bool
	_ = h.db.QueryRow(r.Context(), `
		SELECT EXISTS(
			SELECT 1 FROM journey_requests jr
			JOIN journeys j ON j.id = jr.journey_id
			WHERE jr.id = $1 AND (jr.passenger_id = $2 OR j.owner_id = $2)
		)`, reqID, userID,
	).Scan(&allowed)
	if !allowed {
		response.Error(w, http.StatusForbidden, "not allowed")
		return
	}

	_, _ = h.db.Exec(r.Context(), `
		UPDATE messages SET read_at = NOW()
		WHERE request_id = $1 AND sender_id <> $2 AND read_at IS NULL`, reqID, userID,
	)

	rows, err := h.db.Query(r.Context(), `
		SELECT id, sender_id, body, read_at, created_at
		FROM messages WHERE request_id = $1 ORDER BY created_at ASC`, reqID,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type msg struct {
		ID        uuid.UUID  `json:"id"`
		SenderID  uuid.UUID  `json:"sender_id"`
		Body      string     `json:"body"`
		ReadAt    *time.Time `json:"read_at"`
		CreatedAt time.Time  `json:"created_at"`
	}
	out := []msg{}
	for rows.Next() {
		var m msg
		if err := rows.Scan(&m.ID, &m.SenderID, &m.Body, &m.ReadAt, &m.CreatedAt); err == nil {
			out = append(out, m)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

