package journeys

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"travel-backend/internal/matching"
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

type stopInput struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

type createReq struct {
	VehicleID      uuid.UUID   `json:"vehicle_id"`
	Origin         stopInput   `json:"origin"`
	Destination    stopInput   `json:"destination"`
	Pickup         stopInput   `json:"pickup"`
	Stops          []stopInput `json:"stops"`
	DepartureAt    time.Time   `json:"departure_at"`
	AvailableSeats int         `json:"available_seats"`
	Preference     string      `json:"preference"` // company, expense_sharing, both
	Description    string      `json:"description"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Origin.Name == "" || req.Destination.Name == "" {
		response.Error(w, http.StatusBadRequest, "origin and destination are required")
		return
	}
	if req.Pickup.Name == "" {
		req.Pickup = req.Origin
	}
	now := time.Now().UTC()
	if req.DepartureAt.Before(now.Add(-2 * time.Minute)) {
		response.Error(w, http.StatusBadRequest,
			"departure_at must be in the future (got "+req.DepartureAt.UTC().Format(time.RFC3339)+
				", server UTC is "+now.Format(time.RFC3339)+")")
		return
	}
	if req.Preference == "" {
		req.Preference = "both"
	}
	if req.Preference != "company" && req.Preference != "expense_sharing" && req.Preference != "both" {
		response.Error(w, http.StatusBadRequest, "invalid preference")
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

	var maxSeats int
	err = tx.QueryRow(ctx, `
		SELECT passenger_seats FROM vehicles
		WHERE id = $1 AND owner_id = $2 AND is_active = TRUE`,
		req.VehicleID, userID,
	).Scan(&maxSeats)
	if err != nil {
		response.Error(w, http.StatusForbidden, "vehicle not found or not owned by you")
		return
	}
	if req.AvailableSeats < 1 || req.AvailableSeats > maxSeats {
		response.Error(w, http.StatusBadRequest, "available_seats must be between 1 and vehicle capacity")
		return
	}

	// Filter out any intermediate stops that duplicate origin or destination
	filteredStops := make([]stopInput, 0, len(req.Stops))
	for _, s := range req.Stops {
		if s.Name == "" || s.Name == req.Origin.Name || s.Name == req.Destination.Name {
			continue
		}
		filteredStops = append(filteredStops, s)
	}
	req.Stops = filteredStops

	route := []matching.Point{{Name: req.Origin.Name, Lat: req.Origin.Lat, Lng: req.Origin.Lng}}
	for _, s := range req.Stops {
		route = append(route, matching.Point{Name: s.Name, Lat: s.Lat, Lng: s.Lng})
	}
	route = append(route, matching.Point{Name: req.Destination.Name, Lat: req.Destination.Lat, Lng: req.Destination.Lng})
	distKm := 0.0
	for i := 0; i < len(route)-1; i++ {
		distKm += matching.HaversineKm(route[i], route[i+1])
	}

	var journeyID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO journeys (
			owner_id, vehicle_id,
			origin_name, origin_lat, origin_lng,
			destination_name, destination_lat, destination_lng,
			pickup_name, pickup_lat, pickup_lng,
			departure_at, total_seats, available_seats,
			estimated_distance_km, preference, description
		) VALUES (
			$1, $2,
			$3, $4, $5,
			$6, $7, $8,
			$9, $10, $11,
			$12, $13, $13,
			$14, $15, $16
		) RETURNING id`,
		userID, req.VehicleID,
		req.Origin.Name, req.Origin.Lat, req.Origin.Lng,
		req.Destination.Name, req.Destination.Lat, req.Destination.Lng,
		req.Pickup.Name, req.Pickup.Lat, req.Pickup.Lng,
		req.DepartureAt.UTC(), req.AvailableSeats,
		distKm, req.Preference, req.Description,
	).Scan(&journeyID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "could not create journey")
		return
	}

	for i, s := range req.Stops {
		if _, err := tx.Exec(ctx, `
			INSERT INTO journey_stops (journey_id, stop_order, name, lat, lng)
			VALUES ($1, $2, $3, $4, $5)`,
			journeyID, i+1, s.Name, s.Lat, s.Lng,
		); err != nil {
			response.Error(w, http.StatusInternalServerError, "could not save stops")
			return
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO journey_members (journey_id, user_id, role, seats, ride_distance_km)
		VALUES ($1, $2, 'driver', 1, $3)`,
		journeyID, userID, distKm,
	); err != nil {
		response.Error(w, http.StatusInternalServerError, "could not register driver")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{
		"id":                    journeyID,
		"estimated_distance_km": distKm,
	})
}

func (h *Handler) Discover(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	hasCoords := q.Get("origin_lat") != "" && q.Get("origin_lng") != "" &&
		q.Get("dest_lat") != "" && q.Get("dest_lng") != ""

	if !hasCoords {
		// Simple browse mode when map coordinates aren't supplied
		rows, err := h.db.Query(r.Context(), `
			SELECT j.id, j.origin_name, j.destination_name, j.departure_at,
			       j.available_seats, j.preference, v.vehicle_type, u.full_name, p.rating_avg
			FROM journeys j
			JOIN vehicles v ON v.id = j.vehicle_id
			JOIN users u ON u.id = j.owner_id
			JOIN profiles p ON p.user_id = j.owner_id
			WHERE j.status = 'open' AND j.departure_at > NOW() AND j.owner_id <> $1
			ORDER BY j.departure_at ASC
			LIMIT 50`, middleware.UserID(r.Context()),
		)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "database error")
			return
		}
		defer rows.Close()

		type item struct {
			ID              uuid.UUID `json:"journey_id"`
			OriginName      string    `json:"origin_name"`
			DestinationName string    `json:"destination_name"`
			DepartureAt     time.Time `json:"departure_at"`
			AvailableSeats  int       `json:"available_seats"`
			Preference      string    `json:"preference"`
			VehicleType     string    `json:"vehicle_type"`
			OwnerName       string    `json:"owner_name"`
			OwnerRating     float64   `json:"owner_rating"`
		}
		out := []item{}
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.ID, &it.OriginName, &it.DestinationName, &it.DepartureAt,
				&it.AvailableSeats, &it.Preference, &it.VehicleType, &it.OwnerName, &it.OwnerRating); err == nil {
				out = append(out, it)
			}
		}
		response.JSON(w, http.StatusOK, out)
		return
	}

	parseFloat := func(k string) float64 {
		v, _ := strconv.ParseFloat(q.Get(k), 64)
		return v
	}
	minSeats, _ := strconv.Atoi(q.Get("seats"))
	var depTime time.Time
	if s := q.Get("departure_at"); s != "" {
		depTime, _ = time.Parse(time.RFC3339, s)
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT j.id, j.origin_name, j.origin_lat, j.origin_lng,
		       j.destination_name, j.destination_lat, j.destination_lng,
		       j.departure_at, j.available_seats, v.vehicle_type
		FROM journeys j
		JOIN vehicles v ON v.id = j.vehicle_id
		WHERE j.status = 'open'
		  AND j.departure_at > NOW()
		  AND j.owner_id <> $1
		ORDER BY j.departure_at ASC
		LIMIT 200`, middleware.UserID(r.Context()),
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type meta struct {
		id         uuid.UUID
		origin     matching.Point
		dest       matching.Point
		departure  time.Time
		seats      int
		vehicleTyp string
	}
	var metas []meta
	var ids []uuid.UUID
	for rows.Next() {
		var m meta
		if err := rows.Scan(
			&m.id, &m.origin.Name, &m.origin.Lat, &m.origin.Lng,
			&m.dest.Name, &m.dest.Lat, &m.dest.Lng,
			&m.departure, &m.seats, &m.vehicleTyp,
		); err == nil {
			metas = append(metas, m)
			ids = append(ids, m.id)
		}
	}

	stopsByJourney := map[uuid.UUID][]matching.Point{}
	if len(ids) > 0 {
		sRows, err := h.db.Query(r.Context(), `
			SELECT journey_id, name, lat, lng
			FROM journey_stops
			WHERE journey_id = ANY($1)
			ORDER BY journey_id, stop_order ASC`, ids,
		)
		if err == nil {
			defer sRows.Close()
			for sRows.Next() {
				var jid uuid.UUID
				var p matching.Point
				if err := sRows.Scan(&jid, &p.Name, &p.Lat, &p.Lng); err == nil {
					stopsByJourney[jid] = append(stopsByJourney[jid], p)
				}
			}
		}
	}

	candidates := make([]matching.Candidate, 0, len(metas))
	for _, m := range metas {
		wps := []matching.Point{m.origin}
		wps = append(wps, stopsByJourney[m.id]...)
		wps = append(wps, m.dest)
		candidates = append(candidates, matching.Candidate{
			ID:             m.id.String(),
			Waypoints:      wps,
			DepartureAt:    m.departure,
			AvailableSeats: m.seats,
			VehicleType:    m.vehicleTyp,
		})
	}

	results := matching.Match(matching.Query{
		Origin:      matching.Point{Lat: parseFloat("origin_lat"), Lng: parseFloat("origin_lng")},
		Destination: matching.Point{Lat: parseFloat("dest_lat"), Lng: parseFloat("dest_lng")},
		DepartureAt: depTime,
		MinSeats:    minSeats,
		VehicleType: q.Get("vehicle_type"),
	}, candidates)
	response.JSON(w, http.StatusOK, results)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}

	var out struct {
		ID                  uuid.UUID   `json:"id"`
		OwnerID             uuid.UUID   `json:"owner_id"`
		OwnerName           string      `json:"owner_name"`
		OwnerRating         float64     `json:"owner_rating"`
		VehicleType         string      `json:"vehicle_type"`
		VehicleBrand        string      `json:"vehicle_brand"`
		VehicleModel        string      `json:"vehicle_model"`
		OriginName          string      `json:"origin_name"`
		DestinationName     string      `json:"destination_name"`
		PickupName          string      `json:"pickup_name"`
		DepartureAt         time.Time   `json:"departure_at"`
		TotalSeats          int         `json:"total_seats"`
		AvailableSeats      int         `json:"available_seats"`
		EstimatedDistanceKm float64     `json:"estimated_distance_km"`
		Preference          string      `json:"preference"`
		Description         string      `json:"description"`
		Status              string      `json:"status"`
		Stops               []stopInput `json:"stops"`
	}
	err = h.db.QueryRow(r.Context(), `
		SELECT j.id, j.owner_id, u.full_name, p.rating_avg,
		       v.vehicle_type, v.brand, v.model,
		       j.origin_name, j.destination_name, j.pickup_name,
		       j.departure_at, j.total_seats, j.available_seats,
		       j.estimated_distance_km, j.preference, j.description, j.status
		FROM journeys j
		JOIN users u ON u.id = j.owner_id
		JOIN profiles p ON p.user_id = j.owner_id
		JOIN vehicles v ON v.id = j.vehicle_id
		WHERE j.id = $1`, journeyID,
	).Scan(
		&out.ID, &out.OwnerID, &out.OwnerName, &out.OwnerRating,
		&out.VehicleType, &out.VehicleBrand, &out.VehicleModel,
		&out.OriginName, &out.DestinationName, &out.PickupName,
		&out.DepartureAt, &out.TotalSeats, &out.AvailableSeats,
		&out.EstimatedDistanceKm, &out.Preference, &out.Description, &out.Status,
	)
	if err != nil {
		response.Error(w, http.StatusNotFound, "journey not found")
		return
	}

	out.Stops = []stopInput{}
	rows, err := h.db.Query(r.Context(), `
		SELECT name, lat, lng FROM journey_stops WHERE journey_id = $1 ORDER BY stop_order ASC`, journeyID,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var s stopInput
			if err := rows.Scan(&s.Name, &s.Lat, &s.Lng); err == nil {
				out.Stops = append(out.Stops, s)
			}
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) Mine(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role") // "driver" | "passenger" | "" (all)
	userID := middleware.UserID(r.Context())

	rows, err := h.db.Query(r.Context(), `
		SELECT j.id, j.origin_name, j.destination_name, j.departure_at,
		       j.available_seats, j.status, jm.role
		FROM journey_members jm
		JOIN journeys j ON j.id = jm.journey_id
		WHERE jm.user_id = $1
		  AND ($2 = '' OR jm.role = $2)
		ORDER BY j.departure_at DESC
		LIMIT 100`, userID, role,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type item struct {
		ID              uuid.UUID `json:"id"`
		OriginName      string    `json:"origin_name"`
		DestinationName string    `json:"destination_name"`
		DepartureAt     time.Time `json:"departure_at"`
		AvailableSeats  int       `json:"available_seats"`
		Status          string    `json:"status"`
		Role            string    `json:"role"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.OriginName, &it.DestinationName, &it.DepartureAt,
			&it.AvailableSeats, &it.Status, &it.Role); err == nil {
			out = append(out, it)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	tag, err := h.db.Exec(r.Context(), `
		UPDATE journeys SET status = 'in_progress', updated_at = NOW()
		WHERE id = $1 AND owner_id = $2 AND status IN ('open', 'full')`,
		journeyID, middleware.UserID(r.Context()),
	)
	if err != nil || tag.RowsAffected() == 0 {
		response.Error(w, http.StatusConflict, "cannot start this journey")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "in_progress"})
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var ownerID uuid.UUID
	var status string
	if err := tx.QueryRow(ctx, `SELECT owner_id, status FROM journeys WHERE id = $1 FOR UPDATE`, journeyID).Scan(&ownerID, &status); err != nil {
		response.Error(w, http.StatusNotFound, "journey not found")
		return
	}
	if ownerID != middleware.UserID(ctx) {
		response.Error(w, http.StatusForbidden, "only the journey owner can complete the journey")
		return
	}
	if status == "completed" || status == "cancelled" {
		response.Error(w, http.StatusConflict, "journey already closed")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE journeys SET status = 'completed', updated_at = NOW() WHERE id = $1`, journeyID); err != nil {
		slog.Error("complete_journey_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not complete journey")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE journey_requests SET status = 'completed', updated_at = NOW() WHERE journey_id = $1 AND status = 'accepted'`, journeyID); err != nil {
		slog.Error("complete_requests_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not complete journey requests")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE journey_members SET status = 'completed', completion_confirm = TRUE WHERE journey_id = $1 AND status = 'active'`, journeyID); err != nil {
		slog.Error("complete_members_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not complete journey members")
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE profiles SET completed_journeys = completed_journeys + 1, updated_at = NOW()
		WHERE user_id IN (SELECT user_id FROM journey_members WHERE journey_id = $1 AND status = 'completed')`,
		journeyID,
	); err != nil {
		slog.Error("complete_profiles_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not update profiles")
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		SELECT user_id, 'journey_completed', 'Journey Completed', 'How was your trip? Leave a review.',
		       jsonb_build_object('journey_id', $1::uuid::text)
		FROM journey_members WHERE journey_id = $1::uuid AND status = 'completed'`,
		journeyID,
	); err != nil {
		slog.Error("complete_notifications_insert_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not create completion notifications")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		slog.Error("complete_commit_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "completed"})
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = response.Decode(r, &body)

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var ownerID uuid.UUID
	var status string
	err = tx.QueryRow(ctx, `SELECT owner_id, status FROM journeys WHERE id = $1 FOR UPDATE`, journeyID).Scan(&ownerID, &status)
	if err != nil || ownerID != middleware.UserID(ctx) {
		response.Error(w, http.StatusForbidden, "not allowed")
		return
	}
	if status == "completed" || status == "cancelled" {
		response.Error(w, http.StatusConflict, "journey already closed")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE journeys SET status = 'cancelled', cancel_reason = $2, updated_at = NOW() WHERE id = $1`, journeyID, body.Reason); err != nil {
		slog.Error("cancel_journey_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not cancel journey")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE journey_requests SET status = 'cancelled', updated_at = NOW() WHERE journey_id = $1 AND status IN ('pending','accepted')`, journeyID); err != nil {
		slog.Error("cancel_requests_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not cancel requests")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE journey_members SET status = 'cancelled' WHERE journey_id = $1 AND role = 'passenger'`, journeyID); err != nil {
		slog.Error("cancel_members_update_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not cancel members")
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		SELECT user_id, 'journey_cancelled', 'Journey Cancelled', $2, jsonb_build_object('journey_id', $1::uuid::text)
		FROM journey_members WHERE journey_id = $1::uuid AND user_id <> $3`,
		journeyID, "A journey you joined was cancelled: "+body.Reason, ownerID,
	); err != nil {
		slog.Error("cancel_notifications_insert_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not create cancellation notifications")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		slog.Error("cancel_commit_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

