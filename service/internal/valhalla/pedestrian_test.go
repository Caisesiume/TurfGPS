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
	prefix := encodeShape(points[:3])
	fresh := traceAnswer(prefix, traceEdge{WayID: 95, EndShapeIndex: 2})
	suffix := traceAnswer(encodeShape(points[2:]), move, stop)
	divergent := encodeShape(append(slices.Clone(points[:4]), traceA))
	wrongEnd := traceAnswer(divergent, traceEdge{WayID: 95, EndShapeIndex: 1},
		traceEdge{WayID: 93, BeginShapeIndex: 1, EndShapeIndex: 3},
		traceEdge{WayID: 99, BeginShapeIndex: 3, EndShapeIndex: 4})
	for _, tc := range []struct {
		name    string
		replies []string
		want    []int64
	}{
		{"exact", []string{exact}, []int64{91, 92}},
		{"fresh prefix and suffix", []string{wrongEnd, fresh, suffix}, []int64{95, 93, 93}},
		{"conflicting prefix", []string{wrongEnd, traceAnswer(prefix, traceEdge{WayID: 99, EndShapeIndex: 2}), suffix}, nil},
		{"conflicting shared suffix", []string{wrongEnd, fresh, traceAnswer(encodeShape(points[2:]), traceEdge{WayID: 99, EndShapeIndex: 2})}, nil},
		{"stationary prefix edge", []string{wrongEnd, traceAnswer(prefix, traceEdge{WayID: 95, EndShapeIndex: 1}, stop)}, nil},
		{"whole answer to prefix", []string{wrongEnd, exact}, nil},
		{"still divergent", []string{wrongEnd, wrongEnd}, nil},
		{"prefix stationary final pair", []string{wrongEnd, traceAnswer(encodeShape(points[:2]), move)}, nil},
		{"prefix dropped duplicate", []string{wrongEnd, traceAnswer(encodeShape([]planner.Point{traceA, traceB, traceC}), traceEdge{WayID: 91, EndShapeIndex: 2})}, nil},
		{"prefix extra stationary edge", []string{wrongEnd, traceAnswer(prefix, traceEdge{WayID: 94}, traceEdge{WayID: 91, EndShapeIndex: 2})}, nil},
		{"prefix terminal only", []string{wrongEnd, last}, nil},
		{"prefix unnamed", []string{wrongEnd, strings.Replace(fresh, "95", "0", 1)}, nil},
		{"prefix uncovered", []string{wrongEnd, traceAnswer(prefix, move)}, nil},
		{"prefix refused", []string{wrongEnd, ""}, nil},
		{"suffix refused", []string{wrongEnd, fresh, ""}, nil},
		{"suffix reversed", []string{wrongEnd, fresh, traceAnswer(encodeShape([]planner.Point{traceD, traceC, traceB}), move, stop)}, nil},
		{"suffix wrong join", []string{wrongEnd, fresh, traceAnswer(encodeShape([]planner.Point{traceA, traceC, traceD}), move, stop)}, nil},
		{"suffix extra copy", []string{wrongEnd, fresh, traceAnswer(encodeShape(points[1:]), traceEdge{WayID: 93, EndShapeIndex: 3})}, nil},
		{"suffix missing index", []string{wrongEnd, fresh, strings.Replace(suffix, "end_shape_index", "unused", 1)}, nil},
		{"suffix missing last", []string{wrongEnd, fresh, traceAnswer(encodeShape(points[2:4]), move)}, nil},
		{"suffix wrong endpoint", []string{wrongEnd, fresh, traceAnswer(encodeShape([]planner.Point{traceB, traceC, traceA}), move, stop)}, nil},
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
				} else if i == 1 && tc.replies[0] == wrongEnd {
					if req["encoded_polyline"] != prefix {
						t.Errorf("prefix %v", req)
					}
				} else {
					probe := points[3:]
					if i == 2 {
						probe = points[2:]
					}
					checkWalkProbe(t, req, probe)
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

func TestPedestrianRetraceEvidence(t *testing.T) {
	a, b, c, d := traceA, traceB, traceC, traceD
	edge := func(points []planner.Point, id int64) string {
		return traceAnswer(encodeShape(points), traceEdge{WayID: id, EndShapeIndex: len(points) - 1})
	}
	for _, tc := range []struct {
		name   string
		points []planner.Point
		prefix string
		traces int32
		cancel bool
	}{
		{"stationary prefix", []planner.Point{a, a, b, c}, edge([]planner.Point{a, a}, 91), 2, false},
		{"stationary edge before missing last", []planner.Point{a, a, b, c, b, c},
			traceAnswer(encodeShape([]planner.Point{a, a, b}), traceEdge{WayID: 91, EndShapeIndex: 1}, traceEdge{WayID: 92, BeginShapeIndex: 1, EndShapeIndex: 2}), 2, false},
		{"stationary suffix edge", []planner.Point{a, b, b, c}, edge([]planner.Point{a, b}, 92), 3, false},
		{"cancel prefix", []planner.Point{a, b, a, c}, edge([]planner.Point{a, b}, 92), 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			points := tc.points
			divergent := slices.Clone(points)
			divergent[len(points)-1] = d
			var calls atomic.Int32
			client := startFake(t, &fakeEngine{trace: func(map[string]any) (int, string) {
				switch calls.Add(1) {
				case 1:
					return 200, edge(divergent, 92)
				case 2:
					if tc.cancel {
						cancel()
					}
					return 200, tc.prefix
				case 3:
					if len(points) == 6 {
						return 200, edge(points[2:4], 92)
					}
					suffix := points[len(points)-3:]
					if suffix[0] == suffix[1] {
						return 200, traceAnswer(encodeShape(suffix), traceEdge{WayID: 92, EndShapeIndex: 1}, traceEdge{WayID: 92, BeginShapeIndex: 1, EndShapeIndex: 2})
					}
					return 200, edge(suffix, 92)
				case 4:
					return 200, edge(points[3:], 92)
				default:
					return 500, ""
				}
			}})
			edges, err := client.traceShape(ctx, encodeShape(points), points, costingPedestrian)
			want := ErrWaysUnnamed
			if tc.cancel {
				want = context.Canceled
			}
			if !errors.Is(err, want) || len(edges) != 0 || calls.Load() != tc.traces {
				t.Fatalf("%d traces, edges %+v, error %v", calls.Load(), edges, err)
			}
		})
	}
}

