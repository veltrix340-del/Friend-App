package matching

import (
	"fmt"
	"math"
	"sort"
	"time"
)

type Point struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

type Query struct {
	Origin       Point
	Destination  Point
	DepartureAt  time.Time
	MinSeats     int
	VehicleType  string // optional: car, motorcycle, scooter
	MaxPickupKm  float64
	MaxTimeDiffH float64
}

type Candidate struct {
	ID             string
	Waypoints      []Point // ordered: origin, intermediate stops..., destination
	DepartureAt    time.Time
	AvailableSeats int
	VehicleType    string
}

type Result struct {
	JourneyID    string   `json:"journey_id"`
	Score        float64  `json:"score"`       // 0..100
	OverlapPct   float64  `json:"overlap_pct"` // 0..100
	PickupDistKm float64  `json:"pickup_dist_km"`
	DestDistKm   float64  `json:"dest_dist_km"`
	TimeDiffMin  float64  `json:"time_diff_min"`
	MatchType    string   `json:"match_type"` // "exact_destination" | "overlapping_route"
	Reasons      []string `json:"reasons"`
}

const (
	earthRadiusKm = 6371.0
	corridorKm    = 5.0 // max perpendicular distance from route segment to count as passing nearby
	minOverlapPct = 25.0
)

func Match(q Query, candidates []Candidate) []Result {
	if q.MaxPickupKm <= 0 {
		q.MaxPickupKm = 15
	}
	if q.MaxTimeDiffH <= 0 {
		q.MaxTimeDiffH = 4
	}
	if q.MinSeats <= 0 {
		q.MinSeats = 1
	}

	riderTripKm := HaversineKm(q.Origin, q.Destination)
	results := []Result{}

	for _, c := range candidates {
		if c.AvailableSeats < q.MinSeats || len(c.Waypoints) < 2 {
			continue
		}
		if q.VehicleType != "" && c.VehicleType != q.VehicleType {
			continue
		}

		timeDiff := math.Abs(c.DepartureAt.Sub(q.DepartureAt).Minutes())
		if !q.DepartureAt.IsZero() && timeDiff > q.MaxTimeDiffH*60 {
			continue
		}

		// Project rider's origin and destination onto candidate's ordered route
		pickDist, pickIdx, pickAlong := nearestOnRoute(q.Origin, c.Waypoints)
		destDist, destIdx, destAlong := nearestOnRoute(q.Destination, c.Waypoints)

		// Must be travelling in the SAME direction (pickup before destination)
		if destIdx < pickIdx || (destIdx == pickIdx && destAlong <= pickAlong) {
			continue
		}

		exactDest := destDist <= 3.0
		if pickDist > q.MaxPickupKm && !exactDest {
			continue
		}

		// Overlap is the fraction of the rider's trip covered inside corridorKm
		coveredKm := math.Max(0, destAlong-pickAlong)
		overlapPct := 0.0
		if riderTripKm > 0.1 {
			overlapPct = math.Min(100, (coveredKm/riderTripKm)*100)
		}
		if !exactDest && (destDist > corridorKm*2 || overlapPct < minOverlapPct) {
			continue
		}

		// Weighted score: overlap 40%, pickup proximity 25%, dest proximity 20%, time 15%
		overlapScore := overlapPct / 100.0
		pickupScore := math.Max(0, 1.0-pickDist/q.MaxPickupKm)
		destScore := math.Max(0, 1.0-destDist/15.0)
		timeScore := 1.0
		if !q.DepartureAt.IsZero() {
			timeScore = math.Max(0, 1.0-timeDiff/(q.MaxTimeDiffH*60))
		}
		score := math.Round((overlapScore*40+pickupScore*25+destScore*20+timeScore*15)*10) / 10

		matchType := "overlapping_route"
		reasons := []string{}
		if exactDest {
			matchType = "exact_destination"
			reasons = append(reasons, "Same destination")
		} else {
			reasons = append(reasons, fmt.Sprintf("%.0f%% route overlap", overlapPct))
		}
		reasons = append(reasons, fmt.Sprintf("Pickup %.1f km away", pickDist))
		if !q.DepartureAt.IsZero() {
			reasons = append(reasons, fmt.Sprintf("Departs within %.0f min", timeDiff))
		}

		results = append(results, Result{
			JourneyID:    c.ID,
			Score:        score,
			OverlapPct:   math.Round(overlapPct*10) / 10,
			PickupDistKm: math.Round(pickDist*10) / 10,
			DestDistKm:   math.Round(destDist*10) / 10,
			TimeDiffMin:  math.Round(timeDiff),
			MatchType:    matchType,
			Reasons:      reasons,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
	return results
}

func HaversineKm(a, b Point) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(h))
}

func nearestOnRoute(p Point, waypoints []Point) (minDist float64, segIdx int, alongKm float64) {
	minDist = math.MaxFloat64
	cumKm := 0.0
	for i := 0; i < len(waypoints)-1; i++ {
		a, b := waypoints[i], waypoints[i+1]
		segLen := HaversineKm(a, b)
		d, t := distToSegmentKm(p, a, b)
		if d < minDist {
			minDist = d
			segIdx = i
			alongKm = cumKm + t*segLen
		}
		cumKm += segLen
	}
	return minDist, segIdx, alongKm
}

func distToSegmentKm(p, a, b Point) (dist float64, t float64) {
	// Equirectangular local projection (accurate for regional routes)
	refLat := a.Lat * math.Pi / 180
	cosLat := math.Cos(refLat)
	ax, ay := 0.0, 0.0
	bx := (b.Lng - a.Lng) * math.Pi / 180 * earthRadiusKm * cosLat
	by := (b.Lat - a.Lat) * math.Pi / 180 * earthRadiusKm
	px := (p.Lng - a.Lng) * math.Pi / 180 * earthRadiusKm * cosLat
	py := (p.Lat - a.Lat) * math.Pi / 180 * earthRadiusKm

	dx, dy := bx-ax, by-ay
	lenSq := dx*dx + dy*dy
	if lenSq == 0 {
		return math.Hypot(px, py), 0
	}
	t = (px*dx + py*dy) / lenSq
	t = math.Max(0, math.Min(1, t))
	projX, projY := ax+t*dx, ay+t*dy
	return math.Hypot(px-projX, py-projY), t
}
