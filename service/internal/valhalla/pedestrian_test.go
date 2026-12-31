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
	move := traceEdge{WayID: 93, EndShapeIndex: 1}
	stop := traceEdge{WayID: 93, BeginShapeIndex: 1, EndShapeIndex: 2}
	tail := encodeShape([]planner.Point{traceC, traceD, traceD})
	last := traceAnswer(tail, move, stop)
	pair := traceAnswer(encodeShape(points[3:]), move)
	wrongEnd := traceAnswer(encodeShape(append(slices.Clone(points[:4]), traceA)), traceEdge{WayID: 99, EndShapeIndex: 4})
	for _, tc := range []struct {
		name    string
		replies []string
		want    []int64
	}{
		{"exact", []string{exact}, []int64{91, 92}},
		{"fresh prefix and final segment", []string{wrongEnd, first, pair}, []int64{91, 92, 93}},
		{"whole answer to prefix", []string{wrongEnd, exact}, nil},
		{"still divergent", []string{wrongEnd, wrongEnd}, nil},
		{"prefix truncated", []string{wrongEnd, traceAnswer(encodeShape(points[:3]), traceEdge{WayID: 91, EndShapeIndex: 2})}, nil},
		{"prefix dropped duplicate", []string{wrongEnd, traceAnswer(encodeShape([]planner.Point{traceA, traceB, traceC}), traceEdge{WayID: 91, EndShapeIndex: 2})}, nil},
		{"prefix extra stationary edge", []string{wrongEnd, traceAnswer(short, traceEdge{WayID: 94}, traceEdge{WayID: 91, EndShapeIndex: 3})}, nil},
		{"prefix terminal only", []string{wrongEnd, last}, nil},
		{"prefix unnamed", []string{wrongEnd, strings.Replace(first, "91", "0", 1)}, nil},
		{"prefix uncovered", []string{wrongEnd, traceAnswer(short, move)}, nil},
		{"prefix refused", []string{wrongEnd, ""}, nil},
		{"fresh final refused", []string{wrongEnd, first, ""}, nil},
		{"fresh final reversed", []string{wrongEnd, first, traceAnswer(encodeShape([]planner.Point{traceD, traceC}), move)}, nil},
		{"fresh final wrong join", []string{wrongEnd, first, traceAnswer(encodeShape([]planner.Point{traceB, traceD}), move)}, nil},
		{"fresh final extra copy", []string{wrongEnd, first, last}, nil},
		{"fresh final missing index", []string{wrongEnd, first, strings.Replace(pair, "end_shape_index", "unused", 1)}, nil},
		{"fresh final wrong endpoint", []string{wrongEnd, first, traceAnswer(encodeShape([]planner.Point{traceC, traceA}), move)}, nil},
		{"two missing", []string{traceAnswer(encodeShape(points[:2]), move)}, nil},
		{"divergent end", []string{traceAnswer(encodeShape([]planner.Point{traceA, traceB, traceD}), traceEdge{WayID: 93, EndShapeIndex: 2})}, nil},
		{"unrelated", []string{traceAnswer(encodeShape(points[3:]), move)}, nil},
		{"extra stationary prefix edge", []string{traceAnswer(short, traceEdge{WayID: 91}, traceEdge{WayID: 92, EndShapeIndex: 3})}, nil},
		{"changed prefix copies", []string{traceAnswer(encodeShape([]planner.Point{traceA, traceB, traceC}), traceEdge{WayID: 91, EndShapeIndex: 2})}, nil},
		{"uncovered prefix", []string{traceAnswer(short, move)}, nil},
		{"malformed initial", []string{traceAnswer(short, traceEdge{EndShapeIndex: 3})}, nil},
		{"invalid earlier ID", []string{strings.Replace(first, "91", "0", 1)}, nil},
		{"invalid last prefix ID", []string{strings.Replace(first, "92", "0", 1)}, nil},
		{"initial error", []string{""}, nil},
		{"recover", []string{first, last}, []int64{91, 92, 93}},
		{"plain terminal", []string{first, traceAnswer(encodeShape(points[3:]), move)}, []int64{91, 92, 93}},
		{"terminal error", []string{first, ""}, nil},
		{"uncovered duplicate", []string{first, traceAnswer(tail, move)}, nil},
		{"unrelated join", []string{first, traceAnswer(encodeShape([]planner.Point{traceB, traceD}), move)}, nil},
		{"reverse", []string{first, traceAnswer(encodeShape([]planner.Point{traceD, traceC}), move)}, nil},
		{"detour", []string{first, traceAnswer(encodeShape([]planner.Point{traceC, traceB, traceD}), move, stop)}, nil},
		{"different stationary way", []string{first, traceAnswer(tail, move, traceEdge{WayID: 94, BeginShapeIndex: 1, EndShapeIndex: 2})}, nil},
		{"different zero index way", []string{first, traceAnswer(tail, traceEdge{WayID: 94}, move, stop)}, nil},
		{"unnamed stationary way", []string{first, traceAnswer(tail, move, traceEdge{BeginShapeIndex: 1, EndShapeIndex: 2})}, nil},
		{"missing index", []string{first, strings.Replace(last, `"end_shape_index":2`, `"unused":2`, 1)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := startFake(t, &fakeEngine{respond: func(map[string]any) (int, string) {
				return 200, answer(leg{Shape: shape, Maneuvers: []maneuver{{TravelMode: "pedestrian", TravelType: "foot"}}})
			}, trace: func(req map[string]any) (int, string) {
				i := int(calls.Add(1)) - 1
				if i >= len(tc.replies) {
					t.Errorf("unexpected trace %v", req)
					return 500, ""
				}
				if req["costing"] != "pedestrian" || req["shape_match"] != "edge_walk" || len(req) != 4 {
					t.Errorf("wrong request %v", req)
				}
				if i == 0 {
					if req["encoded_polyline"] != shape {
						t.Errorf("initial %v", req)
					}
				} else {

					var want []any
					probe := points[3:]
					if i == 1 && tc.replies[0] == wrongEnd {
						probe = points[:4]
					}
					for j, p := range probe {
						vertex := map[string]any{"lat": p.Latitude, "lon": p.Longitude}
						if j == 0 || j == len(probe)-1 {
							vertex["search_cutoff"] = float64(1)
						}
						want = append(want, vertex)
					}
					if !reflect.DeepEqual(req["shape"], want) {
						t.Errorf("probe %v, want %v", req, want)
					}
				}
				if tc.replies[i] == "" {
					return 400, `{"error_code":443}`
				}
				return 200, tc.replies[i]
			}})
			path, err := c.PedestrianPath(t.Context(), traceA, traceD)
			if int(calls.Load()) != len(tc.replies) {
				t.Fatalf("%d traces, want %d", calls.Load(), len(tc.replies))
			}
			if tc.want == nil {
				if !errors.Is(err, ErrWaysUnnamed) || len(path.Edges) != 0 {
					t.Fatalf("path %+v, err %v", path, err)
				}
				var engine *engineFailure
				if slices.Contains(tc.replies, "") && (!errors.As(err, &engine) || engine.code != 443) {
					t.Fatalf("lost engine error %v", err)
				}
				return
			}
			var ways []int64
			for _, edge := range path.Edges {
				ways = append(ways, edge.WayID)
			}
			if err != nil || !slices.Equal(ways, tc.want) || !slices.Equal(joined(path.Edges), points) {
				t.Fatalf("path %+v, err %v", path, err)
			}
		})
	}
}

