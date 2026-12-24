package planner

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

type routeBatch struct {
	RoutingProvider
	options func(Point, Point) []Route
}

func (b routeBatch) Routes(_ context.Context, from, to Point) ([]Route, error) {
	return b.options(from, to), nil
}

// #68 AC1. The fork can be on a later leg. Even repeated destinations
// must remain where the user entered them.
func TestGeneralRoutesThroughRequiredLocations(t *testing.T) {
	t.Parallel()
	req := Request{Origin: home, Intermediates: []Point{shops, home}, Destination: shops}
	batch := routeBatch{&network{}, func(from, to Point) []Route {
		routes := []Route{{Edges: lineOf(from, to, []int64{1}), Duration: time.Minute}}
		if from == shops {
			routes = append(routes, Route{Edges: lineOf(from, to, []int64{2}), Duration: time.Hour})
		}
		return routes
	}}
	p := plannerOn(t, batch, &tableFake{})
	routes, err := p.GeneralRoutes(t.Context(), req)
	if err != nil || len(routes) < 2 {
		t.Fatalf("got %d general routes, want more than one, err %v", len(routes), err)
	}
	for i, route := range routes {
		if !route.ZoneDataStale || !slices.Equal(route.Locations, []Point{home, shops, home, shops}) || len(route.Legs) != 3 {
			t.Fatalf("route %d lost the snapshot or entered locations: %+v", i, route)
		}
		for j, leg := range route.Legs {
			if leg.Shape[0] != route.Locations[j] || leg.Shape[len(leg.Shape)-1] != route.Locations[j+1] {
				t.Fatalf("route %d leg %d misplaced: %v", i, j, leg.Shape)
			}
		}
	}
	if leg := routes[1].Legs[1]; leg.Duration != time.Hour || leg.Edges[0].WayID != 2 {
		t.Fatalf("wrong alternate leg: %+v", leg)
	}
}

// #68 AC2. One duplicate has a different estimate, another arrives
// through avoidance. A different way along the same shape must survive.
func TestGeneralRoutesUniqueAfterAvoidance(t *testing.T) {
	t.Parallel()
	avoiding := &scripted{answers: [][]int64{{1, 2, 3}}}
	batch := routeBatch{avoiding, func(from, to Point) []Route {
		var routes []Route
		for i, w := range []int64{2, 4, 2, markedWay} {
			routes = append(routes, Route{Edges: lineOf(from, to, []int64{1, w, 3}), Duration: time.Duration(i+1) * time.Minute})
		}
		return routes
	}}
	m := &markingsOn{}
	p, err := New(batch, copyHeld, m, clearAccess{}, endsAnywhere, AvoidUpTo(1))
	if err != nil {
		t.Fatal(err)
	}
	routes, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 2 {
		t.Fatalf("got %d routes for two distinct road paths after avoidance", len(routes))
	}
	for i, w := range []int64{2, 4} {
		leg := routes[i].Legs[0]
		if !slices.Equal(wayIDs(leg.Edges), []int64{1, w, 3}) || leg.Warned || leg.Duration != time.Duration(i+1)*time.Minute {
			t.Fatalf("route %d has wrong roads, time or warning: %+v", i, leg)
		}
	}
	if len(m.checked) != 5 || len(avoiding.asked) != 1 || len(avoiding.asked[0]) != 1 {
		t.Fatalf("checked %d answers, avoidance requests %v", len(m.checked), avoiding.asked)
	}
}

func TestGeneralRoutesProbeWhenProviderGivesOne(t *testing.T) {
	t.Parallel()
	for _, ways := range [][][]int64{{{1, 9, 2}}, {{1, 9, 2}, {1, 8, 2}}} {
		table := &tableFake{barriers: barrierOn(9, 8)}
		n := &network{table: table, connections: ways}
		p := plannerOn(t, n, table, AvoidUpTo(3))
		routes, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
		if err != nil || len(routes) != len(ways) {
			t.Fatalf("connections %v gave %d routes, err %v", ways, len(routes), err)
		}
		for i, r := range routes {
			leg := r.Legs[0]
			if !leg.Warned || len(leg.Marked) != 1 || !slices.Equal(wayIDs(leg.Edges), ways[i]) || leg.Marked[0].OSMID != table.barriers[ways[i][1]][0] {
				t.Fatalf("route %d lost its own warning or roads: %+v", i, leg)
			}
		}
	}
}

