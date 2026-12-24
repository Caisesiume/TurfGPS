package planner

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// #336. A clean answer inside the end tolerance can still start across
// a wall. Count requests too: an exclusion reaching the run must never
// be sent, even if the provider would return no route.
func TestEntranceSpill(t *testing.T) {
	t.Parallel()
	for _, ways := range [][]int64{{7, 8, 3}, {3, 8, 7}, {6, 7, 8, 3}, {3, 8, 7, 6}} {
		for _, api := range []string{"Plan", "PlanLeg"} {
			table := &tableFake{marked: map[int64]bool{6: true, 7: true}, barriers: map[int64][]int64{8: {45}}, run: admitted(1, 7)}
			n := &network{table: table, connections: [][]int64{ways, {2}}, spill: map[int64][]int64{8: {7}}}
			p := plannerOn(t, n, table, AvoidUpTo(3))
			var got []Leg
			var err error
			if api == "Plan" {
				var j Journey
				j, err = p.Plan(t.Context(), Request{Origin: home, Destination: shops})
				got = j.Legs
			} else {
				var l Leg
				l, err = p.PlanLeg(t.Context(), LegEnd{At: home, EnteredByUser: true}, LegEnd{At: shops, EnteredByUser: true})
				if len(l.Edges) > 0 {
					got = []Leg{l}
				}
			}
			if !errors.Is(err, ErrCrossesMarking) || len(got) != 0 || len(n.asked) != 1 {
				t.Errorf("%s %v returned %v after %d requests (%v), want refusal before gate 45 closes way 7", api, ways, waysOf(got), len(n.asked), err)
			}
		}
	}
}

func TestEntranceOverlong(t *testing.T) {
	t.Parallel()
	for _, spill := range []int64{0, 8, 6} {
		table := &tableFake{marked: map[int64]bool{8: true, 7: true, 6: true}, run: func(run []Edge) (RunMeasure, error) {
			m := RunMeasure{EntrySegment: 1, Marked: 1, Least: 1, LeastWays: []int64{8, 6}}
			if run[len(run)-1].WayID == 7 {
				m.Marked = 2
			}
			return m, nil
		}}
		n := &network{table: table, connections: [][]int64{{8, 7, 2}, {8, 6, 2}, {4}}}
		if spill != 0 {
			n.spill = map[int64][]int64{7: {spill}}
		}
		j, err := plannerOn(t, n, table, AvoidUpTo(2)).Plan(t.Context(), Request{Origin: home, Destination: shops})
		if spill == 0 {
			if err != nil || len(j.Legs) != 1 || !slices.Equal(wayIDs(j.Legs[0].Edges), []int64{8, 6, 2}) {
				t.Errorf("avoiding excess alone gave %v (%v), want least exit", waysOf(j.Legs), err)
			}
		} else if !errors.Is(err, ErrCrossesMarking) || len(j.Legs) != 0 || len(n.asked) != 1 {
			t.Errorf("spill onto least way %d returned %v after %d requests (%v), want refusal before retry", spill, waysOf(j.Legs), len(n.asked), err)
		}
	}
}

