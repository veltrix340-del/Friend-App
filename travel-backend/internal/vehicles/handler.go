package vehicles

import (
	"net/http"
	"strings"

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

type vehiclePayload struct {
	VehicleType        string `json:"vehicle_type"` // car, motorcycle, scooter
	Brand              string `json:"brand"`
	Model              string `json:"model"`
	RegistrationNumber string `json:"registration_number"`
	PassengerSeats     int    `json:"passenger_seats"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req vehiclePayload
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.RegistrationNumber = strings.ToUpper(strings.TrimSpace(req.RegistrationNumber))
	if req.VehicleType != "car" && req.VehicleType != "motorcycle" && req.VehicleType != "scooter" {
		response.Error(w, http.StatusBadRequest, "only car, motorcycle, and scooter are supported")
		return
	}
	if req.PassengerSeats < 1 || req.PassengerSeats > 8 {
		response.Error(w, http.StatusBadRequest, "passenger_seats must be between 1 and 8")
		return
	}
	if req.VehicleType != "car" && req.PassengerSeats > 1 {
		response.Error(w, http.StatusBadRequest, "two-wheelers can offer at most 1 passenger seat")
		return
	}

	var id uuid.UUID
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO vehicles (owner_id, vehicle_type, brand, model, registration_number, passenger_seats)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		middleware.UserID(r.Context()), req.VehicleType, req.Brand, req.Model, req.RegistrationNumber, req.PassengerSeats,
	).Scan(&id)
	if err != nil {
		response.Error(w, http.StatusConflict, "vehicle registration already exists")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, vehicle_type, brand, model, registration_number, passenger_seats, verification_status
		FROM vehicles WHERE owner_id = $1 AND is_active = TRUE ORDER BY created_at DESC`,
		middleware.UserID(r.Context()),
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type item struct {
		ID                 uuid.UUID `json:"id"`
		VehicleType        string    `json:"vehicle_type"`
		Brand              string    `json:"brand"`
		Model              string    `json:"model"`
		RegistrationNumber string    `json:"registration_number"`
		PassengerSeats     int       `json:"passenger_seats"`
		VerificationStatus string    `json:"verification_status"`
	}
	out := []item{}
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.ID, &v.VehicleType, &v.Brand, &v.Model, &v.RegistrationNumber, &v.PassengerSeats, &v.VerificationStatus); err == nil {
			out = append(out, v)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid vehicle id")
		return
	}
	tag, err := h.db.Exec(r.Context(), `
		UPDATE vehicles SET is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND owner_id = $2`, id, middleware.UserID(r.Context()),
	)
	if err != nil || tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "vehicle not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
