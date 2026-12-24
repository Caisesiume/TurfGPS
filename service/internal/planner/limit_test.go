package planner

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"
)

// Use the planner's generated stop times for both sides of the comparison.
func limitTimes() (limit, above time.Duration) {
	r := rand.New(rand.NewPCG(47, 7))
	a, b := someStopTime(r), someStopTime(r)
	return min(a, b), max(a, b)
}

// For fixtures built entirely on fastest roads, #71 AC3 applies.
func onFastestRoad(a Alternative) (time.Duration, error) { return a.AdditionalTime() }

func curateAll([]Alternative, int) (bool, error) { return true, nil }

func TestOfferWithLimitAC1(t *testing.T) {
	t.Parallel()

	limit, longer := limitTimes()
	fit := tradeoffRoutes(t, longer)[0]
	// A faster drive offsets part of the stop. Only the time added fits.
	fit.Base.Legs = slices.Clone(fit.Journey.Legs)
	fit.Base.Legs[0].Duration = longer
	fit.Journey.Legs[0].Duration = limit
	fit.Journey.Legs[0].Warned = true
	mark := Marked{Kind: "way", OSMType: "way", OSMID: fit.Journey.Legs[0].Edges[0].WayID, To: 1}
	fit.Journey.Legs[0].Marked = []Marked{mark}

	got, err := filterWithLimit([]Alternative{fit}, limit, onFastestRoad, curateAll)
	if err != nil || !reflect.DeepEqual(got, []Alternative{fit}) {
		t.Fatalf("capture at the stated limit lost or changed: offered %d, err %v", len(got), err)
	}
	if leg := got[0].Journey.Legs[0]; !leg.Warned || !slices.Equal(leg.Marked, []Marked{mark}) {
		t.Fatal("retained capture lost its crossing warning")
	}
}