func checkWalkProbe(t *testing.T, req map[string]any, probe []planner.Point) {
	t.Helper()
	var want []any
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

// Polyline vertices from the pinned PBF. Simulate the pinned engine divergence,
// inset recovery and exact suffix. This fixture supplies no field evidence.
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
	for _, tc := range []struct {
		name   string
		pair   string
		traces int32
	}{
		{"exact", reply(points[2:4], ids[2:3]), 4},
		{"reversed pair", reply([]planner.Point{points[3], points[2]}, ids[2:3]), 3},
		{"repeated endpoint", reply([]planner.Point{points[2], points[3], points[3]}, ids[2:4]), 4},
		{"repeated endpoint different way", reply([]planner.Point{points[2], points[3], points[3]}, []int64{ids[2], 1179958583}), 3},
		{"stationary pair", reply([]planner.Point{points[2], points[2]}, ids[2:3]), 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := startFake(t, &fakeEngine{respond: func(map[string]any) (int, string) {
				return 200, answer(leg{Shape: encodeShape(points), Maneuvers: []maneuver{{TravelMode: "pedestrian", TravelType: "foot"}}})
			}, trace: func(req map[string]any) (int, string) {
				switch calls.Add(1) {
				case 1:
					return 200, reply(divergent, append(slices.Clone(ids[:4]), 1179958583))
				case 2:
					if req["encoded_polyline"] != encodeShape(points[:4]) {
						return 400, `{"error_code":443}`
					}
					return 200, reply(points[:3], ids[:2])
				case 3:
					checkWalkProbe(t, req, points[2:4])
					return 200, tc.pair
				case 4:
					checkWalkProbe(t, req, points[3:])
					return 200, reply(points[3:], ids[3:])
				default:
					return 500, ""
				}
			}})
			path, err := c.PedestrianPath(t.Context(), north, points[5])
			if calls.Load() != tc.traces {
				t.Fatalf("%d traces, want %d", calls.Load(), tc.traces)
			}
			if tc.traces == 3 {
				if !errors.Is(err, ErrWaysUnnamed) || len(path.Edges) != 0 {
					t.Fatalf("path %+v, error %v", path, err)
				}
				return
			}
			if err != nil || path.RequestedFrom != north || path.RequestedTo != points[5] ||
				!slices.Equal(joined(path.Edges), points) || len(path.Edges) != len(ids) {
				t.Fatalf("%d traces, path %+v, error %v", calls.Load(), path, err)
			}
			for i, edge := range path.Edges {
				if edge.WayID != ids[i] || !slices.Equal(edge.Shape, points[i:i+2]) {
					t.Fatalf("span %d: %+v", i, edge)
				}
			}
		})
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
		if calls.Load() != 1 || !errors.Is(err, ErrWaysUnnamed) || len(edges) != 0 ||
			err.Error() != ErrWaysUnnamed.Error()+": the trace shape differs from the route" {
			t.Fatalf("shape %v: %d calls, edges %v, err %v", shape, calls.Load(), edges, err)
		}
	}
}

