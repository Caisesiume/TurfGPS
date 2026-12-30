package valhalla

import (
	"context"
	"errors"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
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

func TestPedestrianEndpointMatch(t *testing.T) {
	points := []planner.Point{traceA, traceB, traceB, traceC, traceD}
	shape := encodeShape(points)
	short := encodeShape(points[:4])
	first := traceAnswer(short, traceEdge{WayID: 91, EndShapeIndex: 1}, traceEdge{WayID: 92, BeginShapeIndex: 1, EndShapeIndex: 3})
	exact := traceAnswer(shape, traceEdge{WayID: 91, EndShapeIndex: 1}, traceEdge{WayID: 92, BeginShapeIndex: 1, EndShapeIndex: 4})
	for _, tc := range []struct {
		name, initial, alternate string
		status, calls            int
		ok                       bool
	}{
		{"exact", exact, "", 200, 1, true},
		{"two missing", traceAnswer(encodeShape(points[:2]), traceEdge{WayID: 91, EndShapeIndex: 1}), exact, 200, 1, false},
		{"divergent end", traceAnswer(encodeShape([]planner.Point{traceA, traceB, traceD}), traceEdge{WayID: 91, EndShapeIndex: 2}), exact, 200, 1, false},
		{"unrelated", traceAnswer(encodeShape([]planner.Point{traceC, traceD}), traceEdge{WayID: 91, EndShapeIndex: 1}), exact, 200, 1, false},
		{"uncovered prefix", traceAnswer(short, traceEdge{WayID: 91, EndShapeIndex: 0}), exact, 200, 1, false},
		{"recover", first, exact, 200, 2, true},
		{"conflict", first, strings.Replace(exact, "91", "99", 1), 200, 2, false},
		{"later conflict", first, strings.Replace(exact, "92", "99", 1), 200, 2, false},
		{"still short", first, first, 200, 2, false},
		{"partial alternate", first, traceAnswer(shape, traceEdge{WayID: 91, EndShapeIndex: 1}), 200, 2, false},
		{"malformed initial", traceAnswer(short, traceEdge{EndShapeIndex: 1}), exact, 200, 1, false},
		{"timeout", first, exact, http.StatusGatewayTimeout, 1, false},
		{"engine error", first, exact, 500, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := startFake(t, &fakeEngine{trace: func(req map[string]any) (int, string) {
				if calls.Add(1) == 1 {
					return tc.status, tc.initial
				}
				var want []any
				for i, p := range points {
					vertex := map[string]any{"lat": p.Latitude, "lon": p.Longitude}
					if i == 0 || i == len(points)-1 {
						vertex["search_cutoff"] = float64(1)
					}
					want = append(want, vertex)
				}
				if !reflect.DeepEqual(req["shape"], want) || req["encoded_polyline"] != nil || req["costing"] != "pedestrian" || req["shape_match"] != "edge_walk" || len(req) != 4 {
					t.Errorf("alternate %v", req)
				}
				return 200, tc.alternate
			}})
			edges, err := c.traceShape(t.Context(), shape, points, costingPedestrian)
			if int(calls.Load()) != tc.calls || (tc.ok && (err != nil || len(edges) != 2 || !slices.Equal(joined(edges), points))) || (!tc.ok && (!errors.Is(err, ErrWaysUnnamed) || len(edges) != 0)) {
				t.Fatalf("%d calls, edges %v, err %v", calls.Load(), edges, err)
			}
		})
	}
}

func TestCarDoesNotRecoverPrefix(t *testing.T) {
	points := []planner.Point{traceA, traceB, traceC}
	var calls atomic.Int32
	c := startFake(t, &fakeEngine{trace: func(map[string]any) (int, string) {
		calls.Add(1)
		return http.StatusOK, traceAnswer(encodeShape(points[:2]), traceEdge{WayID: 91, EndShapeIndex: 1})
	}})
	edges, err := c.traceShape(t.Context(), encodeShape(points), points, costingCar)
	if calls.Load() != 1 || !errors.Is(err, ErrWaysUnnamed) || len(edges) != 0 {
		t.Fatalf("%d calls, edges %v, err %v", calls.Load(), edges, err)
	}
}