func TestGeneralRoutesFailClosed(t *testing.T) {
	t.Parallel()
	req := Request{Origin: home, Destination: shops}
	for _, want := range []error{ErrEndBeyondTolerance, ErrAccessUnchecked, ErrExtractMismatch, context.Canceled} {
		t.Run(want.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			m := &reloadAtCheck{current: AccessLoad{ID: 1, SHA256: testExtract}}
			batch := routeBatch{&network{}, func(from, to Point) []Route {
				second := lineOf(from, to, []int64{2})
				switch want {
				case ErrEndBeyondTolerance:
					second[0].Shape[1] = from
				case ErrAccessUnchecked:
					second[0].WayID = 0
				case ErrExtractMismatch:
					m.publish = []string{testExtract}
				case context.Canceled:
					cancel()
				}
				return []Route{{Edges: lineOf(from, to, []int64{1})}, {Edges: second}}
			}}
			p, err := New(batch, copyHeld, m, clearAccess{}, EndsWithin(1))
			if err != nil {
				t.Fatal(err)
			}
			if got, err := p.GeneralRoutes(ctx, req); !errors.Is(err, want) || len(got) > 0 {
				t.Fatalf("got %d routes and %v, want none and %v", len(got), err, want)
			}
		})
	}
}

// For the identity fixtures the only shared straight path runs east
// along home's latitude. The PostGIS test checks the actual geometry,
// including turns, different splits and reversing along a way.
func (*tableFake) SamePath(_ context.Context, a, b []Point) (bool, error) {
	if a[0].Longitude >= b[len(b)-1].Longitude || b[0].Longitude >= a[len(a)-1].Longitude {
		return false, nil
	}
	for _, path := range [][]Point{a, b} {
		for i, pt := range path {
			if pt.Latitude != home.Latitude || (i > 0 && pt.Longitude < path[i-1].Longitude) {
				return false, nil
			}
		}
	}
	return true, nil
}

// The same road may start or end at a different snap along the same
// straight segment. A duplicate must leave discovery free to find 8.
func TestGeneralRoutesLookPastSnapOnlyChanges(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"start", "end", "both"} {
		t.Run(tc, func(t *testing.T) {
			n := &network{connections: [][]int64{{1, 9, 3}, {1, 8, 3}}}
			a, _ := n.Route(t.Context(), home, shops, nil)
			b, _ := n.Route(t.Context(), home, shops, nil)
			n.asked = nil
			if tc != "end" {
				b.Edges[0].Shape[0].Longitude = 11.000001
			}
			if tc != "start" {
				b.Edges[2].Shape[1].Longitude = 11.099999
			}
			batch := routeBatch{n, func(Point, Point) []Route { return []Route{a, b} }}
			got, err := plannerOn(t, batch, &tableFake{}, EndsWithin(1)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != 2 {
				t.Fatalf("got %d routes, want two: %v", len(got), err)
			}
			if len(n.asked) == 0 || got[0].Legs[0].Edges[1].WayID != 9 || got[1].Legs[0].Edges[1].WayID != 8 {
				t.Fatalf("%d probes, got %v and %v, want distinct drives via 9 and 8", len(n.asked), wayIDs(got[0].Legs[0].Edges), wayIDs(got[1].Legs[0].Edges))
			}
		})
	}
}

func TestGeneralRoutesIgnoreEdgeSplits(t *testing.T) {
	t.Parallel()
	batch := routeBatch{&network{}, func(from, to Point) []Route {
		return []Route{
			{Edges: lineOf(from, to, []int64{7, 8})},
			{Edges: lineOf(from, to, []int64{7, 7, 8, 8})},
			{Edges: lineOf(from, to, []int64{7, 8, 7, 8})},
		}
	}}
	p := plannerOn(t, batch, &tableFake{})
	routes, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
	if err != nil || len(routes) != 2 || len(routes[1].Legs[0].Edges) != 4 || routes[1].Legs[0].Edges[1].WayID != 8 {
		t.Fatalf("got %d routes, want one split-equivalent path and one revisiting a way, err %v", len(routes), err)
	}
}