// Equal rounded points on one way can identify different levels.
// The run must place each end consistently throughout the search.
func TestEntranceSameWay(t *testing.T) {
	t.Parallel()
	node := RunMeasure{Entry: 100}
	interior := RunMeasure{EntrySegment: 1}
	for _, tc := range []struct {
		name        string
		first, next RunMeasure
		allow       bool
	}{
		{"ambiguous", RunMeasure{}, RunMeasure{}, false},
		{"lost evidence", node, RunMeasure{}, false},
		{"different node", node, RunMeasure{Entry: 101}, false},
		{"different segment", interior, RunMeasure{EntrySegment: 3}, false},
		{"node to interior", node, interior, false},
		{"interior", interior, interior, true},
		{"same node", node, node, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{"adjacent", "retry", "narrow"} {
				t.Run(path, func(t *testing.T) {
					calls := 0
					m := &tableFake{marked: map[int64]bool{6: true}, barriers: barrierOn(8), run: func([]Edge) (RunMeasure, error) {
						calls++
						if calls == 1 {
							return tc.first, nil
						}
						return tc.next, nil
					}}
					req := Request{Origin: home, Destination: shops}
					steps := [][]int64{{6, 8, 3}, {6, 2}}
					switch path {
					case "adjacent":
						req.Origin = gateVia
						req.Intermediates = []Point{home}
						steps = [][]int64{{3, 6}, {6, 2}}
					case "narrow":
						steps = [][]int64{{6, 8, 3}, nil, {6, 2}}
					}
					routing := &stepped{table: m, steps: steps}
					j, err := plannerOn(t, routing, m, AvoidUpTo(3), EndsWithin(1)).Plan(t.Context(), req)
					if tc.allow {
						if err != nil || len(j.Legs) == 0 || !slices.Equal(wayIDs(j.Legs[len(j.Legs)-1].Edges), []int64{6, 2}) {
							t.Errorf("valid placement lost: %v (%v)", waysOf(j.Legs), err)
						}
					} else if err == nil || len(j.Legs) != 0 {
						t.Errorf("inconsistent placement served %v (%v), want no leg", waysOf(j.Legs), err)
					}
				})
			}
		})
	}
}

func TestEntranceAlternative(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		next   []int64
		shift  bool
		accept bool
	}{
		{"same point and measured exit", []int64{6, 2}, false, true},
		{"same point but separate node", []int64{5, 2}, false, false},
		{"unknown node", []int64{4, 2}, false, false},
		{"interior on different way", []int64{12, 2}, false, false},
		{"no run", []int64{2}, false, false},
		{"different snap", []int64{6, 2}, true, false},
		{"shift on same way", []int64{7, 2}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes := map[int64]int64{7: 100, 6: 100, 5: 101}
			table := &tableFake{marked: map[int64]bool{12: true, 4: true, 5: true, 6: true, 7: true}, barriers: barrierOn(8), run: func(run []Edge) (RunMeasure, error) {
				w := run[0].WayID
				if w == 12 {
					return RunMeasure{Marked: 1, Least: 1, LeastWays: []int64{w}, EntrySegment: 1}, nil
				}
				return RunMeasure{Marked: 1, Least: 1, LeastWays: []int64{w}, Entry: nodes[w]}, nil
			}}
			n := &network{table: table, connections: [][]int64{{7, 8, 3}, tc.next}}
			var routing RoutingProvider = n
			if tc.shift {
				routing = &shifted{RoutingProvider: n, from: 2, metres: 0.1}
			}
			j, err := plannerOn(t, routing, table, EndsWithin(1), AvoidUpTo(2)).Plan(t.Context(), Request{Origin: home, Destination: shops})
			if tc.accept {
				if err != nil || len(j.Legs) != 1 || j.Legs[0].Warned || !slices.Equal(wayIDs(j.Legs[0].Edges), tc.next) {
					t.Fatalf("reachable exit gave %v (%v), want %v", waysOf(j.Legs), err, tc.next)
				}
			} else if !errors.Is(err, ErrCrossesMarking) || len(j.Legs) != 0 {
				t.Fatalf("unproven exit returned %v (%v), want refusal", waysOf(j.Legs), err)
			}
		})
	}
}

// Gate 50 can be dropped, gate 60 cannot. Both runs stay open on
// every probe. Only the two entered ends permit the warning.
func TestEntranceWarning(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true, 6: true}, barriers: barrierOn(8, 9), run: admitted(1)}
	for _, entered := range [][2]bool{{true, true}, {false, true}, {true, false}} {
		n := &network{table: table, connections: [][]int64{{7, 8, 9, 6}, {7, 2, 9, 6}}}
		p := plannerOn(t, n, table, AvoidUpTo(3))
		leg, err := p.PlanLeg(t.Context(), LegEnd{At: home, EnteredByUser: entered[0]}, LegEnd{At: shops, EnteredByUser: entered[1]})
		if entered[0] && entered[1] {
			want := []string{"way 7 0-1", "barrier 60 2-3", "way 6 3-4"}
			if err != nil || !leg.Warned || !slices.Equal(named(leg), want) {
				t.Errorf("got %v (%v), want a warning naming %v", named(leg), err, want)
			}
		} else if !errors.Is(err, ErrCrossesMarking) || leg.Warned || len(leg.Edges) != 0 {
			t.Errorf("entered ends %v gave %v (%v), want refusal", entered, wayIDs(leg.Edges), err)
		}
	}
}

