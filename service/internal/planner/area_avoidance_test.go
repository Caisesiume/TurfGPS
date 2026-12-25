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