// A long road without a fork. The provider can cancel on any probe,
// including the last, and still answer no path.
type singleRoad struct {
	edges    []Edge
	probes   int
	cancelAt int
	cancel   context.CancelFunc
}

func (r *singleRoad) Route(_ context.Context, _, _ Point, avoid []Point) (Route, error) {
	if len(avoid) == 0 {
		return Route{Edges: r.edges}, nil
	}
	r.probes++
	if r.probes == r.cancelAt {
		r.cancel()
	}
	return Route{}, ErrNoRoute
}

func TestGeneralRoutesProbeBoundAndCancellation(t *testing.T) {
	t.Parallel()
	req := Request{Origin: home, Destination: shops}
	check := func(size, cancelAt int) {
		t.Helper()
		ways := make([]int64, size)
		for i := range ways {
			ways[i] = int64(i + 1)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		r := &singleRoad{edges: lineOf(home, shops, ways), cancelAt: cancelAt, cancel: cancel}
		p := plannerOn(t, r, &tableFake{})
		got, err := p.GeneralRoutes(ctx, req)
		if cancelAt == 0 {
			if err != nil || len(got) != 1 || r.probes != size {
				t.Fatalf("%d edges: %d probes, %d routes, err %v", size, r.probes, len(got), err)
			}
			t.Logf("%d edges, %d probes, one route", size, r.probes)
		} else if !errors.Is(err, context.Canceled) || len(got) != 0 || r.probes != cancelAt {
			t.Fatalf("cancel on probe %d: %d probes, %d routes, err %v", cancelAt, r.probes, len(got), err)
		}
	}
	check(4096, 0)
	for i := 1; i <= 32; i++ {
		check(32, i)
	}
}

// An admitted run at either entered end is never a discovery exclusion.
func TestGeneralRoutesLeaveRunsAlone(t *testing.T) {
	t.Parallel()
	n := &network{connections: [][]int64{{7, 1, 8}}}
	table := &tableFake{marked: map[int64]bool{7: true, 8: true}, run: admitted(1, 7, 8)}
	p := plannerOn(t, n, table)
	got, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %d routes, err %v", len(got), err)
	}
	if len(n.asked) != 2 || len(n.asked[1]) != 1 || n.at[n.asked[1][0]] != 1 {
		t.Fatalf("probes %v, want only the intervening unmarked road", n.asked)
	}
}

// Both exits use private way 7 and pass gate 50 beyond it. Only the
// exit onto road 1 passes gate 70 on the admitted run (#335 S1).
type twoExits struct{ *tableFake }

func (t twoExits) Crossings(ctx context.Context, edges []Edge) ([]Crossing, error) {
	out, err := t.tableFake.Crossings(ctx, edges)
	if edges[1].WayID == 1 {
		out = append(out, Crossing{Edge: 0, Kind: "barrier", OSMType: "n", OSMID: 70, At: barrierAt(70)})
	}
	return out, err
}

type knownExits struct{ *network }

func (n knownExits) Routes(_ context.Context, from, to Point) ([]Route, error) {
	var out []Route
	for _, ways := range n.connections {
		out = append(out, Route{Edges: lineOf(from, to, ways)})
	}
	return out, nil
}

func TestGeneralRoutesCompareAllWarnedMarkings(t *testing.T) {
	t.Parallel()
	for _, probe := range []bool{false, true} {
		for _, exits := range [][]int64{{1, 2}, {2, 1}} {
			table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: barrierOn(9)}
			n := &network{table: table, connections: [][]int64{{7, exits[0], 9, 3}, {7, exits[1], 9, 3}}}
			var routing RoutingProvider = knownExits{n}
			if probe {
				routing = n
			}
			p, err := New(routing, copyHeld, twoExits{table}, clearAccess{}, endsAnywhere, AvoidUpTo(3))
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != 1 || !got[0].Legs[0].Warned || !slices.Equal(named(got[0].Legs[0]), []string{"way 7 0-1", "barrier 50 2-3"}) {
				t.Errorf("probe=%v order=%v: got %d routes, want only the warning without avoidable gate 70, err %v", probe, exits, len(got), err)
			}
		}
	}
}