// A newly marked run contradicts a previously clear entrance, even at
// the same coordinates. An earlier warning cannot survive that conflict.
func TestEntranceInitiallyUnmarked(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		paths [][]int64
		clear bool
	}{
		{"departure", [][]int64{{1, 8, 3}, {7, 2}}, false},
		{"arrival", [][]int64{{3, 8, 1}, {2, 7}}, false},
		{"previous warning", [][]int64{{1, 8, 3}, {7, 9, 3}}, false},
		{"ordinary drift", [][]int64{{1, 8, 3}, {2}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, drift := range []float64{0, 0.1} {
				table := &tableFake{marked: map[int64]bool{7: true}, barriers: map[int64][]int64{8: {45}, 9: {60}}, run: admitted(1, 7)}
				plan := func() *Planner {
					n := &network{table: table, connections: tc.paths}
					return plannerOn(t, &shifted{RoutingProvider: n, from: 2, metres: drift}, table, EndsWithin(1), AvoidUpTo(3))
				}
				j, err := plan().Plan(t.Context(), Request{Origin: home, Destination: shops})
				l, legErr := plan().PlanLeg(t.Context(), LegEnd{At: home, EnteredByUser: true}, LegEnd{At: shops, EnteredByUser: true})
				if tc.clear {
					if err != nil || legErr != nil || len(j.Legs) != 1 || j.Legs[0].Warned || l.Warned || !slices.Equal(wayIDs(l.Edges), []int64{2}) {
						t.Errorf("public drift %g refused or warned: %v, %v", drift, err, legErr)
					}
				} else if !errors.Is(err, ErrCrossesMarking) || !errors.Is(legErr, ErrCrossesMarking) || len(j.Legs) != 0 || len(l.Edges) != 0 {
					t.Errorf("drift %g gave Plan %v (%v), PlanLeg %v (%v), want refusal", drift, waysOf(j.Legs), err, wayIDs(l.Edges), legErr)
				}
			}
		})
	}
}

func TestEntranceFirstSeenDuringNarrowing(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true}, barriers: barrierOn(8), run: admitted(1, 7)}
	routing := &stepped{table: table, steps: [][]int64{{1, 8, 3}, nil, {7, 2}}}
	j, err := plannerOn(t, routing, table, AvoidUpTo(3)).Plan(t.Context(), Request{Origin: home, Destination: shops})
	if !errors.Is(err, ErrCrossesMarking) || len(j.Legs) != 0 {
		t.Fatalf("got %v (%v), want refusal after conflicting endpoint evidence", waysOf(j.Legs), err)
	}
}

type viaDriveway struct{ *network }

func (v viaDriveway) Route(ctx context.Context, from, to Point, avoid []Point) (Route, error) {
	if to == home {
		return Route{Edges: lineOf(from, to, []int64{3, 7})}, nil
	}
	return v.network.Route(ctx, from, to, avoid)
}

// The first departure misses the driveway. It may prompt a safe retry,
// but must never become the warning if avoidance fails.
func TestEntranceIntermediateRetry(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		spill    map[int64][]int64
		paths    [][]int64
		requests int
	}{
		{"safe retry", nil, [][]int64{{1, 8, 3}, {7, 3}, {2}}, 2},
		{"spill", map[int64][]int64{8: {7}}, [][]int64{{1, 8, 3}, {7, 3}, {2}}, 1},
		{"no route", nil, [][]int64{{1, 8, 3}}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := &tableFake{marked: map[int64]bool{7: true}, barriers: map[int64][]int64{8: {45}, 9: {60}}, run: admitted(1, 7)}
			n := &network{table: table, connections: tc.paths, spill: tc.spill}
			j, err := plannerOn(t, viaDriveway{n}, table, EndsWithin(1), AvoidUpTo(3)).Plan(t.Context(), Request{Origin: gateVia, Intermediates: []Point{home}, Destination: shops})
			if len(n.asked) != tc.requests {
				t.Errorf("got %d departure requests, want %d", len(n.asked), tc.requests)
			}
			if tc.name == "safe retry" {
				if err != nil || len(j.Legs) != 2 || !slices.Equal(wayIDs(j.Legs[1].Edges), []int64{7, 3}) {
					t.Fatalf("got %v (%v), want departure via 7", waysOf(j.Legs), err)
				}
			} else if !errors.Is(err, ErrCrossesMarking) || len(j.Legs) != 0 {
				t.Fatalf("got %v (%v), want refusal at the intermediate", waysOf(j.Legs), err)
			}
		})
	}
}

