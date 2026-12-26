package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestRecommendationIntermediates(t *testing.T) {
	const first = `{"latitude":58.25,"longitude":15.5}`
	const second = `{"latitude":58.75,"longitude":14.25}`
	const zero = `{"latitude":0,"longitude":0}`
	limit, err := planner.ParseTimeLimit("0.012345678901234567890")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, locations, last string
		valid                 bool
	}{
		{"entered order", journeyLocations, second, true},
		{"missing latitude", journeyLocations, `{"longitude":14.25}`, false},
		{"missing longitude", journeyLocations, `{"latitude":58.75}`, false},
		{"latitude out of range", journeyLocations, `{"latitude":-90.1,"longitude":14.25}`, false},
		{"longitude out of range", journeyLocations, `{"latitude":58.75,"longitude":180.1}`, false},
		{"invalid origin", `"origin":{"latitude":90.1,"longitude":0},"destination":` + zero, second, false},
		{"invalid destination", `"origin":` + zero + `,"destination":{"latitude":0,"longitude":-180.1}`, second, false},
		{"zero coordinates", `"origin":` + zero + `,"destination":` + zero, zero, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []planner.Request
			provider := WithRecommendations(func(_ context.Context, req planner.Request) (RecommendationSession, error) {
				requests = append(requests, req)
				return RecommendationSession{}, nil
			})
			body := journeyStart + tc.locations + "," + fullOrder + `,"intermediates":[` + first + "," + tc.last + "]}"
			w := postRecommendations(t, body, "application/json", provider, WithPlanTimeout(time.Second))
			if !tc.valid {
				if w.Code != http.StatusBadRequest || len(requests) != 0 {
					t.Fatalf("got HTTP %d and %d provider calls, want 400 and no calls", w.Code, len(requests))
				}
				return
			}
			// The empty session stops the search immediately after the request boundary.
			if w.Code != http.StatusServiceUnavailable || len(requests) != 1 {
				t.Fatalf("got HTTP %d and %d provider calls, want 503 and one call", w.Code, len(requests))
			}
			got := requests[0]
			want := []planner.Point{{Latitude: 58.25, Longitude: 15.5}, {Latitude: 58.75, Longitude: 14.25}}
			if tc.last == zero {
				want[1] = planner.Point{}
				if got.Origin != (planner.Point{}) || got.Destination != (planner.Point{}) {
					t.Error("zero endpoints changed")
				}
			}
			if !slices.Equal(got.Intermediates, want) {
				t.Errorf("intermediates = %v, want %v", got.Intermediates, want)
			}
			if got.AdditionalTimeLimit != limit {
				t.Error("journey-wide budget changed")
			}
			if !slices.Equal(got.AttributeOrder, []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3}) {
				t.Errorf("attribute order changed to %v", got.AttributeOrder)
			}
		})
	}
}