// A probe of the public edge can also exclude a private way at either
// end. The second road would pass the endpoint check despite skipping it.
func TestGeneralRoutesCheckProbeExclusionsBeforeRouting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		ways     []int64
		unproven bool
	}{
		{"departure", []int64{7, 1}, false},
		{"arrival", []int64{1, 7}, false},
		{"unknown", []int64{7, 1}, true},
		{"empty", []int64{7, 1}, true},
		{"failure", []int64{7, 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &network{connections: [][]int64{tc.ways, {2}}, spill: map[int64][]int64{1: {7}}}
			var routing RoutingProvider = n
			if tc.name == "unknown" {
				routing = opaque{n}
			} else if tc.unproven {
				routing = &saying{network: n, excluded: func(context.Context, int, [][]int64) ([][]int64, error) {
					if tc.name == "failure" {
						return nil, errors.New("locate failed")
					}
					return [][]int64{nil}, nil
				}}
			}
			table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7)}
			p := plannerOn(t, routing, table)
			got, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != 1 || len(n.asked) != 1 {
				t.Fatalf("got %d routes after %d requests, want the original alone and no unproven probe, err %v", len(got), len(n.asked), err)
			}
		})
	}
}

func TestProbeRetainsDiscoveryDuringAvoidance(t *testing.T) {
	t.Parallel()
	m := &tableFake{barriers: map[int64][]int64{7: {45}}}
	n := &network{table: m, connections: [][]int64{{1, 9, 2}, {1, 7, 2}, {1, 8, 2}}}
	got, err := plannerOn(t, n, m, AvoidUpTo(3)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
	if err != nil || len(got) != 2 || !slices.Equal(wayIDs(got[1].Legs[0].Edges), []int64{1, 8, 2}) || got[1].Legs[0].Warned {
		t.Fatalf("got %d routes, want both clean paths via 9 and 8, err %v, exclusions %v", len(got), err, n.asked)
	}
}

// The ordinary provider maps 9 to both branches. A provider with an
// edge-specific discovery mode can isolate 9 at that same point.
type junctionNetwork struct{ *network }

func (n junctionNetwork) Discovery() RoutingProvider {
	return &network{connections: n.connections, at: n.at}
}

func TestProbeAtJunction(t *testing.T) {
	t.Parallel()
	n := &network{connections: [][]int64{{1, 9, 2}, {1, 8, 2}}, spill: map[int64][]int64{9: {8}}}
	q := Request{Origin: home, Destination: shops}
	p := plannerOn(t, n, &tableFake{})
	got, err := p.GeneralRoutes(t.Context(), q)
	t.Logf("without a narrower probe: %d routes, %v, probes %v", len(got), err, n.asked)
	p = plannerOn(t, junctionNetwork{n}, &tableFake{})
	got, err = p.GeneralRoutes(t.Context(), q)
	if err != nil || len(got) != 2 || got[1].Legs[0].Edges[1].WayID != 8 {
		t.Fatalf("junction gave %d routes, want both branches via 9 and 8, err %v", len(got), err)
	}
}

func TestGeneralRoutesDrivenSegments(t *testing.T) {
	t.Parallel()
	arc := func(y float64) []Edge { return []Edge{{7, []Point{home, {y, 11.05}, shops}}} }
	a := lineOf(home, shops, []int64{1, 2})
	x := a[0].Shape[1]
	split := func(mid Point) []Edge {
		return []Edge{{7, []Point{home, mid}}, {7, []Point{mid, shops}}}
	}
	for _, tc := range []struct {
		name          string
		first, second []Edge
		want          int
	}{
		{"opposite arcs", arc(57.01), arc(56.99), 2},
		{"split bend", split(Point{57.01, 11.05}), lineOf(home, shops, []int64{7}), 2},
		{"different straight splits", split(Point{57, 11.03}), split(Point{57, 11.07}), 1},
		{"point only", a, []Edge{a[0], {7, []Point{x, x}}, a[1]}, 1},
		{"moved junction", a, []Edge{{1, []Point{home, {57, 11.03}}}, {2, []Point{{57, 11.03}, shops}}}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			batch := routeBatch{&network{}, func(Point, Point) []Route { return []Route{{Edges: tc.first}, {Edges: tc.second}} }}
			got, err := plannerOn(t, batch, &tableFake{}).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != tc.want {
				t.Fatalf("%s gave %d routes, want %d, err %v", tc.name, len(got), tc.want, err)
			}
		})
	}
}

