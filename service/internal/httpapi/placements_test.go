package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type placementRouter struct{ calls int }

func (r *placementRouter) Route(_ context.Context, from, to planner.Point, _ []planner.Point) (planner.Route, error) {
	r.calls++
	return planner.Route{Edges: []planner.Edge{{WayID: 1, Shape: []planner.Point{from, to}}}}, nil
}

func TestPlacedStopsByPoint(t *testing.T) {
	t.Parallel()
	const start = journeyStart + journeyLocations + `,"placed_stops":[`
	const a = `{"latitude":58,"longitude":14}`
	const b = `{"latitude":58,"longitude":15}`
	router := new(placementRouter)
	option := withFakePlanner(t, router)
	for i, pt := range []string{a, b} {
		body := start + `{"after":0,"at":` + pt + `,"access_confirmed_at":` + pt + `}]}`
		rec := postJourney(t, body, option)
		if rec.Code != http.StatusOK {
			t.Fatalf("placed point: %d %s", rec.Code, rec.Body)
		}
		var got struct {
			Locations []wirePoint
			Placed    []int `json:"placed_stop_indices"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Locations) != 3 || len(got.Placed) != 1 || got.Placed[0] != 1 || got.Locations[1].Longitude != float64(14+i) || got.Locations[1].Latitude != 58 {
			t.Fatalf("wrong placement: %+v", got)
		}
	}
	for _, raw := range []string{
		"null", `{"after":0,"at":` + a + `}`, `{"after":0,"at":` + b + `,"access_confirmed_at":` + a + `}`,
		`{"after":0,"candidate_id":12,"at":` + a + `,"access_confirmed_at":` + a + `}`,
		`{"after":1,"at":` + a + `,"access_confirmed_at":` + a + `}`,
		`{"after":0,"at":` + a + `,"at":` + b + `,"access_confirmed_at":` + b + `}`,
		`{"after":0,"at":{"latitude":58},"access_confirmed_at":` + a + `}`,
	} {
		rec := postJourney(t, start+raw+`]}`, option)
		if rec.Code != http.StatusBadRequest || router.calls != 4 {
			t.Fatalf("invalid placement %s: %d, %d calls", raw, rec.Code, router.calls)
		}
	}
}
