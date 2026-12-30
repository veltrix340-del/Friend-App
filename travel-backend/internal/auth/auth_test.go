package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("strong-pass-123")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	ok, err := VerifyPassword("strong-pass-123", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verify ok, got ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong-pass", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password rejected, got ok=%v err=%v", ok, err)
	}
}

func TestJWTRoundTrip(t *testing.T) {
	tm := NewTokenManager("test-secret-key-at-least-32-chars!!", 15*time.Minute, 24*time.Hour)
	uid := uuid.New()
	tok, err := tm.IssueAccess(uid, "user")
	if err != nil {
		t.Fatalf("issue failed: %v", err)
	}
	claims, err := tm.ParseAccess(tok)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if claims.UserID != uid || claims.Role != "user" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