// Cancel after the final identity check, once assembly has started.
type assemblyContext struct {
	context.Context
	clearAccess
	loads, checks int
	cancel        context.CancelFunc
}

func (a *assemblyContext) CurrentLoad(ctx context.Context) (AccessLoad, error) {
	a.loads++
	return a.clearAccess.CurrentLoad(ctx)
}

func (a *assemblyContext) Err() error {
	if a.loads == 2 {
		a.checks++
		if a.checks == 8 { // final load, five base legs, then two alternatives
			a.cancel()
		}
	}
	return a.Context.Err()
}

func TestCancelGeneralRouteAssembly(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := &assemblyContext{Context: ctx, cancel: cancel}
	batch := routeBatch{&network{}, func(from, to Point) []Route {
		return []Route{{Edges: lineOf(from, to, []int64{1})}, {Edges: lineOf(from, to, []int64{2})}}
	}}
	p, err := New(batch, copyHeld, a, clearAccess{}, endsAnywhere)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.GeneralRoutes(a, Request{Origin: home, Intermediates: []Point{shops, home, shops, home}, Destination: shops})
	if !errors.Is(err, context.Canceled) || len(got) > 0 {
		t.Fatalf("assembly returned %d routes, want none and cancellation, err %v", len(got), err)
	}
}

// The first lookup of exit 1 fails. The later A-B search discovers
// exit 2 without gate 70. Both visits must use that evidence (#335 S1).
func TestGeneralRoutesShareEvidenceAcrossRepeatedPairs(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: barrierOn(9)}
	n := &network{table: table, connections: [][]int64{{7, 1, 9, 3}, {7, 2, 9, 3}}}
	failed := false
	routing := &saying{network: n, excluded: func(_ context.Context, _ int, ways [][]int64) ([][]int64, error) {
		if !failed && slices.Equal(ways[0], []int64{1}) {
			failed = true
			return nil, errors.New("first exit lookup failed")
		}
		return ways, nil
	}}
	p, err := New(returnViaEntrance{routing}, copyHeld, twoExits{table}, clearAccess{}, endsAnywhere, AvoidUpTo(3))
	if err != nil {
		t.Fatal(err)
	}
	q := Request{Origin: home, Intermediates: []Point{shops, home}, Destination: shops}
	got, err := p.GeneralRoutes(t.Context(), q)
	if err != nil || !failed || len(got) != 1 || len(got[0].Legs) != 3 {
		t.Fatalf("first lookup failed=%v, got %d routes, want one with three legs: %v", failed, len(got), err)
	}
	visits := []Point{home, shops, home, shops}
	for i, leg := range got[0].Legs {
		if leg.Shape[0] != visits[i] || leg.Shape[len(leg.Shape)-1] != visits[i+1] {
			t.Errorf("leg %d lost its direction", i)
		}
		if i != 1 && (!leg.Warned || !slices.Equal(named(leg), []string{"way 7 0-1", "barrier 50 2-3"})) {
			t.Errorf("visit %d carries %v, want only way 7 and gate 50", i, named(leg))
		}
	}
}

// A discovery answer reaches the gate on 8. Ordinary avoidance of
// the gate would also exclude driveway 7, returning an unreachable
// departure on 2. Guard that request before routing (#335 S2).
func TestGeneralRoutesGuardOrdinaryRetry(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: map[int64][]int64{8: {45}}}
	n := &network{table: table, connections: [][]int64{{7, 9, 3}, {7, 8, 3}, {2}}, spill: map[int64][]int64{8: {7}}}
	got, err := plannerOn(t, n, table, AvoidUpTo(3)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
	for _, asked := range n.asked {
		if slices.Contains(asked, barrierAt(45)) {
			t.Errorf("ordinary retry excluded driveway 7 at gate 45: %v", asked)
		}
	}
	if err != nil || len(got) != 1 || !slices.Equal(wayIDs(got[0].Legs[0].Edges), []int64{7, 9, 3}) {
		t.Fatalf("got %d routes, want only the original via 7 and 9: %v", len(got), err)
	}
}