// CI job 164815462139, lines 192 and 195. The second refusal occurs
// during the exact prefix probe after a displaced return endpoint.
func TestPedestrianTraceDiagnostics(t *testing.T) {
	out := []planner.Point{
		{Latitude: 57.698277, Longitude: 11.950520},
		{Latitude: 57.698293, Longitude: 11.950627},
		{Latitude: 57.698473, Longitude: 11.950558},
		{Latitude: 57.698467, Longitude: 11.950498},
		{Latitude: 57.698588, Longitude: 11.950449},
		{Latitude: 57.698576, Longitude: 11.950332},
	}
	shift := planner.Point{Latitude: 57.698276, Longitude: 11.950521}
	moved := slices.Clone(out)
	moved[0] = shift
	back := slices.Clone(out)
	slices.Reverse(back)
	displaced := slices.Clone(moved)
	slices.Reverse(displaced)
	duplicate := append(slices.Clone(back[:4]), back[3])
	both := slices.Clone(moved)
	both[5] = out[4]
	reply := func(p []planner.Point) string {
		return traceAnswer(encodeShape(p), traceEdge{WayID: 987654321, EndShapeIndex: len(p) - 1})
	}
	const mismatch = "the trace shape differs from the route"
	for _, tc := range []struct {
		name    string
		route   []planner.Point
		replies []string
		want    string
		failed  []planner.Point
	}{
		{"outbound", out, []string{reply(moved)},
			"first endpoint displaced (first difference 0, requested 6, returned 6): " + mismatch, moved},
		{"return", back, []string{reply(displaced), reply(duplicate)},
			"last endpoint displaced (first difference 5, requested 6, returned 6): walking prefix: " +
				"extra terminal duplicate (first difference 4, requested 4, returned 5): " + mismatch, duplicate},
		{"both endpoints", out, []string{reply(both)},
			"other shape change (first difference 0, requested 6, returned 6): " + mismatch, both},
		{"missing terminal", out, []string{reply(out[:5]), reply(out[:2])},
			"missing terminal (first difference 5, requested 6, returned 5): checking final walking segment: " +
				"other shape change (first difference 0, requested 2, returned 2): " + mismatch, out[:2]},
		{"incomplete", out, []string{traceAnswer(encodeShape(moved), traceEdge{WayID: 1, EndShapeIndex: 4})},
			"the edges end at point 4 of 6, want the shape covered to its last", nil},
		{"malformed prefix", back, []string{reply(displaced), "{}"},
			"last endpoint displaced (first difference 5, requested 6, returned 6): walking prefix: the trace answer carries no shape", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := startFake(t, &fakeEngine{trace: func(req map[string]any) (int, string) {
				i := int(calls.Add(1)) - 1
				if i >= len(tc.replies) {
					return 500, ""
				}
				if i == 1 && tc.route[0] == back[0] && req["encoded_polyline"] != encodeShape(back[:4]) {
					t.Error("wrong return prefix")
				}
				return 200, tc.replies[i]
			}})
			edges, err := c.traceShape(t.Context(), encodeShape(tc.route), tc.route, costingPedestrian)
			var m *traceMismatch
			if edges != nil || int(calls.Load()) != len(tc.replies) || !errors.Is(err, ErrWaysUnnamed) ||
				errors.As(err, &m) != (tc.failed != nil) || m != nil && !slices.Equal(m.shape, tc.failed) ||
				err.Error() != ErrWaysUnnamed.Error()+": "+tc.want {
				t.Fatalf("%d traces, %d edges, error %v", calls.Load(), len(edges), err)
			}
		})
	}
}
