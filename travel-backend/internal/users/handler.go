package users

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

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	h.getProfile(w, r, middleware.UserID(r.Context()), true)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid user id")
		return
	}
	h.getProfile(w, r, id, id == middleware.UserID(r.Context()))
}

func (h *Handler) getProfile(w http.ResponseWriter, r *http.Request, userID uuid.UUID, includePrivate bool) {
	var out struct {
		ID                 uuid.UUID `json:"id"`
		FullName           string    `json:"full_name"`
		Email              *string   `json:"email,omitempty"`
		Phone              *string   `json:"phone,omitempty"`
		AvatarURL          *string   `json:"avatar_url"`
		Bio                string    `json:"bio"`
		Languages          []string  `json:"languages"`
		TravelInterests    []string  `json:"travel_interests"`
		CompletedJourneys  int       `json:"completed_journeys"`
		RatingAvg          float64   `json:"rating_avg"`
		RatingCount        int       `json:"rating_count"`
		VerificationStatus string    `json:"verification_status"`
	}
	err := h.db.QueryRow(r.Context(), `
		SELECT u.id, u.full_name, u.email, u.phone,
		       p.avatar_url, p.bio, p.languages, p.travel_interests,
		       p.completed_journeys, p.rating_avg, p.rating_count, p.verification_status
		FROM users u
		JOIN profiles p ON p.user_id = u.id
		WHERE u.id = $1 AND u.is_active = TRUE`, userID,
	).Scan(
		&out.ID, &out.FullName, &out.Email, &out.Phone,
		&out.AvatarURL, &out.Bio, &out.Languages, &out.TravelInterests,
		&out.CompletedJourneys, &out.RatingAvg, &out.RatingCount, &out.VerificationStatus,
	)
	if err != nil {
		response.Error(w, http.StatusNotFound, "user not found")
		return
	}
	if !includePrivate {
		out.Email = nil
		out.Phone = nil
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName        *string  `json:"full_name"`
		Bio             *string  `json:"bio"`
		AvatarURL       *string  `json:"avatar_url"`
		Languages       []string `json:"languages"`
		TravelInterests []string `json:"travel_interests"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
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

	if req.FullName != nil {
		name := strings.TrimSpace(*req.FullName)
		if name == "" {
			response.Error(w, http.StatusBadRequest, "full_name cannot be empty")
			return
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET full_name = $2, updated_at = NOW() WHERE id = $1`, userID, name); err != nil {
			response.Error(w, http.StatusInternalServerError, "update failed")
			return
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE profiles
		SET bio = COALESCE($2, bio),
		    avatar_url = COALESCE($3, avatar_url),
		    languages = COALESCE($4, languages),
		    travel_interests = COALESCE($5, travel_interests),
		    updated_at = NOW()
		WHERE user_id = $1`,
		userID, req.Bio, req.AvatarURL, req.Languages, req.TravelInterests,
	); err != nil {
		response.Error(w, http.StatusInternalServerError, "profile update failed")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