// A probe at the opposite end can move the snap even without a
// reported spill. Check the ways at both ends of the returned leg.
func TestGeneralRoutesKeepEnteredWaysOnProbeAnswers(t *testing.T) {
	t.Parallel()
	for _, ways := range [][]int64{{7, 1}, {1, 7}} {
		table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7)}
		n := &network{table: table, connections: [][]int64{ways, {2}}}
		got, err := plannerOn(t, n, table).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
		if err != nil || len(n.asked) != 2 || len(got) != 1 || !slices.Equal(wayIDs(got[0].Legs[0].Edges), ways) {
			t.Errorf("probe of %v gave %d routes after %d requests, want the original alone: %v", ways, len(got), len(n.asked), err)
		}
	}
}

// The joint avoidance is proven, but the provider cannot establish
// that the separate request for gate 50 leaves driveway 7 open.
func TestGeneralRoutesGuardWarningSearch(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: barrierOn(8, 9)}
	for _, test := range []string{"spill", "unknown"} {
		t.Run(test, func(t *testing.T) {
			n := &network{table: table, connections: [][]int64{{7, 8, 9, 3}, {2, 9, 3}}}
			routing := &saying{network: n, excluded: func(_ context.Context, _ int, ways [][]int64) ([][]int64, error) {
				if len(ways) == 1 && slices.Contains(ways[0], int64(8)) {
					if test == "unknown" {
						return nil, errors.New("cannot establish exclusions")
					}
					ways[0] = append(ways[0], 7)
				}
				return ways, nil
			}}
			got, err := plannerOn(t, routing, table, AvoidUpTo(3)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			var refusal *CrossingError
			if len(got) != 0 || !errors.As(err, &refusal) || len(n.asked) != 2 {
				t.Fatalf("got %d routes after %d requests, want refusal before narrowing after two requests: %v", len(got), len(n.asked), err)
			}
		})
	}
}

func TestGeneralRoutesFinishWarningSearch(t *testing.T) {
	t.Parallel()
	for _, connections := range [][][]int64{
		{{7, 1, 9, 3}, {7, 2, 8, 5, 3}, {7, 2, 9, 4}},
		// The second route must itself be probed to discover the third.
		{{7, 2, 8, 3}, {7, 1, 9, 5, 3}, {7, 2, 9, 3}},
	} {
		for _, native := range []bool{false, true} {
			table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: barrierOn(9, 8)}
			n := &network{table: table, connections: connections}
			var routing RoutingProvider = n
			if native {
				routing = routeBatchWithExclusions{n}
			}
			p, err := New(routing, copyHeld, twoExits{table}, clearAccess{}, endsAnywhere, AvoidUpTo(3))
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != 2 {
				t.Fatalf("native=%v: %d routes, want two: %v", native, len(got), err)
			}
			seen := map[int64]bool{}
			for _, j := range got {
				leg := j.Legs[0]
				if !leg.Warned || len(leg.Marked) != 2 || leg.Marked[0].OSMID != 7 {
					t.Fatalf("native=%v: avoidable marking on %v: %v", native, wayIDs(leg.Edges), named(leg))
				}
				seen[leg.Marked[1].OSMID] = true
			}
			if !seen[50] || !seen[60] {
				t.Fatalf("native=%v: gates %v, want 50 and 60", native, seen)
			}
		}
	}
}

// Return two options. The third is only found by probing a later edge.
type routeBatchWithExclusions struct{ *network }

func (b routeBatchWithExclusions) Routes(ctx context.Context, from, to Point) ([]Route, error) {
	all, err := knownExits(b).Routes(ctx, from, to)
	// Like network.Route, expose the midpoints of returned roads to
	// Excluded. A batch that only returns geometry leaves the fake
	// unable to locate any of these roads for the first retry.
	b.mu.Lock()
	defer b.mu.Unlock()
	b.at = make(map[Point]int64)
	for _, route := range all[:2] {
		for _, edge := range route.Edges {
			b.at[onEdge(edge)] = edge.WayID
		}
	}
	return all[:2], err
}