// Polyline vertices from the pinned PBF. Only the initial divergence is
// recorded engine evidence. The two successful answers are test doubles.
func TestPedestrianBridgeReturn(t *testing.T) {
	points := []planner.Point{
		{Latitude: 57.707050, Longitude: 11.968892},
		{Latitude: 57.707034, Longitude: 11.968900},
		{Latitude: 57.706924, Longitude: 11.968963},
		{Latitude: 57.706915, Longitude: 11.968966},
		{Latitude: 57.706848, Longitude: 11.968910},
		{Latitude: 57.706747, Longitude: 11.968826},
	}
	north := planner.Point{Latitude: 57.7070653, Longitude: 11.9688825}
	ids := []int64{139212861, 44500665, 1179958576, 1179958576, 1179958576}
	reply := func(vertices []planner.Point, ways []int64) string {
		var edges []traceEdge
		for i, id := range ways {
			edges = append(edges, traceEdge{WayID: id, BeginShapeIndex: i, EndShapeIndex: i + 1})
		}
		return traceAnswer(encodeShape(vertices), edges...)
	}
	divergent := slices.Clone(points)
	divergent[5] = planner.Point{Latitude: 57.706828, Longitude: 11.968781}
	var calls atomic.Int32
	c := startFake(t, &fakeEngine{respond: func(map[string]any) (int, string) {
		return 200, answer(leg{Shape: encodeShape(points), Maneuvers: []maneuver{{TravelMode: "pedestrian", TravelType: "foot"}}})
	}, trace: func(req map[string]any) (int, string) {
		switch calls.Add(1) {
		case 1:
			return 200, reply(divergent, append(slices.Clone(ids[:4]), 1179958583))
		case 2:
			if vertices, ok := req["shape"].([]any); ok && len(vertices) == len(points) {
				return 400, `{"error_code":443}`
			}
			return 200, reply(points[:5], ids[:4])
		case 3:
			return 200, reply(points[4:], ids[4:])
		default:
			return 500, ""
		}
	}})
	path, err := c.PedestrianPath(t.Context(), north, points[5])
	if err != nil || calls.Load() != 3 || path.RequestedFrom != north || path.RequestedTo != points[5] ||
		!slices.Equal(joined(path.Edges), points) || len(path.Edges) != len(ids) {
		t.Fatalf("%d traces, path %+v, error %v", calls.Load(), path, err)
	}
	for i, edge := range path.Edges {
		if edge.WayID != ids[i] || !slices.Equal(edge.Shape, points[i:i+2]) {
			t.Fatalf("span %d: %+v", i, edge)
		}
	}
}

func TestCarDoesNotRecoverPrefix(t *testing.T) {
	points := []planner.Point{traceA, traceB, traceC}
	for _, shape := range [][]planner.Point{points[:2], {traceA, traceB, traceD}} {
		var calls atomic.Int32
		c := startFake(t, &fakeEngine{trace: func(map[string]any) (int, string) {
			calls.Add(1)
			return http.StatusOK, traceAnswer(encodeShape(shape), traceEdge{WayID: 91, EndShapeIndex: len(shape) - 1})
		}})
		edges, err := c.traceShape(t.Context(), encodeShape(points), points, costingCar)
		if calls.Load() != 1 || !errors.Is(err, ErrWaysUnnamed) || len(edges) != 0 {
			t.Fatalf("shape %v: %d calls, edges %v, err %v", shape, calls.Load(), edges, err)
		}
	}
}
