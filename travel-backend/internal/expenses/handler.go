package expenses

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

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	var req struct {
		Category    string              `json:"category"` // petrol, diesel, toll, parking, other
		Description string              `json:"description"`
		AmountPaise int64               `json:"amount_paise"`
		SplitMethod string              `json:"split_method"` // equal, distance, custom
		Custom      map[uuid.UUID]int64 `json:"custom_shares"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	switch req.Category {
	case "petrol", "diesel", "toll", "parking", "other":
	default:
		response.Error(w, http.StatusBadRequest, "invalid category")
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
	if err := tx.QueryRow(ctx, `SELECT owner_id FROM journeys WHERE id = $1`, journeyID).Scan(&ownerID); err != nil || ownerID != userID {
		response.Error(w, http.StatusForbidden, "only the journey owner can add expenses")
		return
	}

	rows, err := tx.Query(ctx, `
		SELECT user_id, ride_distance_km FROM journey_members
		WHERE journey_id = $1 AND status IN ('active', 'completed')`, journeyID,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	var participants []Participant
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.UserID, &p.DistanceKm); err == nil {
			participants = append(participants, p)
		}
	}
	rows.Close()

	shares, err := CalculateShares(req.AmountPaise, req.SplitMethod, participants, req.Custom)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	var expenseID uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO expenses (journey_id, created_by, category, description, amount_paise, split_method)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		journeyID, userID, req.Category, req.Description, req.AmountPaise, req.SplitMethod,
	).Scan(&expenseID); err != nil {
		response.Error(w, http.StatusInternalServerError, "could not create expense")
		return
	}

	for _, s := range shares {
		// Driver's own share starts as settled/approved
		status, approval := "pending", "pending"
		if s.UserID == ownerID {
			status, approval = "settled", "approved"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO expense_shares (expense_id, user_id, amount_paise, approval, status)
			VALUES ($1, $2, $3, $4, $5)`,
			expenseID, s.UserID, s.AmountPaise, approval, status,
		); err != nil {
			response.Error(w, http.StatusInternalServerError, "could not save share")
			return
		}
		if s.UserID != ownerID {
			_, _ = tx.Exec(ctx, `
				INSERT INTO notifications (user_id, type, title, body, data)
				VALUES ($1, 'expense_added', 'New Journey Expense', 'Review your share for a shared expense.',
				        jsonb_build_object('journey_id', $2::text, 'expense_id', $3::text))`,
				s.UserID, journeyID, expenseID,
			)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusCreated, map[string]any{"expense_id": expenseID, "shares": shares})
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	expenseID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid expense id")
		return
	}
	tag, err := h.db.Exec(r.Context(), `
		UPDATE expense_shares SET approval = 'approved', updated_at = NOW()
		WHERE expense_id = $1 AND user_id = $2`, expenseID, middleware.UserID(r.Context()),
	)
	if err != nil || tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "expense share not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"approval": "approved"})
}

func (h *Handler) Dispute(w http.ResponseWriter, r *http.Request) {
	expenseID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid expense id")
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = response.Decode(r, &body)
	tag, err := h.db.Exec(r.Context(), `
		UPDATE expense_shares SET approval = 'disputed', status = 'disputed', dispute_note = $3, updated_at = NOW()
		WHERE expense_id = $1 AND user_id = $2`, expenseID, middleware.UserID(r.Context()), body.Note,
	)
	if err != nil || tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "expense share not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "disputed"})
}