func TestGeneralRoutesKeepLeastEntrance(t *testing.T) {
	t.Parallel()
	for _, spill := range []bool{true, false} {
		m := &tableFake{marked: map[int64]bool{7: true, 8: true}, run: func(w []Edge) (RunMeasure, error) {
			v := 100.
			if w[len(w)-1].WayID == 7 {
				v = 300
			}
			return RunMeasure{EntrySegment: 1, Marked: v, Least: 100, LeastWays: []int64{8}}, nil
		}}
		n := &network{table: m, connections: [][]int64{{8, 7, 2}, {8, 1, 2}, {4}}}
		if spill {
			n.spill = map[int64][]int64{7: {8}}
		}
		got, err := plannerOn(t, n, m, AvoidUpTo(3)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
		if spill {
			if !errors.Is(err, ErrCrossesMarking) || len(got) != 0 || len(n.asked) != 1 {
				t.Errorf("spill returned %d routes after %d requests: %v", len(got), len(n.asked), err)
			}
		} else if err != nil || len(got) != 1 || !slices.Equal(wayIDs(got[0].Legs[0].Edges), []int64{8, 1, 2}) {
			t.Errorf("expected a single retry via 8: %d routes, %v", len(got), err)
		}
	}
}

func TestGeneralRoutesNativeAndProbeEntrances(t *testing.T) {
	t.Parallel()
	for _, native := range []bool{true, false} {
		for _, tc := range []struct {
			other, node int64
			want        int
		}{{2, 0, 1}, {8, 101, 1}, {8, 100, 2}} {
			m := &tableFake{marked: map[int64]bool{7: true, 8: true}, run: func(w []Edge) (RunMeasure, error) {
				node := int64(100)
				if w[0].WayID == 8 {
					node = tc.node
				}
				return RunMeasure{Entry: node, Marked: 1, Least: 1, LeastWays: []int64{w[0].WayID}}, nil
			}}
			n := &network{table: m, connections: [][]int64{{7, 1}, {tc.other, 3}}}
			var routing RoutingProvider = n
			if native {
				routing = knownExits{n}
			}
			got, err := plannerOn(t, routing, m).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != tc.want || got[0].Legs[0].Edges[0].WayID != 7 {
				t.Errorf("native=%v way=%d node=%d: %d routes, want %d: %v", native, tc.other, tc.node, len(got), tc.want, err)
			}
		}
	}
}

// The reverse leg must end on home's driveway, not start on it.
type returnViaEntrance struct{ *saying }

func (r returnViaEntrance) Route(ctx context.Context, from, to Point, avoid []Point) (Route, error) {
	return viaDriveway{r.network}.Route(ctx, from, to, avoid)
}

func TestGeneralRoutesRejectConflictingAdjacentEntrances(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7)}
	n := &network{table: table, connections: [][]int64{{7, 1}}}
	got, err := plannerOn(t, n, table).GeneralRoutes(t.Context(), Request{Origin: home, Intermediates: []Point{shops}, Destination: home})
	if !errors.Is(err, ErrAccessUnchecked) || len(got) != 0 {
		t.Fatalf("got %d journeys with inconsistent entrances: %v", len(got), err)
	}
}

func TestGeneralRoutesRetainCommonGate(t *testing.T) {
	t.Parallel()
	for _, overlong := range []bool{false, true} {
		for _, native := range []bool{false, true} {
			table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: barrierOn(9, 8)}
			// All roads use gate 50. Excluding it along with gate 60
			// hides the third route which also avoids driveway gate 70.
			n := &network{table: table, connections: [][]int64{{7, 1, 9, 3}, {7, 2, 8, 9, 3}, {7, 2, 9, 3}}}
			if overlong {
				// A refused driveway still has an actionable excess on way 6.
				// The retry must exclude 6 while leaving the common gate open.
				n.connections[1] = []int64{7, 6, 2, 9, 3}
				table.marked[6] = true
				table.barriers = barrierOn(9)
				table.run = func(edges []Edge) (RunMeasure, error) {
					m := RunMeasure{EntrySegment: 1, Marked: 100, Least: 100, LeastWays: []int64{7}}
					if edges[len(edges)-1].WayID == 6 {
						m.Marked = 300
					}
					return m, nil
				}
			}
			var routing RoutingProvider = n
			if native {
				routing = routeBatchWithExclusions{n}
			}
			p, err := New(routing, copyHeld, twoExits{table}, clearAccess{}, endsAnywhere, AvoidUpTo(3))
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(got) != 1 || !got[0].Legs[0].Warned {
				t.Fatalf("overlong=%v native=%v: %d routes, want one warning: %v", overlong, native, len(got), err)
			}
			if marks := named(got[0].Legs[0]); !slices.Equal(marks, []string{"way 7 0-1", "barrier 50 2-3"}) {
				t.Errorf("overlong=%v native=%v: %v, want only way 7 and gate 50", overlong, native, marks)
			}
		}
	}
}

