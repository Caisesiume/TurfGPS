package valhalla

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestRoutesCheckEveryTrip(t *testing.T) {
	t.Parallel()
	from, to := planner.Point{Latitude: 57}, planner.Point{Latitude: 58}
	primary := leg{Shape: encodeShape([]planner.Point{from, to}), Summary: aMinuteAndAHalf, Maneuvers: []maneuver{byCar}}
	second := leg{Shape: encodeShape([]planner.Point{from, {Latitude: 57.5}, to}), Summary: &legSummary{Time: 123}, Maneuvers: []maneuver{byCar}}

	for _, want := range []error{nil, ErrNotDriven, ErrWaysUnnamed} {
		alt := second
		if want == ErrNotDriven {
			alt.Maneuvers = []maneuver{{TravelMode: "pedestrian", TravelType: "foot"}}
		}
		engine, client := startEngine(t, func(req map[string]any) (int, string) {
			if req["alternates"] != float64(1) || req["costing"] != "auto" || req["directions_type"] != "maneuvers" {
				t.Errorf("unexpected options request: %v", req)
			}
			return http.StatusOK, strings.TrimSuffix(answer(primary), "}") + `,"alternates":[` + answer(alt) + `]}`
		})
		engine.trace = func(req map[string]any) (int, string) {
			if req["shape_match"] != "edge_walk" || req["costing"] != "auto" {
				t.Errorf("unexpected trace: %v", req)
			}
			if req["encoded_polyline"] == second.Shape {
				if want == ErrWaysUnnamed {
					return http.StatusBadRequest, `{"error_code":442}`
				}
				return http.StatusOK, traceAnswer(second.Shape, traceEdge{WayID: 2, EndShapeIndex: 2})
			}
			return echoTrace(req)
		}
		routes, err := client.Routes(t.Context(), from, to)
		if want != nil {
			if !errors.Is(err, want) || errors.Is(err, planner.ErrNoRoute) || len(routes) != 0 {
				t.Fatalf("got %d routes, err %v, want none and %v", len(routes), err, want)
			}
			continue
		}
		if err != nil || len(routes) != 2 || routes[0].Duration != 90*time.Second || routes[1].Duration != 123*time.Second ||
			routes[0].Edges[0].WayID != 1 || routes[1].Edges[0].WayID != 2 {
			t.Fatalf("routes lost their own traces or times: %+v, %v", routes, err)
		}
	}
}
