package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"travel-backend/internal/auth"
)

func TestAuthenticateBearerToken(t *testing.T) {
	tm := auth.NewTokenManager("test-secret-key-at-least-32-chars!!", 15*time.Minute, 24*time.Hour)
	uid := uuid.New()
	tok, err := tm.IssueAccess(uid, "user")
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	handler := Authenticate(tm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserID(r.Context()) != uid {
			t.Fatalf("expected user %s, got %s", uid, UserID(r.Context()))
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Valid Bearer token with space
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Missing space after Bearer must fail cleanly
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	req2.Header.Set("Authorization", "Bearer"+tok)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec2.Code)
	}
}

