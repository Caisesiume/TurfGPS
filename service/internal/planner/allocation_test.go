package planner

import (
	"math"
	"math/big"
	"slices"
	"testing"
	"time"
)

// #46 AC2. Inspect every leg before the first visit can be scored.
func TestAllocationBeforeVisits(t *testing.T) {
	routes := baselineBatch().options(home, shops)
	unit := routes[0].Duration
	durations := slices.Repeat([]time.Duration{unit}, len(routes))
	for _, budget := range []*big.Rat{
		big.NewRat(math.MaxInt64, 1),
		big.NewRat(int64(unit)+1, 2),
	} {
		shares := allocateLegs(new(big.Rat).Set(budget), durations)
		if len(shares) != len(durations) {
			t.Fatalf("got %d shares for %d legs", len(shares), len(durations))
		}
		var sum big.Rat
		before := make([]string, len(shares))
		for i := range shares {
			if shares[i].Sign() <= 0 || shares[i].Cmp(budget) >= 0 {
				t.Fatalf("leg %d has %s of %s before selection", i, &shares[i], budget)
			}
			sum.Add(&sum, &shares[i])
			before[i] = shares[i].RatString()
		}
		if sum.Cmp(budget) != 0 {
			t.Fatalf("allocated %s, want %s", &sum, budget)
		}
		check := func() {
			for i := range shares {
				if shares[i].RatString() != before[i] {
					t.Fatalf("leg %d changed from %s to %s", i, before[i], &shares[i])
				}
			}
		}
		stops := make([]Stop, len(shares))
		legs := make([]int, len(shares))
		for i := range shares {
			stops[i] = Stop{Zone: int32(i + 1), Time: time.Nanosecond}
			legs[i] = i
		}
		value := func(int32) (float64, error) {
			check()
			return 1, nil
		}
		got, err := chooseLegVisits(t.Context(), shares, legs, stops, value)
		check()
		if err != nil || !slices.Equal(got, stops) {
			t.Fatalf("visits %v, want %v, err %v", got, stops, err)
		}
	}
}

func TestChooseLegVisitsRateAndRoadOrder(t *testing.T) {
	unit := baselineBatch().options(home, shops)[0].Duration
	early := Stop{Zone: 4, Time: 2 * unit}
	best := Stop{Zone: 1, Time: unit}
	stops := []Stop{
		{Zone: 3, Time: early.Time + best.Time}, // highest worth, lower rate
		early,
		{Zone: 2, Time: early.Time}, // same rate as early
		{Zone: 5, Time: unit / 2},   // shortest, lower rate
		best,
	}
	worth := map[int32]float64{3: 5, 4: 4, 2: 4, 1: 3, 5: 1}
	value := func(id int32) (float64, error) { return worth[id], nil }
	shares := []big.Rat{*big.NewRat(int64(early.Time+best.Time), 1)}
	got, err := chooseLegVisits(t.Context(), shares, make([]int, len(stops)), stops, value)
	if err != nil || !slices.Equal(got, []Stop{early, best}) {
		t.Fatalf("want earlier tie then best rate, got %v, err %v", got, err)
	}
}
