package planner

import (
	"math"
	"math/big"
	"slices"
	"testing"
	"time"
)

// FR-051 measures the initial allocation, before visits can release time.
func TestProportionalAllocation(t *testing.T) {
	routes := baselineBatch().options(home, shops)
	long, short := routes[0].Duration, routes[1].Duration
	budget := big.NewRat(math.MaxInt64, int64(time.Second))
	for name, durations := range map[string][]time.Duration{
		"unequal":        {long, short},
		"equal":          {short, short},
		"stationary":     {0, long, short},
		"all stationary": {0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			shares := allocateLegs(new(big.Rat).Set(budget), durations)
			if len(shares) != len(durations) {
				t.Fatalf("got %d shares for %d legs", len(shares), len(durations))
			}
			var sum big.Rat
			var rate *big.Rat
			for i, d := range durations {
				if d == 0 {
					if shares[i].Sign() != 0 {
						t.Errorf("stationary leg %d received %s", i, &shares[i])
					}
					continue
				}
				sum.Add(&sum, &shares[i])
				got := new(big.Rat).Quo(&shares[i], big.NewRat(int64(d), 1))
				if rate != nil && got.Cmp(rate) != 0 {
					t.Errorf("leg %d received %s per driving nanosecond, want %s", i, got, rate)
				}
				rate = got
			}
			if rate != nil && sum.Cmp(budget) != 0 {
				t.Errorf("allocated %s, want %s", &sum, budget)
			}
		})
	}
}

// With the journey allowance equal to driving time, each visit just fits
// its own leg. The first visit cannot borrow from a preceding leg.
func TestProportionalVisits(t *testing.T) {
	via := Point{Latitude: 57.05, Longitude: 11.07}
	road := Journey{Locations: []Point{home, via, shops}}
	var stops []Stop
	for i, from := range road.Locations[:len(road.Locations)-1] {
		route := baselineBatch().options(from, road.Locations[i+1])[i]
		shape := route.Edges[0].Shape
		road.Legs = append(road.Legs, Leg{Shape: shape, Edges: route.Edges, Duration: route.Duration})
		stops = append(stops, Stop{Zone: int32(i + 1), At: shape[1], Time: route.Duration})
	}
	budget, err := newTimeBudget(testLimit(t, journeySeconds(road.DrivingTime())), testMultiplier(t, "1"))
	if err != nil {
		t.Fatal(err)
	}
	all := []Alternative{{Base: road, Journey: road, Stops: stops}}
	value := func(int32) (float64, error) { return 1, nil }
	got, err := budget.assessWithFallback(t.Context(), all, nil, make([][]DetourCandidate, len(all)), value)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(all) {
		t.Fatalf("got %d assessments for %d roads", len(got), len(all))
	}
	if selected := got[0].Alternative.Stops; !slices.Equal(selected, stops) {
		t.Fatalf("selected %d of %d visits", len(selected), len(stops))
	}
}
