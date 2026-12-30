package requests

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"travel-backend/internal/matching"
	"travel-backend/internal/middleware"
	"travel-backend/pkg/response"
)

type Handler struct {
	db *pgxpool.Pool
}

func NewHandler(db *pgxpool.Pool) *Handler { return &Handler{db: db} }

type createReq struct {
	SeatsRequested int     `json:"seats_requested"`
	PickupName     string  `json:"pickup_name"`
	PickupLat      float64 `json:"pickup_lat"`
	PickupLng      float64 `json:"pickup_lng"`
	DropoffName    string  `json:"dropoff_name"`
	DropoffLat     float64 `json:"dropoff_lat"`
	DropoffLng     float64 `json:"dropoff_lng"`
	IntroMessage   string  `json:"intro_message"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	var req createReq
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.SeatsRequested < 1 {
		response.Error(w, http.StatusBadRequest, "seats_requested must be at least 1")
		return
	}

	userID := middleware.UserID(r.Context())
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var ownerID uuid.UUID
	var avail int
	var status string
	err = tx.QueryRow(ctx, `
		SELECT owner_id, available_seats, status
		FROM journeys WHERE id = $1 FOR UPDATE`, journeyID,
	).Scan(&ownerID, &avail, &status)
	if err != nil {
		response.Error(w, http.StatusNotFound, "journey not found")
		return
	}
	if ownerID == userID {
		response.Error(w, http.StatusBadRequest, "you cannot request your own journey")
		return
	}
	if status != "open" || req.SeatsRequested > avail {
		response.Error(w, http.StatusConflict, "not enough seats available")
		return
	}

	// Block check in either direction
	var blocked bool
	_ = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM blocked_users
			WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)
		)`, ownerID, userID,
	).Scan(&blocked)
	if blocked {
		response.Error(w, http.StatusForbidden, "cannot send request to this user")
		return
	}

	rideDist := matching.HaversineKm(
		matching.Point{Lat: req.PickupLat, Lng: req.PickupLng},
		matching.Point{Lat: req.DropoffLat, Lng: req.DropoffLng},
	)

	var requestID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO journey_requests (
			journey_id, passenger_id, seats_requested,
			pickup_name, pickup_lat, pickup_lng,
			dropoff_name, dropoff_lat, dropoff_lng,
			ride_distance_km, intro_message
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id`,
		journeyID, userID, req.SeatsRequested,
		req.PickupName, req.PickupLat, req.PickupLng,
		req.DropoffName, req.DropoffLat, req.DropoffLng,
		rideDist, req.IntroMessage,
	).Scan(&requestID)
	if err != nil {
		response.Error(w, http.StatusConflict, "you already have an active request for this journey")
		return
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		VALUES ($1, 'new_request', 'New Ride Request', 'A traveller requested seat(s) on your journey.',
		        jsonb_build_object('journey_id', $2::text, 'request_id', $3::text))`,
		ownerID, journeyID, requestID,
	)

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{"id": requestID, "status": "pending"})
}

func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	reqID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request id")
		return
	}
	userID := middleware.UserID(r.Context())
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	// Consistent lock ordering: journey FIRST, then request
	var journeyID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT journey_id FROM journey_requests WHERE id = $1`, reqID).Scan(&journeyID); err != nil {
		response.Error(w, http.StatusNotFound, "request not found")
		return
	}

	var ownerID uuid.UUID
	var avail int
	var jStatus string
	if err := tx.QueryRow(ctx, `
		SELECT owner_id, available_seats, status FROM journeys WHERE id = $1 FOR UPDATE`, journeyID,
	).Scan(&ownerID, &avail, &jStatus); err != nil {
		response.Error(w, http.StatusNotFound, "journey not found")
		return
	}
	if ownerID != userID {
		response.Error(w, http.StatusForbidden, "only the journey owner can accept requests")
		return
	}

	var passengerID uuid.UUID
	var seats int
	var rStatus string
	var rideDist float64
	if err := tx.QueryRow(ctx, `
		SELECT passenger_id, seats_requested, status, ride_distance_km
		FROM journey_requests WHERE id = $1 FOR UPDATE`, reqID,
	).Scan(&passengerID, &seats, &rStatus, &rideDist); err != nil {
		response.Error(w, http.StatusNotFound, "request not found")
		return
	}
	if rStatus != "pending" {
		response.Error(w, http.StatusConflict, "only pending requests can be accepted")
		return
	}
	if jStatus != "open" || avail < seats {
		response.Error(w, http.StatusConflict, "not enough seats remaining")
		return
	}

	newAvail := avail - seats
	newJStatus := "open"
	if newAvail == 0 {
		newJStatus = "full"
	}
	_, err = tx.Exec(ctx, `UPDATE journeys SET available_seats = $2, status = $3, updated_at = NOW() WHERE id = $1`,
		journeyID, newAvail, newJStatus)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "seat update failed")
		return
	}
	_, _ = tx.Exec(ctx, `UPDATE journey_requests SET status = 'accepted', responded_at = NOW(), updated_at = NOW() WHERE id = $1`, reqID)
	_, err = tx.Exec(ctx, `
		INSERT INTO journey_members (journey_id, user_id, request_id, role, seats, ride_distance_km)
		VALUES ($1, $2, $3, 'passenger', $4, $5)`,
		journeyID, passengerID, reqID, seats, rideDist,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "member insert failed")
		return
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		VALUES ($1, 'request_accepted', 'Request Accepted', 'Your seat request was accepted!',
		        jsonb_build_object('journey_id', $2::text, 'request_id', $3::text))`,
		passengerID, journeyID, reqID,
	)

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"status": "accepted", "available_seats": newAvail})
}

