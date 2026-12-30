package expenses

import (
	"testing"

	"github.com/google/uuid"
)

func TestCalculateSharesEqualWithRemainder(t *testing.T) {
	u1, u2, u3 := uuid.New(), uuid.New(), uuid.New()
	parts := []Participant{{UserID: u1}, {UserID: u2}, {UserID: u3}}

	shares, err := CalculateShares(1000, "equal", parts, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var sum int64
	for _, s := range shares {
		sum += s.AmountPaise
	}
	if sum != 1000 {
		t.Fatalf("expected sum 1000 paise, got %d", sum)
	}
	if shares[0].AmountPaise != 334 || shares[1].AmountPaise != 333 || shares[2].AmountPaise != 333 {
		t.Fatalf("unexpected remainder distribution: %+v", shares)
	}
}

func TestCalculateSharesDistanceSumsExactly(t *testing.T) {
	u1, u2, u3 := uuid.New(), uuid.New(), uuid.New()
	parts := []Participant{
		{UserID: u1, DistanceKm: 30},
		{UserID: u2, DistanceKm: 20},
		{UserID: u3, DistanceKm: 10},
	}

	shares, err := CalculateShares(72001, "distance", parts, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var sum int64
	for _, s := range shares {
		sum += s.AmountPaise
	}
	if sum != 72001 {
		t.Fatalf("expected exact sum 72001, got %d", sum)
	}
}

func TestCalculateSharesCustomValidation(t *testing.T) {
	u1, u2 := uuid.New(), uuid.New()
	parts := []Participant{{UserID: u1}, {UserID: u2}}

	if _, err := CalculateShares(500, "custom", parts, map[uuid.UUID]int64{u1: 200, u2: 200}); err == nil {
		t.Fatal("expected error when custom shares do not sum to total")
	}
	shares, err := CalculateShares(500, "custom", parts, map[uuid.UUID]int64{u1: 300, u2: 200})
	if err != nil || len(shares) != 2 {
		t.Fatalf("expected valid custom split, got err=%v shares=%v", err, shares)
	}
}

