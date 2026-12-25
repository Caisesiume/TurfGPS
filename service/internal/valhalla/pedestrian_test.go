package valhalla

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestPedestrianPath(t *testing.T) {
	t.Parallel()
	points := []planner.Point{traceA, traceB, traceC}
	shape := encodeShape(points)
	foot := maneuver{TravelMode: "pedestrian", TravelType: "foot"}
	walk := leg{Shape: shape, Summary: aMinuteAndAHalf, Maneuvers: []maneuver{foot, foot}}
	trace := traceAnswer(shape, traceEdge{WayID: 91, EndShapeIndex: 1}, traceEdge{WayID: 92, BeginShapeIndex: 1, EndShapeIndex: 2})
	// Endpoints are intentionally displaced from the request.
	from, to := traceA, traceD
	from.Longitude += 0.00001
	for _, tc := range []struct {
		name, route, trace string
		ok                 bool
	}{
		{"walk", answer(walk), trace, true},
		{"drive", answer(leg{Shape: shape, Maneuvers: []maneuver{byCar}}), trace, false},
		{"mixed", answer(leg{Shape: shape, Maneuvers: []maneuver{foot, byCar}}), trace, false},
		{"unknown", answer(leg{Shape: shape, Maneuvers: []maneuver{{TravelMode: "pedestrian"}}}), trace, false},
		{"no maneuvers", answer(leg{Shape: shape}), trace, false},
		{"duplicate mode", strings.Replace(answer(walk), `"travel_mode":`, `"travel_mode":"drive","travel_mode":`, 1), trace, false},
		{"two legs", answer(walk, walk), trace, false},
		{"missing", `{}`, trace, false},
		{"bad shape", answer(leg{Shape: "?", Maneuvers: []maneuver{foot}}), trace, false},
		{"stationary", answer(leg{Shape: encodeShape([]planner.Point{traceA, traceA}), Maneuvers: []maneuver{foot}}), trace, false},
		{"other path", answer(walk), traceAnswer(encodeShape([]planner.Point{traceA, traceD, traceC}), traceEdge{WayID: 91, EndShapeIndex: 2}), false},
		{"missing ending", answer(walk), traceAnswer(shape, traceEdge{WayID: 91, EndShapeIndex: 1}), false},
		{"unnamed", answer(walk), traceAnswer(shape, traceEdge{EndShapeIndex: 2}), false},
		{"duplicate way", answer(walk), strings.Replace(trace, `"way_id":`, `"way_id":1,"way_id":`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := startFake(t, &fakeEngine{
				respond: func(req map[string]any) (int, string) {
					if req["costing"] != "pedestrian" || req["directions_type"] != "maneuvers" || len(req) != 3 {
						t.Errorf("route %v", req)
					}
					return http.StatusOK, tc.route
				},
				trace: func(req map[string]any) (int, string) {
					if req["costing"] != "pedestrian" || req["shape_match"] != "edge_walk" || req["encoded_polyline"] != shape || len(req) != 4 {
						t.Errorf("trace %v", req)
					}
					return http.StatusOK, tc.trace
				},
			})
			p, err := c.PedestrianPath(t.Context(), from, to)
			if (err == nil) != tc.ok || (!tc.ok && len(p.Edges) > 0) {
				t.Fatalf("path %+v, error %v", p, err)
			}
			if tc.ok && (p.RequestedFrom != from || p.RequestedTo != to || len(p.Edges) != 2 || p.Edges[0].WayID != 91 || p.Edges[1].WayID != 92 || !slices.Equal(joined(p.Edges), points)) {
				t.Fatal(p)
			}
		})
	}
}

func TestPedestrianFailures(t *testing.T) {
	t.Parallel()
	c := startFake(t, &fakeEngine{respond: func(map[string]any) (int, string) { return http.StatusBadRequest, `{"error_code":442}` }})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.PedestrianPath(ctx, traceA, traceB); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := c.PedestrianPath(t.Context(), planner.Point{Latitude: math.NaN()}, traceB); err == nil {
		t.Fatal("NaN accepted")
	}
	var engine *engineFailure
	if _, err := c.PedestrianPath(t.Context(), traceA, traceB); !errors.As(err, &engine) || engine.code != 442 {
		t.Fatalf("lost engine failure: %v", err)
	}
	c = startFake(t, &fakeEngine{
		respond: func(map[string]any) (int, string) {
			return http.StatusOK, answer(leg{Shape: encodeShape([]planner.Point{traceA, traceB}), Maneuvers: []maneuver{{TravelMode: "pedestrian", TravelType: "foot"}}})
		},
		trace: func(map[string]any) (int, string) { return http.StatusBadRequest, `{"error_code":443}` },
	})
	if path, err := c.PedestrianPath(t.Context(), traceA, traceB); !errors.Is(err, ErrWaysUnnamed) || !errors.As(err, &engine) || engine.code != 443 || len(path.Edges) > 0 {
		t.Fatalf("failed trace returned %+v, %v", path, err)
	}
}