func TestEntranceAcrossLegs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		steps [][]int64
		want  int
	}{
		{"lost driveway", [][]int64{{3, 7}, {1, 2}}, 2},
		{"earlier unmarked", [][]int64{{3, 1}, {7, 2}}, 2},
		{"earlier warning", [][]int64{{3, 8, 1}, nil, nil, {7, 2}}, 4},
		{"shared driveway", [][]int64{{3, 7}, {7, 2}}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := &tableFake{marked: map[int64]bool{7: true}, barriers: barrierOn(8), run: admitted(1, 7)}
			routing := &stepped{table: table, steps: tc.steps}
			j, err := plannerOn(t, routing, table, EndsWithin(1), AvoidUpTo(3)).Plan(t.Context(), Request{Origin: home, Intermediates: []Point{{Latitude: 57, Longitude: 11.05}}, Destination: shops})
			if tc.name == "shared driveway" {
				if err != nil || len(j.Legs) != 2 {
					t.Fatalf("shared entrance refused: %v", err)
				}
			} else if err == nil || len(j.Legs) != 0 || len(routing.asked) != tc.want {
				t.Fatalf("got %v after %d requests (%v), want refusal at the intermediate", waysOf(j.Legs), len(routing.asked), err)
			}
		})
	}
}

func TestEntranceProof(t *testing.T) {
	t.Parallel()
	for _, test := range []string{"opaque", "failed", "empty", "short", "invalid", "unmeasured", "later retry", "narrowing", "narrowing failure"} {
		t.Run(test, func(t *testing.T) {
			table := &tableFake{marked: map[int64]bool{7: true}, barriers: barrierOn(8, 9), run: admitted(1, 7)}
			n := &network{table: table, connections: [][]int64{{7, 8, 3}, {7, 2}}}
			want := 1
			if test == "later retry" {
				n.connections = [][]int64{{7, 8, 3}, {7, 9, 3}, {2}}
				n.spill = map[int64][]int64{9: {7}}
				want = 2
			}
			if test == "unmeasured" {
				table.run = nil
			}
			if test == "narrowing" || test == "narrowing failure" {
				// Joint avoidance proves no route. The single-gate probe
				// would drop gate 50, but cannot prove the driveway stays open.
				n.connections = [][]int64{{7, 8, 9, 3}, {7, 2, 9, 3}}
				want = 2
			}
			var routing RoutingProvider = &saying{network: n, excluded: func(_ context.Context, _ int, ways [][]int64) ([][]int64, error) {
				if len(ways) == 1 {
					switch test {
					case "failed", "narrowing failure":
						return nil, errors.New("lookup failed")
					case "empty":
						return [][]int64{nil}, nil
					case "short":
						return nil, nil
					case "invalid":
						return [][]int64{{0}}, nil
					case "narrowing":
						ways[0] = append(ways[0], 7)
					}
				}
				return ways, nil
			}}
			if test == "opaque" {
				routing = opaque{n}
			}
			j, err := plannerOn(t, routing, table, AvoidUpTo(3)).Plan(t.Context(), Request{Origin: home, Destination: shops})
			if !errors.Is(err, ErrCrossesMarking) || len(j.Legs) != 0 || len(n.asked) != want {
				t.Fatalf("got %v after %d requests (%v), want refusal after %d", waysOf(j.Legs), len(n.asked), err, want)
			}
		})
	}
}
