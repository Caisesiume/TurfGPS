package planner

import (
	"reflect"
	"testing"
	"time"
)

// #13 AC1. The same base can be planned independently with a new time
// estimate. The detours, visit order and repeat visits can differ too.
func TestOfferRemovesDuplicates(t *testing.T) {
	t.Parallel()

	routes := offerRoutes(t)
	first := routes[0]
	first.Stops = []Stop{{Zone: 7, Time: time.Minute}, {Zone: 8, Time: time.Minute}}
	again := offerRoutes(t)[0]
	again.Base.Legs[0].Duration += time.Second
	again.Journey = routes[1].Journey
	again.Stops = []Stop{{Zone: 8, Time: time.Minute}, {Zone: 7, Time: time.Minute}, {Zone: 8, Time: time.Minute}}

	got, err := filterEligible([]Alternative{first, again}, RemoveDuplicate)
	if err != nil || !reflect.DeepEqual(got, []Alternative{first}) {
		t.Fatalf("same base path and captured set offered %d alternatives, want only the first, err %v", len(got), err)
	}
}

func TestOfferKeepsDistinctRoutesAndCaptures(t *testing.T) {
	t.Parallel()

	routes := offerRoutes(t)
	// Same endpoints and way IDs, different shape. Also exercise the
	// converse, a different way along the same shape.
	otherWay := offerRoutes(t)[0]
	otherWay.Base.Legs[0].Edges[0].WayID++
	one := routes[0]
	one.Stops = []Stop{{Zone: 7, Time: time.Minute}}
	other := routes[0]
	other.Stops = []Stop{{Zone: 8, Time: time.Minute}}

	want := []Alternative{routes[0], routes[1], otherWay, one, other}
	got, err := filterEligible(append(want, routes[0], one), RemoveDuplicate)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("offered %d alternatives, want all %d distinct paths and capture sets in order, err %v", len(got), len(want), err)
	}
}

func TestOfferKeepsLaterSurvivingDuplicate(t *testing.T) {
	t.Parallel()

	base := offerRoutes(t)[0]
	costly, cheap := base, base
	costly.Stops = []Stop{{Zone: 7, Time: 2 * time.Minute}}
	cheap.Stops = []Stop{{Zone: 7, Time: time.Minute}}

	// Stand in for #14's decision on equal-value captures.
	survivors, err := filterEligible([]Alternative{costly, cheap, cheap}, func(_ []Alternative, i int) (bool, error) {
		return i == 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := filterEligible(survivors, RemoveDuplicate)
	if err != nil || !reflect.DeepEqual(got, []Alternative{cheap}) {
		t.Fatalf("offered %d alternatives, want the cheaper survivor, err %v", len(got), err)
	}
}
