package planner

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"
)

// Each route stops on its own road, so only the stop adds time.
func tradeoffRoutes(t *testing.T, costs ...time.Duration) []Alternative {
	t.Helper()

	routes := offerRoutes(t)[:len(costs)]
	for i, cost := range costs {
		at := routes[i].Journey.Legs[0].Shape[1]
		routes[i].Stops = []Stop{{At: at, Zone: int32(i + 1), Time: cost}}
	}

	return routes
}

// Exercise the same assessment and curation as the planner, including the
// fastest road reference, hard ceiling and within-limit capture guarantee.
func assessedOffers(t *testing.T, routes []Alternative, seconds string, value ZoneValue) ([]Alternative, error) {
	t.Helper()
	budget, err := newTimeBudget(testLimit(t, seconds), testMultiplier(t, MaxCeilingMultiplier))
	if err != nil {
		t.Fatal(err)
	}
	assessed, err := budget.assess(t.Context(), routes)
	if err != nil {
		return nil, err
	}
	return offers(t.Context(), assessed, value)
}

// #14 AC1. The cheaper route can come before or after its rival.
func TestOfferDropsBeaten(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Minute, time.Minute+time.Nanosecond)
	cheaper := routes[0]
	cheaper.JourneyTotal = time.Minute
	for _, worth := range []float64{1, 2} {
		value := valuedFrom(t, map[int32]float64{1: worth, 2: 1})
		for range 2 {
			got, err := assessedOffers(t, routes, "3600", value)
			if err != nil || !reflect.DeepEqual(got, []Alternative{cheaper}) {
				t.Fatalf("cheaper worth %v, costlier worth 1: offered %d routes, want only cheaper, err %v", worth, len(got), err)
			}
			slices.Reverse(routes)
		}
	}
}

// #14 AC2. Changing only the user's preferences can turn a tradeoff into
// outright defeat. Even the smallest representable gain counts.
func TestOfferKeepsTradeoff(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Hour, time.Minute)
	want := slices.Clone(routes)
	want[0].JourneyTotal, want[1].JourneyTotal = time.Hour, time.Minute
	gain := valuedFrom(t, map[int32]float64{1: math.Nextafter(1, 2), 2: 1})
	got, err := assessedOffers(t, routes, "3600", gain)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("costlier route worth more: offered %d routes, want both in production order, err %v", len(got), err)
	}

	loss := valuedFrom(t, map[int32]float64{1: 1, 2: 2})
	got, err = assessedOffers(t, routes, "3600", loss)
	if err != nil || !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("preferences reversed: offered %d routes, want only cheaper, err %v", len(got), err)
	}
}

func TestOfferEqualCosts(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Minute, time.Minute, time.Minute)
	value := valuedFrom(t, map[int32]float64{1: 2, 2: 1, 3: 2})
	want := []Alternative{routes[0], routes[2]}
	want[0].JourneyTotal, want[1].JourneyTotal = time.Minute, time.Minute
	got, err := assessedOffers(t, routes, "3600", value)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("equal costs: offered %d routes, want both tied leaders and no lower value, err %v", len(got), err)
	}
}

func TestOfferComparesFullSet(t *testing.T) {
	t.Parallel()

	// Only the last route beats the first. The middle one is cheaper
	// than both but worth less. Counting stops as value would lose the last.
	routes := tradeoffRoutes(t, 3*time.Minute, time.Minute, 2*time.Minute)
	value := valuedFrom(t, map[int32]float64{1: 2, 2: 1, 3: 3})
	want := slices.Clone(routes[1:])
	want[0].JourneyTotal, want[1].JourneyTotal = time.Minute, 2*time.Minute
	got, err := assessedOffers(t, routes, "3600", value)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("last beats first: offered %d routes, want middle and last, err %v", len(got), err)
	}
}

func TestOfferUsesSignedAdditionalTime(t *testing.T) {
	t.Parallel()

	// The stop is on a faster reroute. Its time added is negative,
	// so it beats the unchanged general route even at equal value (RD-084).
	routes := tradeoffRoutes(t, time.Minute, 2*time.Minute)
	routes[0].Stops = nil
	routes[0].Base.Legs[0].Duration = 3 * time.Minute
	routes[1].Base.Legs = slices.Clone(routes[1].Journey.Legs)
	routes[1].Base.Legs[0].Duration = 3 * time.Minute
	routes[1].Journey.Legs[0].Duration = 30 * time.Second
	want := routes[1]
	want.JourneyTotal = -30 * time.Second
	value := valuedFrom(t, map[int32]float64{2: 0})
	got, err := assessedOffers(t, routes, "3600", value)
	if err != nil || !reflect.DeepEqual(got, []Alternative{want}) {
		t.Fatalf("negative additional time: offered %d routes, want only the faster reroute, err %v", len(got), err)
	}
}

func TestOfferRejectsInvalidTradeoff(t *testing.T) {
	t.Parallel()

	failure := errors.New("missing preference")
	good := valuedFrom(t, map[int32]float64{1: 1, 2: 2})
	for _, tc := range []struct {
		name  string
		value ZoneValue
		want  error
	}{
		{"unpriced", good, ErrUnpricedStop},
		{"missing function", nil, nil},
		{"lookup", func(int32) (float64, error) { return 0, failure }, failure},
		{"NaN", valuedFrom(t, map[int32]float64{1: math.NaN(), 2: 1}), ErrInvalidZoneValue},
		{"overflow", valuedFrom(t, map[int32]float64{1: math.MaxFloat64, 2: math.MaxFloat64}), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routes := tradeoffRoutes(t, time.Minute, time.Minute)
			routes[1].Stops = append(routes[1].Stops, routes[0].Stops...)
			routes[0].Stops = nil
			if tc.want == ErrUnpricedStop {
				routes[1].Stops[0].Time = 0
			}

			got, err := assessedOffers(t, routes, "3600", tc.value)
			if got != nil || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("offered %d routes, err %v, want nil offer and error (%v)", len(got), err, tc.want)
			}
		})
	}
}
