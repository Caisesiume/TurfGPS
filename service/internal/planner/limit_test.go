package planner

import (
	"errors"
	"math/big"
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

// Use the larger generated time as the request's limit. The last affordable
// tick supplies a stretch without baking a margin into the fixture.
func limitWindow(t *testing.T) (below, limit, above time.Duration) {
	t.Helper()
	below, limit = limitTimes()
	budget, err := newTimeBudget(testLimit(t, journeySeconds(limit)), testMultiplier(t, MaxCeilingMultiplier))
	if err != nil {
		t.Fatal(err)
	}
	above = time.Duration(new(big.Int).Quo(budget.ceiling.Num(), budget.ceiling.Denom()).Int64())
	if below >= limit || limit >= above {
		t.Fatalf("need distinct times below, at and above the limit, got %v, %v, %v", below, limit, above)
	}
	return below, limit, above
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

	got, err := assessedOffers(t, []Alternative{fit}, journeySeconds(limit), valuedFrom(t, map[int32]float64{1: 1}))
	fit.JourneyTotal = limit
	if err != nil || len(got) != 1 || got[0].Stretch {
		t.Fatalf("capture at the exact limit must fit: offered %d, err %v", len(got), err)
	}
	got, err = curate(got, []bool{true}, curateAll)
	if err != nil || !reflect.DeepEqual(got, []Alternative{fit}) {
		t.Fatalf("capture at the stated limit lost or changed: offered %d, err %v", len(got), err)
	}
	if leg := got[0].Journey.Legs[0]; !leg.Warned || !slices.Equal(leg.Marked, []Marked{mark}) {
		t.Fatal("retained capture lost its crossing warning")
	}
}

func TestOfferWithLimitAC2(t *testing.T) {
	t.Parallel()

	below, limit := limitTimes()
	plain := offerRoutes(t)[0]
	fit := tradeoffRoutes(t, below)[0]
	// Force the cheaper, stopless route to win the value comparison.
	// It cannot satisfy the within-limit capture guarantee.
	got, err := assessedOffers(t, []Alternative{plain, fit}, journeySeconds(limit), valuedFrom(t, map[int32]float64{1: 0}))
	fit.JourneyTotal = below
	if err != nil || !reflect.DeepEqual(got, []Alternative{plain, fit}) {
		t.Fatalf("stopless survivor displaced the capture: offered %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitAC3(t *testing.T) {
	t.Parallel()

	limit, above := limitTimes()
	eligible := tradeoffRoutes(t, above, limit, above)
	got, err := curate(eligible, []bool{false, true, false}, func(_ []Alternative, i int) (bool, error) {
		return i == 1, nil
	})
	if err != nil || !reflect.DeepEqual(got, eligible) {
		t.Fatalf("capture lost between stretch survivors: offered %d, err %v", len(got), err)
	}
}

// FR-043. The stopless route beats the zero-value capture as in AC2.
// The richer stretch survives too, but neither can replace the only fit.
func TestOfferWithLimitStretchCannotReplaceOnlyFit(t *testing.T) {
	t.Parallel()

	below, limit, above := limitWindow(t)
	plain := offerRoutes(t)[0]
	routes := tradeoffRoutes(t, below, above)
	fit, stretch := routes[0], routes[1]
	value := valuedFrom(t, map[int32]float64{1: 0, 2: 2})
	got, err := assessedOffers(t, []Alternative{plain, fit, stretch}, journeySeconds(limit), value)
	if err != nil {
		t.Fatal(err)
	}

	fit.JourneyTotal = below
	stretch.JourneyTotal, stretch.Stretch, stretch.Gain = above, true, []int32{2}
	for _, want := range []Alternative{plain, fit, stretch} {
		if !slices.ContainsFunc(got, func(a Alternative) bool { return reflect.DeepEqual(a, want) }) {
			t.Fatalf("missing route capturing %v at %v under limit %v, got %d offers", want.Captured(), want.JourneyTotal, limit, len(got))
		}
	}
}

func TestOfferWithLimitAfterRemovals(t *testing.T) {
	t.Parallel()

	_, limit, above := limitWindow(t)
	routes := tradeoffRoutes(t, limit, limit, limit, above)
	beaten, fit, other, stretch := routes[0], routes[1], routes[2], routes[3]
	value := valuedFrom(t, map[int32]float64{1: 1, 2: 2, 3: 2, 4: 3})
	eligible := []Alternative{beaten, fit, fit, other, stretch}
	offered, err := assessedOffers(t, eligible, journeySeconds(limit), value)
	fit.JourneyTotal, other.JourneyTotal = limit, limit
	stretch.JourneyTotal, stretch.Stretch, stretch.Gain = above, true, []int32{4}
	if err != nil || !reflect.DeepEqual(offered, []Alternative{fit, other, stretch}) {
		t.Fatalf("want two fits and one stretch after dominance and duplicate removal, got %d, err %v", len(offered), err)
	}

	fits := []bool{true, true, false}
	got, err := curate(offered, fits, curateAll)
	if err != nil || !reflect.DeepEqual(got, []Alternative{fit}) {
		t.Fatalf("want only the first eligible capture after removals, got %d, err %v", len(got), err)
	}
	dropFirst := func(_ []Alternative, i int) (bool, error) { return i == 0, nil }
	got, err = curate(offered, fits, dropFirst)
	if err != nil || !reflect.DeepEqual(got, []Alternative{other, stretch}) {
		t.Fatalf("another capture survived, want curation unchanged, got %d, err %v", len(got), err)
	}
	got, err = curate(offered, fits, dropFirst, dropFirst)
	if err != nil || !reflect.DeepEqual(got, []Alternative{other, stretch}) {
		t.Fatalf("second pass lost the last fitting capture, got %d, err %v", len(got), err)
	}
}

// A cheaper stop on a slower road can still cost more overall.
func TestOfferWithLimitDifferentRoads(t *testing.T) {
	t.Parallel()

	value := valuedFrom(t, map[int32]float64{1: 1, 2: 2})
	below, limit, above := limitWindow(t)
	for _, slowStop := range []time.Duration{limit, below} {
		routes := tradeoffRoutes(t, limit, slowStop)
		fast, slow := routes[0], routes[1]
		// Match the fast drive to the slower road's stop so the latter's
		// whole additional time lands exactly on the generated stretch.
		fast.Base.Legs[0].Duration = slowStop
		slow.Base.Legs[0].Duration = above
		got, err := assessedOffers(t, routes, journeySeconds(limit), value)
		fast.JourneyTotal = limit
		slow.JourneyTotal, slow.Stretch, slow.Gain = above, true, []int32{2}
		if err != nil || !reflect.DeepEqual(got, []Alternative{fast, slow}) {
			t.Fatalf("stop %v: want fitting fast road and higher-value stretch, got %d, err %v", slowStop, len(got), err)
		}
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
	got, err := curate([]Alternative{stretch, fit}, []bool{false, true}, RemoveDuplicate)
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
	got, err := curate(eligible, []bool{false, false}, nil)
	if err != nil || !reflect.DeepEqual(got, eligible) {
		t.Fatalf("without curation want only eligible routes, got %d, err %v", len(got), err)
	}
	got, err = curate(eligible, []bool{false, false}, curateAll)
	if err != nil || len(got) != 0 {
		t.Fatalf("no eligible capture fits, want no survivors, got %d, err %v", len(got), err)
	}
}

func TestOfferWithLimitErrors(t *testing.T) {
	t.Parallel()

	limit, _ := limitTimes()
	routes := tradeoffRoutes(t, limit, limit)
	failure := errors.New("curation failed")
	got, err := curate(routes, []bool{true, true}, func(_ []Alternative, i int) (bool, error) {
		if i == 0 {
			return true, nil
		}
		return false, failure
	})
	if !errors.Is(err, failure) || got != nil {
		t.Fatalf("want curation error and no offer, got %v, %v", err, got)
	}

	// Real whole-cost assessment must reject a later broken route without
	// releasing the first one, even if the scorer could price its zones.
	routes[1].Stops[0].Time = 0
	got, err = assessedOffers(t, routes, journeySeconds(limit), valuedFrom(t, map[int32]float64{1: 1, 2: 2}))
	if !errors.Is(err, ErrUnpricedStop) || got != nil {
		t.Fatalf("want cost error and no offer, got %v, %v", err, got)
	}
}
