package expenses

import (
	"errors"
	"math"
	"sort"

	"github.com/google/uuid"
)

type Participant struct {
	UserID     uuid.UUID
	DistanceKm float64
}

type Share struct {
	UserID      uuid.UUID `json:"user_id"`
	AmountPaise int64     `json:"amount_paise"`
}

func CalculateShares(totalPaise int64, method string, participants []Participant, custom map[uuid.UUID]int64) ([]Share, error) {
	if totalPaise <= 0 {
		return nil, errors.New("amount must be positive")
	}
	if len(participants) == 0 {
		return nil, errors.New("no participants found")
	}

	switch method {
	case "equal":
		n := int64(len(participants))
		base := totalPaise / n
		rem := totalPaise % n
		out := make([]Share, len(participants))
		for i, p := range participants {
			amt := base
			if int64(i) < rem {
				amt++
			}
			out[i] = Share{UserID: p.UserID, AmountPaise: amt}
		}
		return out, nil

	case "distance":
		totalDist := 0.0
		for _, p := range participants {
			if p.DistanceKm > 0 {
				totalDist += p.DistanceKm
			}
		}
		if totalDist <= 0 {
			return CalculateShares(totalPaise, "equal", participants, nil)
		}
		type item struct {
			idx  int
			frac float64
		}
		out := make([]Share, len(participants))
		fracs := make([]item, len(participants))
		var allocated int64
		for i, p := range participants {
			exact := float64(totalPaise) * (math.Max(0, p.DistanceKm) / totalDist)
			fl := math.Floor(exact)
			out[i] = Share{UserID: p.UserID, AmountPaise: int64(fl)}
			fracs[i] = item{idx: i, frac: exact - fl}
			allocated += int64(fl)
		}
		leftover := totalPaise - allocated
		sort.Slice(fracs, func(i, j int) bool { return fracs[i].frac > fracs[j].frac })
		for i := int64(0); i < leftover; i++ {
			out[fracs[i].idx].AmountPaise++
		}
		return out, nil

	case "custom":
		var sum int64
		out := make([]Share, 0, len(custom))
		for uid, amt := range custom {
			if amt < 0 {
				return nil, errors.New("custom share cannot be negative")
			}
			sum += amt
			out = append(out, Share{UserID: uid, AmountPaise: amt})
		}
		if sum != totalPaise {
			return nil, errors.New("custom shares must sum exactly to total amount")
		}
		return out, nil

	default:
		return nil, errors.New("invalid split_method")
	}
}
