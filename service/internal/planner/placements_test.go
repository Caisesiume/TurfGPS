package planner

import (
	"errors"
	"slices"
	"testing"
)

func placement(after int, at Point) PlacedStop {
	return PlacedStop{After: after, At: at, AccessConfirmedAt: &at}
}

func TestPlacementAndMandatoryVisitsKeepSeparateRoles(t *testing.T) {
	t.Parallel()
	end := northBy(50)(shops)
	req := Request{Origin: home, Intermediates: []Point{shops, home}, Destination: end, PlacedStops: []PlacedStop{placement(2, shops)}}
	p := plannerOn(t, routeBatch{&network{}, func(from, to Point) []Route {
		return []Route{{Edges: lineOf(from, to, []int64{1})}, {Edges: lineOf(from, to, []int64{2})}}
	}}, &tableFake{})
	journeys, err := p.GeneralRoutes(t.Context(), req)
	if err != nil || len(journeys) < 2 {
		t.Fatalf("want alternatives: %v", err)
	}
	for _, j := range journeys {
		if !slices.Equal(j.Locations, []Point{home, shops, home, shops, end}) || j.LocationEnd(1).UserStop || !j.LocationEnd(3).UserStop || !j.LocationEnd(3).EnteredByUser {
			t.Fatalf("wrong visits: %+v", j)
		}
		copy := selectionCopy(j)
		copy.placed[3] = false
		if err := requireEnteredWaypoints(req, []Journey{copy}); !errors.Is(err, ErrWaypointsNotPreserved) {
			t.Fatal("lost placement was accepted")
		}
		if !j.LocationEnd(3).UserStop || j.same(copy) || sameGeneralRoute(j, copy) || (Alternative{Base: j, Journey: copy}).corresponds() == nil {
			t.Fatal("visit identity lost or shared with selection")
		}
	}
}

func TestPlacementCannotTransferToAnOffer(t *testing.T) {
	t.Parallel()
	at := northBy(50)(shops)
	req := Request{Origin: home, Destination: shops, PlacedStops: []PlacedStop{placement(0, at)}}
	// Until #275 there is one representation of all three offers, whether
	// accepted or not. Tell the planner each one directly as #277 specifies.
	for _, offer := range []string{"recommendation", "replacement", "reserve"} {
		t.Run(offer, func(t *testing.T) {
			offered := LegEnd{At: at}
			routing := &scripted{answers: [][]int64{{1, 8}, {8, 2}, {1, 8}}}
			table := &tableFake{marked: map[int64]bool{8: true}, run: admitted(1, 8)}
			p := plannerOn(t, routing, table)
			j, err := p.Plan(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			if j.LocationEnd(1) != (LegEnd{At: at, EnteredByUser: true, UserStop: true}) || len(table.runs) != 2 || j.Legs[0].Warned || j.Legs[1].Warned {
				t.Fatalf("expected admitted run on each side: %+v", j)
			}
			leg, err := p.PlanLeg(t.Context(), j.LocationEnd(0), offered)
			if !errors.Is(err, ErrCrossesMarking) || leg.Shape != nil || len(table.runs) != 2 {
				t.Fatalf("offered position inherited driver access: %v %v", leg, err)
			}
		})
	}
}

func TestPlacementGapCannotHideInSharedChoices(t *testing.T) {
	t.Parallel()
	end := northBy(50)(shops)
	req := Request{Origin: home, Intermediates: []Point{shops, home}, Destination: end, PlacedStops: []PlacedStop{placement(2, shops)}}
	visits := 0
	routing := routeBatch{&network{}, func(from, to Point) []Route {
		if from == home && to == shops {
			visits++
			if visits == 1 {
				to = northBy(1)(to)
			}
		}
		return []Route{{Edges: lineOf(from, to, []int64{1})}}
	}}
	p, err := New(routing, copyHeld, &gapTable{blocked: shops}, clearAccess{}, EndsWithin(5))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.GeneralRoutes(t.Context(), req); !errors.Is(err, ErrCrossesMarking) || got != nil {
		t.Fatalf("reused a blocked snap: %v %v", got, err)
	}
}

func TestPlacementDoesNotReplaceRequiredDestination(t *testing.T) {
	t.Parallel()
	p := plannerOn(t, &scripted{}, &tableFake{})
	req := Request{Origin: home, Destination: home, PlacedStops: []PlacedStop{placement(0, shops)}}
	if _, err := p.Plan(t.Context(), req); !errors.Is(err, ErrReturnToOrigin) {
		t.Fatal(err)
	}
	req.Destination = shops
	req.Intermediates = []Point{northBy(10)(home)}
	req.PlacedStops = []PlacedStop{placement(1, home), placement(0, shops)}
	if _, err := p.Plan(t.Context(), req); !errors.Is(err, ErrPlacement) {
		t.Fatal(err)
	}
}
