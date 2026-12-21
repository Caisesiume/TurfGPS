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
			m := RunMeasure{Marked: 1, Least: 1, LeastWays: []int64{8, 6}}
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
		{"no run", []int64{2}, false, false},
		{"different snap", []int64{6, 2}, true, false},
		{"shift on same way", []int64{7, 2}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes := map[int64]int64{7: 100, 6: 100, 5: 101}
			table := &tableFake{marked: map[int64]bool{4: true, 5: true, 6: true, 7: true}, barriers: barrierOn(8), run: func(run []Edge) (RunMeasure, error) {
				w := run[0].WayID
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