func TestGeneralRoutesCarryBranchExclusions(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"single", "two", "all"} {
		t.Run(mode, func(t *testing.T) {
			m := &tableFake{marked: map[int64]bool{7: true, 6: true}, run: admitted(1, 7), barriers: barrierOn(9)}
			n := &network{table: m, connections: [][]int64{{7, 6, 1, 9}, {7, 6, 4, 5, 10, 9}, {7, 2, 9}}}
			var r RoutingProvider = n
			switch mode {
			case "two":
				r = routeBatchWithExclusions{n}
			case "all":
				r = knownExits{n}
			}
			js, err := plannerOn(t, r, m, AvoidUpTo(3)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
			if err != nil || len(js) != 1 || !js[0].Legs[0].Warned || !slices.Equal(named(js[0].Legs[0]), []string{"way 7 0-1", "barrier 50 2-3"}) {
				t.Fatalf("got %d journeys, error %v, want only driveway 7 and gate 50", len(js), err)
			}
			if mode != "all" {
				first := onEdge(lineOf(home, shops, n.connections[0])[2])
				second := onEdge(lineOf(home, shops, n.connections[1])[2])
				if !slices.ContainsFunc(n.asked, func(points []Point) bool {
					return slices.Contains(points, first) && slices.Contains(points, second)
				}) {
					t.Fatal("neither probe retained the other public exit")
				}
			}
		})
	}
}

func TestGeneralRoutesWithholdUnprovenWarning(t *testing.T) {
	t.Parallel()
	for _, native := range []bool{false, true} {
		m := &tableFake{marked: map[int64]bool{7: true, 6: true}, run: admitted(1, 7), barriers: barrierOn(9)}
		n := &network{table: m, connections: [][]int64{{7, 6, 1, 9}, {7, 6, 4, 5, 10, 9}, {7, 6, 11, 12, 9}, {7, 2, 9}}}
		var r RoutingProvider = n
		if native {
			r = routeBatchWithExclusions{n}
		}
		js, err := plannerOn(t, r, m, AvoidUpTo(1)).GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
		if len(js) != 0 || !errors.Is(err, ErrCrossesMarking) {
			t.Errorf("native=%v got %d journeys, err %v, want no unproven warning", native, len(js), err)
		}
		for _, points := range n.asked {
			if len(points) > 2 {
				t.Errorf("exceeded initial probe plus one retry: %v", points)
			}
		}
	}
}

func TestGeneralRoutesKeepProvenWarningBesideUnresolvedApproach(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		table := &tableFake{marked: map[int64]bool{7: true, 6: true}, run: admitted(1, 7), barriers: barrierOn(9, 8)}
		bad, good := []int64{7, 6, 1, 9}, []int64{7, 2, 8}
		if reverse {
			slices.Reverse(bad)
			slices.Reverse(good)
		}
		n := &network{table: table, connections: [][]int64{bad, good}}
		p := plannerOn(t, routeBatchWithExclusions{n}, table, AvoidUpTo(3))
		got, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
		if err != nil || len(got) != 1 || !got[0].Legs[0].Warned || !slices.Equal(wayIDs(got[0].Legs[0].Edges), good) {
			t.Errorf("reverse=%v got %d journeys, err %v, want only the proven warning via %v", reverse, len(got), err, good)
		}
	}
}

func TestGeneralRoutesNoDiscoveryProofForDrivewayGate(t *testing.T) {
	t.Parallel()
	table := &tableFake{marked: map[int64]bool{7: true}, run: admitted(1, 7), barriers: barrierOn(9)}
	n := &network{table: table, connections: [][]int64{{7, 1, 9, 3}}}
	p, err := New(n, copyHeld, twoExits{table}, clearAccess{}, endsAnywhere, AvoidUpTo(3))
	if err != nil {
		t.Fatal(err)
	}
	js, err := p.GeneralRoutes(t.Context(), Request{Origin: home, Destination: shops})
	if len(js) != 0 || !errors.Is(err, ErrCrossesMarking) {
		t.Fatalf("no detour cannot prove gate 70 unavoidable: %d journeys, err %v", len(js), err)
	}
}
