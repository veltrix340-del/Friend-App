package auth

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"

	"travel-backend/pkg/response"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db     *pgxpool.Pool
	tokens *TokenManager
}

func NewHandler(db *pgxpool.Pool, tokens *TokenManager) *Handler {
	return &Handler{db: db, tokens: tokens}
}

type registerReq struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
	DOB      string `json:"dob"` // YYYY-MM-DD
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Phone = strings.TrimSpace(req.Phone)
	req.DOB = strings.TrimSpace(req.DOB)

	if req.FullName == "" || (req.Email == "" && req.Phone == "") || len(req.Password) < 8 {
		response.Error(w, http.StatusBadRequest, "name, email or phone, and 8+ char password are required")
		return
	}
	if req.DOB != "" {
		if _, err := time.Parse("2006-01-02", req.DOB); err != nil {
			response.Error(w, http.StatusBadRequest, "date of birth must be in YYYY-MM-DD format")
			return
		}
	}

	pwHash, err := HashPassword(req.Password)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "could not hash password")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var emailPtr, phonePtr, dobPtr *string
	if req.Email != "" {
		emailPtr = &req.Email
	}
	if req.Phone != "" {
		phonePtr = &req.Phone
	}
	if req.DOB != "" {
		dobPtr = &req.DOB
	}

	var userID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, phone, password_hash, dob)
		VALUES ($1, $2, $3, $4, $5::date)
		RETURNING id`,
		req.FullName, emailPtr, phonePtr, pwHash, dobPtr,
	).Scan(&userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" {
				response.Error(w, http.StatusConflict, "account with this email or phone already exists")
				return
			}
			if pgErr.Code == "22007" || pgErr.Code == "22008" {
				response.Error(w, http.StatusBadRequest, "date of birth must be in YYYY-MM-DD format")
				return
			}
		}
		slog.Error("register_insert_failed", "err", err)
		response.Error(w, http.StatusInternalServerError, "could not create account")
		return
	}

	if _, err := tx.Exec(ctx, `INSERT INTO profiles (user_id) VALUES ($1)`, userID); err != nil {
		response.Error(w, http.StatusInternalServerError, "could not create profile")
		return
	}

	otp := generateOTP()
	channel := "phone"
	if req.Phone == "" {
		channel = "email"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO otp_codes (user_id, channel, code_hash, expires_at)
		VALUES ($1, $2, $3, $4)`,
		userID, channel, HashToken(otp), time.Now().UTC().Add(10*time.Minute),
	); err != nil {
		response.Error(w, http.StatusInternalServerError, "could not create verification code")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}

	// Replace with SMS/Email gateway in production
	slog.Info("otp_generated", "user_id", userID, "channel", channel, "otp_dev_only", otp)
	response.JSON(w, http.StatusCreated, map[string]any{
		"user_id": userID,
		"channel": channel,
		"message": "account created; verify OTP to activate",
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"` // email or phone
		Password   string `json:"password"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	id := strings.TrimSpace(strings.ToLower(req.Identifier))

	var userID uuid.UUID
	var pwHash, role string
	var active bool
	err := h.db.QueryRow(r.Context(), `
		SELECT id, password_hash, role, is_active
		FROM users
		WHERE LOWER(email) = $1 OR phone = $1`, id,
	).Scan(&userID, &pwHash, &role, &active)
	if err != nil || !active {
		response.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	ok, err := VerifyPassword(req.Password, pwHash)
	if err != nil || !ok {
		response.Error(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	access, err := h.tokens.IssueAccess(userID, role)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "token error")
		return
	}
	rawRefresh, refreshHash, exp, err := h.tokens.NewRefreshToken()
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "token error")
		return
	}
	if _, err := h.db.Exec(r.Context(), `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, refreshHash, exp,
	); err != nil {
		response.Error(w, http.StatusInternalServerError, "token error")
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"user_id":       userID,
		"access_token":  access,
		"refresh_token": rawRefresh,
	})
}

func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID uuid.UUID `json:"user_id"`
		Code   string    `json:"code"`
	}
	if err := response.Decode(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var otpID uuid.UUID
	var channel string
	err = tx.QueryRow(ctx, `
		SELECT id, channel FROM otp_codes
		WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL AND expires_at > NOW()
		ORDER BY created_at DESC LIMIT 1 FOR UPDATE`,
		req.UserID, HashToken(strings.TrimSpace(req.Code)),
	).Scan(&otpID, &channel)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid or expired OTP")
		return
	}

	_, _ = tx.Exec(ctx, `UPDATE otp_codes SET used_at = NOW() WHERE id = $1`, otpID)
	if channel == "phone" {
		_, _ = tx.Exec(ctx, `UPDATE users SET is_phone_verified = TRUE, updated_at = NOW() WHERE id = $1`, req.UserID)
	} else {
		_, _ = tx.Exec(ctx, `UPDATE users SET is_email_verified = TRUE, updated_at = NOW() WHERE id = $1`, req.UserID)
	}
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := response.Decode(r, &req); err != nil || req.RefreshToken == "" {
		response.Error(w, http.StatusBadRequest, "refresh_token required")
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(ctx)

	var tokenID, userID uuid.UUID
	var role string
	err = tx.QueryRow(ctx, `
		SELECT rt.id, u.id, u.role
		FROM refresh_tokens rt
		JOIN users u ON u.id = rt.user_id
		WHERE rt.token_hash = $1 AND rt.revoked_at IS NULL AND rt.expires_at > NOW() AND u.is_active = TRUE
		FOR UPDATE`, HashToken(req.RefreshToken),
	).Scan(&tokenID, &userID, &role)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}

	_, _ = tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE id = $1`, tokenID)
	rawNew, newHash, exp, err := h.tokens.NewRefreshToken()
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "token error")
		return
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, newHash, exp,
	)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "token error")
		return
	}
	access, err := h.tokens.IssueAccess(userID, role)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "token error")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "commit failed")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{
		"access_token":  access,
		"refresh_token": rawNew,
	})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := response.Decode(r, &req); err != nil || req.RefreshToken == "" {
		response.Error(w, http.StatusBadRequest, "refresh_token required")
		return
	}
	_, _ = h.db.Exec(r.Context(), `
		UPDATE refresh_tokens SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`,
		HashToken(req.RefreshToken),
	)
	response.JSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func generateOTP() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64()+100000)
}
