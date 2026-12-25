package planner

import (
	"errors"
	"slices"
	"testing"
)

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
