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
