package planner

import (
	"errors"
	"slices"
	"testing"
)

// The provider can snap a retry to a parallel public road five metres
// across a wall. Being inside the ten-metre drift bound does not establish
// an entrance to the original location (#373).
func TestAreaDetourHoldsEnteredEnds(t *testing.T) {
	t.Parallel()
	for _, arrival := range []bool{false, true} {
		routing := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
			ids := []int64{9, 2}
			if len(avoid) > 0 {
				ids[0] = 3
				if arrival {
					to = northBy(5)(to)
				} else {
					from = northBy(5)(from)
				}
			}
			if arrival {
				slices.Reverse(ids)
			}
			return Route{Edges: lineOf(from, to, ids)}, nil
		})
		p := plannerOn(t, routing, &tableFake{areas: map[int64]bool{9: true}}, EndsWithin(10), AvoidUpTo(2))
		req := Request{Origin: home, Destination: shops}
		if arrival {
			req.Origin, req.Destination = req.Destination, req.Origin
		}
		check := func(api string, err error) {
			t.Helper()
			if !errors.Is(err, ErrCrossesMarking) {
				t.Errorf("%s arrival=%v accepted a displaced entrance or failed for another reason: %v", api, arrival, err)
			}
		}
		ctx := t.Context()
		_, err := p.GeneralRoutes(ctx, req)
		check("GeneralRoutes", err)
		_, err = p.Plan(ctx, req)
		check("Plan", err)
		_, err = p.PlanLeg(ctx, LegEnd{At: req.Origin, EnteredByUser: true}, LegEnd{At: req.Destination, EnteredByUser: true})
		check("PlanLeg", err)
	}
}

func TestAreaDiscoveryRechecksEveryRoute(t *testing.T) {
	t.Parallel()
	routing := &scripted{answers: [][]int64{{1, 9, 2}, {1, 3, 7, 2}, {1, 4, 5, 2}}}
	table := &tableFake{areas: map[int64]bool{9: true, 7: true}}
	j, err := plannerOn(t, routing, table, AvoidUpTo(2)).Plan(t.Context(), Request{Origin: home, Destination: shops})
	if err != nil || j.Legs[0].Warned || !slices.Equal(wayIDs(j.Legs[0].Edges), []int64{1, 4, 5, 2}) {
		t.Fatalf("expected checked detour, got %v (%v)", waysOf(j.Legs), err)
	}
	if len(routing.asked) != 3 || len(routing.asked[1]) != 1 || len(routing.asked[2]) != 2 {
		t.Fatalf("exclusions not accumulated: %v", routing.asked)
	}
}

// A gate retry on an earlier leg can have changed the accepted arrival
// before the following leg establishes that this entrance must be held.
func TestAreaDetourChecksEarlierArrival(t *testing.T) {
	t.Parallel()
	mid := Point{Latitude: 57, Longitude: 11.05}
	shifted, end := northBy(5)(mid), northBy(100)(mid)
	req := Request{Origin: home, Intermediates: []Point{mid}, Destination: end}
	for _, arrival := range []Point{shifted, mid} {
		routing := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
			switch {
			case from == home && len(avoid) == 0:
				return Route{Edges: lineOf(home, mid, []int64{8, 1})}, nil
			case from == home:
				return Route{Edges: lineOf(home, arrival, []int64{3})}, nil
			case len(avoid) == 0:
				return Route{Edges: []Edge{{WayID: 9, Shape: []Point{mid, shifted}}, {WayID: 2, Shape: []Point{shifted, end}}}}, nil
			default:
				east := Point{Latitude: mid.Latitude, Longitude: 11.051}
				return Route{Edges: []Edge{{WayID: 4, Shape: []Point{mid, east, northBy(100)(east), end}}}}, nil
			}
		})
		table := &tableFake{areas: map[int64]bool{9: true}, barriers: map[int64][]int64{8: {15}}}
		p := plannerOn(t, routing, table, EndsWithin(10), AvoidUpTo(2))
		j, err := p.Plan(t.Context(), req)
		routes, generalErr := p.GeneralRoutes(t.Context(), req)
		if arrival == mid {
			if err != nil || generalErr != nil || len(j.Legs) != 2 || len(routes) == 0 {
				t.Fatalf("continuous detour refused: %v / %v", err, generalErr)
			}
			moved := Leg{Shape: []Point{shifted, shifted}}
			if j.holdsAreaDetour(0, j.Legs[0], moved) || j.holdsAreaDetour(1, moved, j.Legs[1]) {
				t.Error("a later detour displaced the pinned arrival or departure")
			}
		} else if !errors.Is(err, ErrCrossesMarking) || !errors.Is(generalErr, ErrCrossesMarking) || j.Legs != nil || routes != nil {
			t.Errorf("discontinuous detour: %v / %v, errors %v / %v", waysOf(j.Legs), len(routes), err, generalErr)
		}
	}
}

func TestNewAreaDetourPreservesEarlierVisits(t *testing.T) {
	t.Parallel()
	mid := northBy(50)(home)
	shifted := northBy(5)(mid)
	for _, arrival := range []Point{mid, shifted} {
		j := Journey{Locations: []Point{home, mid, shops}, Legs: []Leg{
			{Shape: []Point{home, arrival}}, {Shape: []Point{mid, shops}},
		}}
		in := Leg{Shape: []Point{mid, shops}, areaFrom: true}
		if j.holdsAreaDetour(1, in, j.Legs[1]) != (arrival == mid) {
			t.Errorf("unexpected splice at arrival %v", arrival)
		}
	}
}

func TestAreaHintCannotProveAWarning(t *testing.T) {
	t.Parallel()
	// Even a matching /locate result only confirms the road, not
	// that excluding this part of it was necessary to avoid the area.
	var avoid avoidance
	avoid.add([]place{{at: home, ways: []int64{9}, transit: feature{kind: "area", id: 777}}})
	if err := noRouteShown(t.Context(), nil, avoid, [][]int64{{9}}); !errors.Is(err, errUnproven) {
		t.Fatalf("area hint established a warning: %v", err)
	}
	table := &tableFake{areas: map[int64]bool{9: true}, barriers: barrierOn(7)}
	routing := &network{table: table, connections: [][]int64{{1, 7, 2}, {1, 9, 2}}}
	j, err := plannerOn(t, routing, table, AvoidUpTo(3)).Plan(t.Context(), Request{Origin: home, Destination: shops})
	if !errors.Is(err, ErrCrossesMarking) || j.Legs != nil {
		t.Fatalf("area exclusion substantiated a warning: %v %v", waysOf(j.Legs), err)
	}
}
