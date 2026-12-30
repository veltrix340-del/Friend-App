package matching

import (
	"testing"
	"time"
)

func TestMatchRouteOverlapAndExact(t *testing.T) {
	alappuzha := Point{Name: "Alappuzha", Lat: 9.4981, Lng: 76.3388}
	cherthala := Point{Name: "Cherthala", Lat: 9.6838, Lng: 76.3364}
	aroor := Point{Name: "Aroor", Lat: 9.8768, Lng: 76.3061}
	kochi := Point{Name: "Kochi", Lat: 9.9312, Lng: 76.2673}
	trivandrum := Point{Name: "Trivandrum", Lat: 8.5241, Lng: 76.9366}

	dep := time.Now().UTC().Add(2 * time.Hour)

	candidates := []Candidate{
		{
			ID:             "overlap-same-dir",
			Waypoints:      []Point{alappuzha, cherthala, aroor, kochi},
			DepartureAt:    dep.Add(15 * time.Minute),
			AvailableSeats: 2,
			VehicleType:    "car",
		},
		{
			ID:             "reverse-dir",
			Waypoints:      []Point{kochi, aroor, cherthala, alappuzha},
			DepartureAt:    dep,
			AvailableSeats: 2,
			VehicleType:    "car",
		},
		{
			ID:             "unrelated-route",
			Waypoints:      []Point{alappuzha, trivandrum},
			DepartureAt:    dep,
			AvailableSeats: 2,
			VehicleType:    "car",
		},
		{
			ID:             "no-seats",
			Waypoints:      []Point{cherthala, kochi},
			DepartureAt:    dep,
			AvailableSeats: 0,
			VehicleType:    "car",
		},
	}

	results := Match(Query{
		Origin:      cherthala,
		Destination: kochi,
		DepartureAt: dep,
		MinSeats:    1,
	}, candidates)

	if len(results) != 1 {
		t.Fatalf("expected 1 match, got %d: %+v", len(results), results)
	}
	if results[0].JourneyID != "overlap-same-dir" {
		t.Fatalf("unexpected journey id: %s", results[0].JourneyID)
	}
	if results[0].MatchType != "exact_destination" {
		t.Fatalf("expected exact_destination, got %s", results[0].MatchType)
	}
}

