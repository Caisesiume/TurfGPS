package planner

import (
	"math"
	"slices"
	"testing"
	"time"
)

// FR-052. Equal driving times give equal initial shares. A zero cost
// denotes a leg without candidates. Keep a selected visit in every case
// so the independent single-stop fallback cannot mask the result.
func TestForwardRemainder(t *testing.T) {
	unit := baselineBatch().options(home, shops)[0].Duration
	short := unit / 2
	draw := unit + (unit - short)
	large := time.Duration(math.MaxInt64 / 4)
	for _, tc := range []struct {
		name  string
		limit time.Duration
		costs []time.Duration
		want  []int32
	}{
		{"partial return exactly spent", 2 * unit, []time.Duration{short, draw}, []int32{1, 2}},
		{"one tick beyond return", 3 * unit, []time.Duration{short, draw + 1, 0}, []int32{1}},
		{"fully spent predecessor", 2 * unit, []time.Duration{unit, unit + 1}, []int32{1}},
		{"cannot spend return twice", 4 * unit, []time.Duration{short, draw, unit + 1, 0}, []int32{1, 2}},
		{"empty leg passes on prior return", 3 * unit, []time.Duration{short, 0, draw + unit}, []int32{1, 3}},
		{"last leg cannot fund earlier visit", 3 * unit, []time.Duration{unit, unit + 1, short}, []int32{1, 3}},
		// Each share includes two thirds of a nanosecond. The second visit
		// needs the first fraction, and the third needs the remaining third.
		{"fractional shares", 3*unit + 2, []time.Duration{unit, unit + 1, unit + 1}, []int32{1, 2, 3}},
		{"large exact fit", 3*large + 2, []time.Duration{large, large + 1, large + 1}, []int32{1, 2, 3}},
		{"large fractional shortfall", 3*large + 1, []time.Duration{large, large + 1, large}, []int32{1, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			road := Journey{Locations: []Point{{Latitude: 1}}}
			var stops []Stop
			for i, cost := range tc.costs {
				from := road.Locations[i]
				mid := Point{Latitude: from.Latitude + 1}
				to := Point{Latitude: mid.Latitude + 1}
				shape := []Point{from, mid, to}
				road.Locations = append(road.Locations, to)
				road.Legs = append(road.Legs, Leg{Shape: shape, Edges: edgesOf(shape), Duration: unit})
				if cost > 0 {
					stops = append(stops, Stop{Zone: int32(i + 1), At: mid, Time: cost})
				}
			}
			budget, err := newTimeBudget(testLimit(t, journeySeconds(tc.limit)), testMultiplier(t, "1"))
			if err != nil {
				t.Fatal(err)
			}
			scored := map[int32]bool{}
			value := func(id int32) (float64, error) {
				if scored[id] {
					t.Fatalf("zone %d scored again", id)
				}
				scored[id] = true
				return 1, nil
			}
			all := []Alternative{{Base: road, Journey: road, Stops: stops}}
			got, err := budget.assessWithFallback(t.Context(), all, nil, [][]DetourCandidate{nil}, value)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || !got[0].WithinLimit || !got[0].WithinCeiling {
				t.Fatalf("expected one affordable assessment, got %d", len(got))
			}
			var selected []int32
			for _, s := range got[0].Alternative.Stops {
				selected = append(selected, s.Zone)
			}
			if !slices.Equal(selected, tc.want) {
				t.Fatalf("selected zones %v, want %v", selected, tc.want)
			}
		})
	}
}
