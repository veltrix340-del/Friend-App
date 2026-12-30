package social

import (
	"net/http"

	"travel-backend/internal/middleware"
	"travel-backend/pkg/response"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db *pgxpool.Pool
}

func NewHandler(db *pgxpool.Pool) *Handler { return &Handler{db: db} }

func (h *Handler) SendConnection(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AddresseeID uuid.UUID  `json:"addressee_id"`
		JourneyID   *uuid.UUID `json:"journey_id"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	me := middleware.UserID(r.Context())
	if me == req.AddresseeID {
		response.Error(w, http.StatusBadRequest, "cannot connect with yourself")
		return
	}
	var id uuid.UUID
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO connections (requester_id, addressee_id, journey_id)
		VALUES ($1, $2, $3) RETURNING id`, me, req.AddresseeID, req.JourneyID,
	).Scan(&id)
	if err != nil {
		response.Error(w, http.StatusConflict, "connection already exists")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{"id": id, "status": "pending"})
}

func (h *Handler) RespondConnection(accept bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		connID, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			response.Error(w, http.StatusBadRequest, "invalid connection id")
			return
		}
		status := "rejected"
		if accept {
			status = "accepted"
		}
		tag, err := h.db.Exec(r.Context(), `
			UPDATE connections SET status = $3, updated_at = NOW()
			WHERE id = $1 AND addressee_id = $2 AND status = 'pending'`,
			connID, middleware.UserID(r.Context()), status,
		)
		if err != nil || tag.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "connection request not found")
			return
		}
		response.JSON(w, http.StatusOK, map[string]string{"status": status})
	}
}

func (h *Handler) BlockUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BlockedID uuid.UUID `json:"blocked_id"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	_, err := h.db.Exec(r.Context(), `
		INSERT INTO blocked_users (blocker_id, blocked_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		middleware.UserID(r.Context()), req.BlockedID,
	)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "cannot block user")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "blocked"})
}

func (h *Handler) ReportUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReportedUserID uuid.UUID  `json:"reported_user_id"`
		JourneyID      *uuid.UUID `json:"journey_id"`
		RequestID      *uuid.UUID `json:"request_id"`
		Reason         string     `json:"reason"`
		Details        string     `json:"details"`
	}
	if err := response.Decode(r, &req); err != nil || req.Reason == "" {
		response.Error(w, http.StatusBadRequest, "reported_user_id and reason required")
		return
	}
	var id uuid.UUID
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO reports (reporter_id, reported_user_id, journey_id, request_id, reason, details)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		middleware.UserID(r.Context()), req.ReportedUserID, req.JourneyID, req.RequestID, req.Reason, req.Details,
	).Scan(&id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "could not submit report")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{"report_id": id, "status": "open"})
}

func (h *Handler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid notification id")
		return
	}
	_, _ = h.db.Exec(r.Context(), `
		UPDATE notifications SET read_at = NOW() WHERE id = $1 AND user_id = $2`,
		id, middleware.UserID(r.Context()),
	)
	response.JSON(w, http.StatusOK, map[string]string{"status": "read"})
}

func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, type, title, body, data, read_at, created_at
		FROM notifications WHERE user_id = $1 ORDER BY created_at DESC LIMIT 50`,
		middleware.UserID(r.Context()),
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type item struct {
		ID        uuid.UUID `json:"id"`
		Type      string    `json:"type"`
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		Data      any       `json:"data"`
		ReadAt    any       `json:"read_at"`
		CreatedAt any       `json:"created_at"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.Type, &it.Title, &it.Body, &it.Data, &it.ReadAt, &it.CreatedAt); err == nil {
			out = append(out, it)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	me := middleware.UserID(r.Context())
	rows, err := h.db.Query(r.Context(), `
		SELECT c.id,
		       CASE WHEN c.requester_id = $1 THEN c.addressee_id ELSE c.requester_id END AS other_id,
		       u.full_name, c.status, c.journey_id
		FROM connections c
		JOIN users u ON u.id = CASE WHEN c.requester_id = $1 THEN c.addressee_id ELSE c.requester_id END
		WHERE (c.requester_id = $1 OR c.addressee_id = $1)
		ORDER BY c.updated_at DESC LIMIT 100`, me,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type item struct {
		ID        uuid.UUID  `json:"id"`
		UserID    uuid.UUID  `json:"user_id"`
		Name      string     `json:"name"`
		Status    string     `json:"status"`
		JourneyID *uuid.UUID `json:"journey_id"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.UserID, &it.Name, &it.Status, &it.JourneyID); err == nil {
			out = append(out, it)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) CreateReview(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	var req struct {
		RevieweeID uuid.UUID `json:"reviewee_id"`
		Rating     int       `json:"rating"`
		Comment    string    `json:"comment"`
	}
	if err := response.Decode(r, &req); err != nil || req.Rating < 1 || req.Rating > 5 {
		response.Error(w, http.StatusBadRequest, "reviewee_id and rating (1-5) required")
		return
	}
	me := middleware.UserID(r.Context())
	if me == req.RevieweeID {
		response.Error(w, http.StatusBadRequest, "cannot review yourself")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var bothCompleted bool
	_ = tx.QueryRow(ctx, `
		SELECT (SELECT COUNT(DISTINCT user_id) FROM journey_members
		        WHERE journey_id = $1 AND user_id IN ($2, $3) AND status = 'completed') = 2`,
		journeyID, me, req.RevieweeID,
	).Scan(&bothCompleted)
	if !bothCompleted {
		response.Error(w, http.StatusForbidden, "reviews are only allowed after a completed shared journey")
		return
	}

	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO reviews (journey_id, reviewer_id, reviewee_id, rating, comment)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		journeyID, me, req.RevieweeID, req.Rating, req.Comment,
	).Scan(&id); err != nil {
		response.Error(w, http.StatusConflict, "you already reviewed this traveller for this journey")
		return
	}

	_, _ = tx.Exec(ctx, `
		UPDATE profiles
		SET rating_avg = COALESCE((SELECT ROUND(AVG(rating)::numeric, 2) FROM reviews WHERE reviewee_id = $1), 0),
		    rating_count = (SELECT COUNT(*) FROM reviews WHERE reviewee_id = $1),
		    updated_at = NOW()
		WHERE user_id = $1`, req.RevieweeID,
	)
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{"id": id})
}