func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) {
	reqID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request id")
		return
	}
	userID := middleware.UserID(r.Context())
	ctx := r.Context()

	var passengerID, journeyID uuid.UUID
	err = h.db.QueryRow(ctx, `
		UPDATE journey_requests jr
		SET status = 'rejected', responded_at = NOW(), updated_at = NOW()
		FROM journeys j
		WHERE jr.id = $1 AND jr.journey_id = j.id AND j.owner_id = $2 AND jr.status = 'pending'
		RETURNING jr.passenger_id, jr.journey_id`, reqID, userID,
	).Scan(&passengerID, &journeyID)
	if err != nil {
		response.Error(w, http.StatusConflict, "cannot reject this request")
		return
	}
	_, _ = h.db.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		VALUES ($1, 'request_rejected', 'Request Declined', 'Your seat request was declined.',
		        jsonb_build_object('journey_id', $2::text, 'request_id', $3::text))`,
		passengerID, journeyID, reqID,
	)
	response.JSON(w, http.StatusOK, map[string]string{"status": "rejected"})
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	reqID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request id")
		return
	}
	userID := middleware.UserID(r.Context())
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var journeyID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT journey_id FROM journey_requests WHERE id = $1`, reqID).Scan(&journeyID); err != nil {
		response.Error(w, http.StatusNotFound, "request not found")
		return
	}

	var avail int
	var jStatus string
	_ = tx.QueryRow(ctx, `SELECT available_seats, status FROM journeys WHERE id = $1 FOR UPDATE`, journeyID).Scan(&avail, &jStatus)

	var passengerID uuid.UUID
	var rStatus string
	var seats int
	if err := tx.QueryRow(ctx, `
		SELECT passenger_id, status, seats_requested FROM journey_requests WHERE id = $1 FOR UPDATE`, reqID,
	).Scan(&passengerID, &rStatus, &seats); err != nil || passengerID != userID {
		response.Error(w, http.StatusForbidden, "not allowed")
		return
	}
	if rStatus != "pending" && rStatus != "accepted" {
		response.Error(w, http.StatusConflict, "request cannot be cancelled")
		return
	}

	_, _ = tx.Exec(ctx, `UPDATE journey_requests SET status = 'cancelled', updated_at = NOW() WHERE id = $1`, reqID)
	if rStatus == "accepted" {
		newAvail := avail + seats
		newStatus := jStatus
		if jStatus == "full" {
			newStatus = "open"
		}
		_, _ = tx.Exec(ctx, `UPDATE journeys SET available_seats = $2, status = $3, updated_at = NOW() WHERE id = $1`,
			journeyID, newAvail, newStatus)
		_, _ = tx.Exec(ctx, `UPDATE journey_members SET status = 'cancelled' WHERE request_id = $1`, reqID)
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

func (h *Handler) ListSent(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT jr.id, jr.journey_id, j.origin_name, j.destination_name, j.departure_at,
		       jr.seats_requested, jr.status, jr.created_at
		FROM journey_requests jr
		JOIN journeys j ON j.id = jr.journey_id
		WHERE jr.passenger_id = $1
		ORDER BY jr.created_at DESC LIMIT 100`, middleware.UserID(r.Context()),
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type item struct {
		ID              uuid.UUID `json:"id"`
		JourneyID       uuid.UUID `json:"journey_id"`
		OriginName      string    `json:"origin_name"`
		DestinationName string    `json:"destination_name"`
		DepartureAt     any       `json:"departure_at"`
		SeatsRequested  int       `json:"seats_requested"`
		Status          string    `json:"status"`
		CreatedAt       any       `json:"created_at"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.JourneyID, &it.OriginName, &it.DestinationName,
			&it.DepartureAt, &it.SeatsRequested, &it.Status, &it.CreatedAt); err == nil {
			out = append(out, it)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) ListReceived(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT jr.id, jr.journey_id, jr.passenger_id, u.full_name,
		       jr.pickup_name, jr.dropoff_name, jr.seats_requested,
		       jr.intro_message, jr.status, jr.created_at
		FROM journey_requests jr
		JOIN journeys j ON j.id = jr.journey_id
		JOIN users u ON u.id = jr.passenger_id
		WHERE j.owner_id = $1
		ORDER BY jr.created_at DESC LIMIT 100`, middleware.UserID(r.Context()),
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type item struct {
		ID             uuid.UUID `json:"id"`
		JourneyID      uuid.UUID `json:"journey_id"`
		PassengerID    uuid.UUID `json:"passenger_id"`
		PassengerName  string    `json:"passenger_name"`
		PickupName     string    `json:"pickup_name"`
		DropoffName    string    `json:"dropoff_name"`
		SeatsRequested int       `json:"seats_requested"`
		IntroMessage   string    `json:"intro_message"`
		Status         string    `json:"status"`
		CreatedAt      any       `json:"created_at"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.JourneyID, &it.PassengerID, &it.PassengerName,
			&it.PickupName, &it.DropoffName, &it.SeatsRequested,
			&it.IntroMessage, &it.Status, &it.CreatedAt); err == nil {
			out = append(out, it)
		}
	}
	response.JSON(w, http.StatusOK, out)
}