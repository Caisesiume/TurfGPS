package planner

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

// Plan the same request along different general routes. Each is offered
// without Turf stops, so its checked journey is also its base.
func offerRoutes(t *testing.T) []Alternative {
	t.Helper()

	req := Request{Origin: Point{Longitude: -1}, Destination: Point{Longitude: 1}}
	var routes []Alternative
	for _, lat := range []float64{-0.2, 0.1, 0, -0.1, 0.2} {
		routing := &fakeRouting{shape: func(from, to Point) []Point {
			return []Point{from, {Latitude: lat}, to}
		}}
		j := plannedThrough(t, routing, req)
		routes = append(routes, Alternative{Journey: j, Base: j})
	}

	return routes
}

// #12 AC1. Vary how many survive and leave a gap in the middle.
func TestOfferKeepsEverySurvivor(t *testing.T) {
	t.Parallel()

	routes := offerRoutes(t)
	for end := len(routes); end > 1; end-- {
		produced := routes[:end]
		want := slices.Clone(produced)
		got, err := filterEligible(produced, nil)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("without removals offered %d of %d routes, want all in order, err %v", len(got), end, err)
		}
	}

	want := slices.Concat(routes[:1], routes[2:])
	got, err := filterEligible(routes, func(_ []Alternative, i int) (bool, error) {
		return i == 1, nil
	})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("after removal offered %d routes, want all %d survivors in order, err %v", len(got), len(want), err)
	}
}

// #12 AC2. Let each route in turn be the only one curation leaves.
func TestOfferDoesNotPadASingleSurvivor(t *testing.T) {
	t.Parallel()

	produced := offerRoutes(t)
	for keep, survivor := range slices.Clone(produced) {
		got, err := filterEligible(produced, func(_ []Alternative, i int) (bool, error) {
			return i != keep, nil
		})
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], survivor) {
			t.Fatalf("curation left only route %d, offered %d routes, want that route alone, err %v", keep, len(got), err)
		}
	}
}

func TestOfferCanRemoveEverything(t *testing.T) {
	t.Parallel()

	got, err := filterEligible(offerRoutes(t), func([]Alternative, int) (bool, error) { return true, nil })
	if err != nil || len(got) != 0 {
		t.Fatalf("all removed, offered %d routes, err %v", len(got), err)
	}
}

func TestOfferReturnsNoPartialSetOnCurationError(t *testing.T) {
	t.Parallel()

	failure := errors.New("comparison failed")
	got, err := filterEligible(offerRoutes(t), func(all []Alternative, i int) (bool, error) {
		if i == len(all)-1 {
			return false, failure
		}
		return false, nil
	})
	if !errors.Is(err, failure) || len(got) != 0 {
		t.Fatalf("offered %d routes, err %v, want none and %v", len(got), err, failure)
	}
}