func (h *Handler) RecordPayment(w http.ResponseWriter, r *http.Request) {
	shareID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid share id")
		return
	}
	var req struct {
		AmountPaise int64  `json:"amount_paise"`
		Method      string `json:"method"` // cash, upi_external
		Reference   string `json:"reference"`
	}
	if err := response.Decode(r, &req); err != nil || req.AmountPaise <= 0 {
		response.Error(w, http.StatusBadRequest, "valid amount_paise required")
		return
	}
	if req.Method != "cash" && req.Method != "upi_external" {
		response.Error(w, http.StatusBadRequest, "method must be cash or upi_external")
		return
	}
	userID := middleware.UserID(r.Context())
	ctx := r.Context()

	var ownerID, shareUserID uuid.UUID
	err = h.db.QueryRow(ctx, `
		SELECT e.created_by, es.user_id
		FROM expense_shares es
		JOIN expenses e ON e.id = es.expense_id
		WHERE es.id = $1`, shareID,
	).Scan(&ownerID, &shareUserID)
	if err != nil || shareUserID != userID {
		response.Error(w, http.StatusForbidden, "not allowed")
		return
	}

	var payID uuid.UUID
	if err := h.db.QueryRow(ctx, `
		INSERT INTO payments (share_id, payer_id, receiver_id, amount_paise, method, reference, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'claimed') RETURNING id`,
		shareID, userID, ownerID, req.AmountPaise, req.Method, req.Reference,
	).Scan(&payID); err != nil {
		response.Error(w, http.StatusInternalServerError, "could not record payment")
		return
	}
	_, _ = h.db.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		VALUES ($1, 'payment_confirmation_requested', 'Confirm Payment', 'A passenger marked an expense share as paid.',
		        jsonb_build_object('payment_id', $2::text, 'share_id', $3::text))`,
		ownerID, payID, shareID,
	)
	response.JSON(w, http.StatusCreated, map[string]any{"payment_id": payID, "status": "claimed"})
}

func (h *Handler) ConfirmPayment(w http.ResponseWriter, r *http.Request) {
	payID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid payment id")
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

	var shareID, receiverID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT share_id, receiver_id FROM payments WHERE id = $1 AND status = 'claimed' FOR UPDATE`, payID,
	).Scan(&shareID, &receiverID); err != nil || receiverID != userID {
		response.Error(w, http.StatusForbidden, "payment not found or already processed")
		return
	}
	_, _ = tx.Exec(ctx, `UPDATE payments SET status = 'confirmed', confirmed_at = NOW() WHERE id = $1`, payID)

	var owed, paid int64
	_ = tx.QueryRow(ctx, `SELECT amount_paise FROM expense_shares WHERE id = $1 FOR UPDATE`, shareID).Scan(&owed)
	_ = tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_paise), 0) FROM payments WHERE share_id = $1 AND status = 'confirmed'`,
		shareID,
	).Scan(&paid)

	newStatus := "partial"
	if paid >= owed {
		newStatus = "settled"
	}
	_, _ = tx.Exec(ctx, `UPDATE expense_shares SET status = $2, updated_at = NOW() WHERE id = $1`, shareID, newStatus)

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"payment_status": "confirmed", "share_status": newStatus})
}

func (h *Handler) ListByJourney(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	userID := middleware.UserID(r.Context())
	var isMember bool
	_ = h.db.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM journey_members WHERE journey_id = $1 AND user_id = $2)`,
		journeyID, userID,
	).Scan(&isMember)
	if !isMember {
		response.Error(w, http.StatusForbidden, "not a participant of this journey")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT e.id, e.category, e.description, e.amount_paise, e.split_method,
		       es.id, es.user_id, es.amount_paise, es.approval, es.status
		FROM expenses e
		JOIN expense_shares es ON es.expense_id = e.id
		WHERE e.journey_id = $1
		ORDER BY e.created_at DESC`, journeyID,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type row struct {
		ExpenseID   uuid.UUID `json:"expense_id"`
		Category    string    `json:"category"`
		Description string    `json:"description"`
		TotalPaise  int64     `json:"total_paise"`
		SplitMethod string    `json:"split_method"`
		ShareID     uuid.UUID `json:"share_id"`
		UserID      uuid.UUID `json:"user_id"`
		SharePaise  int64     `json:"share_paise"`
		Approval    string    `json:"approval"`
		ShareStatus string    `json:"share_status"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.ExpenseID, &x.Category, &x.Description, &x.TotalPaise, &x.SplitMethod,
			&x.ShareID, &x.UserID, &x.SharePaise, &x.Approval, &x.ShareStatus); err == nil {
			out = append(out, x)
		}
	}
	response.JSON(w, http.StatusOK, out)
}

func (h *Handler) ListPaymentsByJourney(w http.ResponseWriter, r *http.Request) {
	journeyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid journey id")
		return
	}
	userID := middleware.UserID(r.Context())
	var isMember bool
	_ = h.db.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM journey_members WHERE journey_id = $1 AND user_id = $2)`,
		journeyID, userID,
	).Scan(&isMember)
	if !isMember {
		response.Error(w, http.StatusForbidden, "not a participant of this journey")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT p.id, p.share_id, p.payer_id, p.receiver_id, p.amount_paise, p.method, p.reference, p.status, p.confirmed_at
		FROM payments p
		JOIN expense_shares es ON es.id = p.share_id
		JOIN expenses e ON e.id = es.expense_id
		WHERE e.journey_id = $1
		ORDER BY p.created_at DESC`, journeyID,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type row struct {
		ID          uuid.UUID `json:"id"`
		ShareID     uuid.UUID `json:"share_id"`
		PayerID     uuid.UUID `json:"payer_id"`
		ReceiverID  uuid.UUID `json:"receiver_id"`
		AmountPaise int64     `json:"amount_paise"`
		Method      string    `json:"method"`
		Reference   string    `json:"reference"`
		Status      string    `json:"status"`
		ConfirmedAt any       `json:"confirmed_at"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.ID, &x.ShareID, &x.PayerID, &x.ReceiverID, &x.AmountPaise,
			&x.Method, &x.Reference, &x.Status, &x.ConfirmedAt); err == nil {
			out = append(out, x)
		}
	}
	response.JSON(w, http.StatusOK, out)
}