func TestOfferWithLimitAC2(t *testing.T) {
	t.Parallel()

	shorter, limit := limitTimes()
	plain := offerRoutes(t)[0]
	fit := tradeoffRoutes(t, shorter)[0]
	eligible := []Alternative{plain, fit}
	got, err := filterWithLimit(eligible, limit, onFastestRoad, func(all []Alternative, i int) (bool, error) {
		return len(all[i].Stops) != 0, nil
	})
	if err != nil || !reflect.DeepEqual(got, eligible) {
		t.Fatalf("stopless survivor displaced the capture: offered %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitAC3(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	eligible := tradeoffRoutes(t, above, limit, above)
	got, err := filterWithLimit(eligible, limit, onFastestRoad, func(_ []Alternative, i int) (bool, error) {
		return i == 1, nil
	})
	if err != nil || !reflect.DeepEqual(got, eligible) {
		t.Fatalf("capture lost between stretch survivors: offered %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitAfterRemovals(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	routes := tradeoffRoutes(t, limit, limit, limit, above)
	beaten, fit, other, stretch := routes[0], routes[1], routes[2], routes[3]
	value := valuedFrom(t, map[int32]float64{1: 1, 2: 2, 3: 2, 4: 3})
	eligible := []Alternative{beaten, fit, fit, other, stretch}
	got, err := filterWithLimit(eligible, limit, onFastestRoad, Beaten(value), RemoveDuplicate, curateAll)
	if err != nil || !reflect.DeepEqual(got, []Alternative{fit}) {
		t.Fatalf("want only the first eligible capture after removals, got %d, err %v", len(got), err)
	}
	got, err = filterWithLimit(eligible, limit, onFastestRoad, Beaten(value), RemoveDuplicate, func(_ []Alternative, i int) (bool, error) {
		return i == 0, nil
	})
	if err != nil || !reflect.DeepEqual(got, []Alternative{other, stretch}) {
		t.Fatalf("another capture survived, want curation unchanged, got %d, err %v", len(got), err)
	}
}

// The slower road has a higher value. Its Turf cost alone looks just
// as cheap or cheaper, but only the fastest road fits the request.
func TestOfferWithLimitDifferentRoads(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	r := rand.New(rand.NewPCG(47, 71))
	shorter := someStopTime(r)
	for shorter >= limit {
		shorter = someStopTime(r)
	}
	dropFast := func(_ []Alternative, i int) (bool, error) { return i == 0, nil }
	value := valuedFrom(t, map[int32]float64{1: 1, 2: 2})

	for _, tc := range []struct {
		name     string
		slowStop time.Duration
		passes   []Removal
	}{
		{"coverage", limit, []Removal{dropFast}},
		{"dominance", shorter, []Removal{Beaten(value), RemoveDuplicate}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routes := tradeoffRoutes(t, limit, tc.slowStop)
			fast, slow := routes[0], routes[1]
			fast.Base.Legs[0].Duration = tc.slowStop
			slow.Base.Legs[0].Duration = above
			whole := func(a Alternative) (time.Duration, error) {
				if sameGeneralRoute(a.Base, slow.Base) {
					return above, nil
				}
				return limit, nil
			}
			got, err := filterWithLimit(routes, limit, whole, tc.passes...)
			if err != nil || !reflect.DeepEqual(got, []Alternative{fast, slow}) {
				t.Fatalf("%s left only the slower road or changed the tradeoff: offered %d, err %v", tc.name, len(got), err)
			}
		})
	}
}

func TestOfferWithLimitLaterFittingDuplicate(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	routes := tradeoffRoutes(t, above, limit)
	stretch, fit := routes[0], routes[1]
	fit.Base = stretch.Base
	fit.Journey = stretch.Journey
	fit.Stops[0].Zone = stretch.Stops[0].Zone
	fit.Stops[0].At = stretch.Stops[0].At
	got, err := filterWithLimit([]Alternative{stretch, fit}, limit, onFastestRoad, RemoveDuplicate)
	if err != nil || !reflect.DeepEqual(got, []Alternative{fit}) {
		t.Fatalf("fitting duplicate was not the sole representative: offered %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitNoEligibleCapture(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	routes := tradeoffRoutes(t, limit, above)
	eligible, err := filterEligible(routes, func(_ []Alternative, i int) (bool, error) {
		return i == 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	eligible = append(eligible, offerRoutes(t)[0])
	got, err := filterWithLimit(eligible, limit, onFastestRoad, nil)
	if err != nil || !reflect.DeepEqual(got, eligible) {
		t.Fatalf("without curation want only eligible routes, got %d, err %v", len(got), err)
	}
	got, err = filterWithLimit(eligible, limit, onFastestRoad, curateAll)
	if err != nil || len(got) != 0 {
		t.Fatalf("no eligible capture fits, want no survivors, got %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitErrors(t *testing.T) {
	t.Parallel()

	limit, _ := limitTimes()
	routes := tradeoffRoutes(t, limit, limit)
	failure := errors.New("curation failed")
	got, err := filterWithLimit(routes, limit, onFastestRoad, func(_ []Alternative, i int) (bool, error) {
		if i == 0 {
			return true, nil
		}
		return false, failure
	})
	if !errors.Is(err, failure) || got != nil {
		t.Fatalf("want curation error and no offer, got %v, %v", err, got)
	}

	whole := func(a Alternative) (time.Duration, error) {
		if sameGeneralRoute(a.Base, routes[1].Base) {
			return limit, failure
		}
		return limit, nil
	}
	got, err = filterWithLimit(routes, limit, whole, curateAll)
	if !errors.Is(err, failure) || got != nil {
		t.Fatalf("want whole cost error and no offer, got %v, %v", err, got)
	}
	if got, err := filterWithLimit(routes, limit, nil); err == nil || got != nil {
		t.Fatalf("missing whole costs returned %v, %v", got, err)
	}

	routes[1].Stops = []Stop{{}}
	got, err = filterWithLimit(routes, limit, func(Alternative) (time.Duration, error) { return limit, nil }, curateAll)
	if !errors.Is(err, ErrUnpricedStop) || got != nil {
		t.Fatalf("want cost error and no offer, got %v, %v", err, got)
	}
}
