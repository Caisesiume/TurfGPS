package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type unexpectedRouting struct{ t *testing.T }

func (r unexpectedRouting) Route(context.Context, planner.Point, planner.Point, []planner.Point) (planner.Route, error) {
	r.t.Error("routing started without a destination")
	return planner.Route{}, planner.ErrNotACoordinate
}

// FR-005 (#4): both planning endpoints must refuse before doing any planning.
func TestPlanningRequiresDestination(t *testing.T) {
	t.Parallel()
	const start = journeyStart + `"origin":{"latitude":59.3293,"longitude":18.0686}`
	for _, tc := range []struct{ name, fields string }{
		{"omitted", ""},
		{"null", `,"destination":null`},
		{"empty", `,"destination":{}`},
		{"latitude only", `,"destination":{"latitude":0}`},
		{"longitude only", `,"destination":{"longitude":0}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := start + tc.fields + "}"
			plans := withPlannerOver(t, unexpectedRouting{t}, unexpectedZoneCopy{t})
			if w := postJourney(t, body, plans); w.Code != http.StatusBadRequest {
				t.Errorf("/journeys: got %d %q, want 400", w.Code, w.Body.String())
			}

			open := WithRecommendations(func(context.Context, planner.Request) (RecommendationSession, error) {
				t.Error("opened recommendations without a destination")
				return RecommendationSession{}, nil
			})
			if w := postRecommendations(t, body, "application/json", open, WithPlanTimeout(time.Second)); w.Code != http.StatusBadRequest {
				t.Errorf("/recommendations: got %d %q, want 400", w.Code, w.Body.String())
			}
		})
	}

	t.Run("explicit zero coordinates", func(t *testing.T) {
		body := start + `,"destination":{"latitude":0,"longitude":0}}`
		if w := postJourney(t, body, withFakePlanner(t, straightRouting{})); w.Code != http.StatusOK {
			t.Errorf("/journeys: got %d %q, want 200", w.Code, w.Body.String())
		}

		var requests []planner.Request
		open := WithRecommendations(func(_ context.Context, req planner.Request) (RecommendationSession, error) {
			requests = append(requests, req)
			return RecommendationSession{}, nil
		})
		postRecommendations(t, body, "application/json", open, WithPlanTimeout(time.Second))
		if len(requests) != 1 || requests[0].Destination != (planner.Point{}) {
			t.Errorf("want one recommendation request ending at (0, 0), got %+v", requests)
		}
	})
}
