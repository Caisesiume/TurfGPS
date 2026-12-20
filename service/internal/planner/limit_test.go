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

	got, err := OfferWithLimit([]Alternative{fit}, limit, curateAll)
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
	got, err := OfferWithLimit(eligible, limit, func(all []Alternative, i int) (bool, error) {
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
	got, err := OfferWithLimit(eligible, limit, func(_ []Alternative, i int) (bool, error) {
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
	survivors, err := Offer([]Alternative{beaten, fit, fit, other, stretch}, Beaten(value))
	if err != nil {
		t.Fatal(err)
	}
	eligible, err := Offer(survivors, RemoveDuplicate)
	if err != nil {
		t.Fatal(err)
	}

	got, err := OfferWithLimit(eligible, limit, curateAll)
	if err != nil || !reflect.DeepEqual(got, []Alternative{fit}) {
		t.Fatalf("want only the first eligible capture after removals, got %d, err %v", len(got), err)
	}
	got, err = OfferWithLimit(eligible, limit, func(_ []Alternative, i int) (bool, error) {
		return i == 0, nil
	})
	if err != nil || !reflect.DeepEqual(got, []Alternative{other, stretch}) {
		t.Fatalf("another capture survived, want curation unchanged, got %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitNoEligibleCapture(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	routes := tradeoffRoutes(t, limit, above)
	eligible, err := Offer(routes, func(_ []Alternative, i int) (bool, error) {
		return i == 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	eligible = append(eligible, offerRoutes(t)[0])
	got, err := OfferWithLimit(eligible, limit, nil)
	if err != nil || !reflect.DeepEqual(got, eligible) {
		t.Fatalf("without curation want only eligible routes, got %d, err %v", len(got), err)
	}
	got, err = OfferWithLimit(eligible, limit, curateAll)
	if err != nil || len(got) != 0 {
		t.Fatalf("no eligible capture fits, want no survivors, got %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitErrors(t *testing.T) {
	t.Parallel()

	limit, _ := limitTimes()
	routes := tradeoffRoutes(t, limit, limit)
	failure := errors.New("curation failed")
	got, err := OfferWithLimit(routes, limit, func(_ []Alternative, i int) (bool, error) {
		if i == 0 {
			return true, nil
		}
		return false, failure
	})
	if !errors.Is(err, failure) || got != nil {
		t.Fatalf("want curation error and no offer, got %v, %v", err, got)
	}

	routes[1].Stops = []Stop{{}}
	got, err = OfferWithLimit(routes, limit, curateAll)
	if !errors.Is(err, ErrUnpricedStop) || got != nil {
		t.Fatalf("want cost error and no offer, got %v, %v", err, got)
	}
}
