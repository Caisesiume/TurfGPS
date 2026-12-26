package planner

import (
	"context"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-053. One on-road stop per mandatory leg, with no driving deviation.
func TestPresentRecommendationsJourneySum(t *testing.T) {
	t.Parallel()
	points := []Point{{Latitude: 1}, {Latitude: 2}, {Latitude: 3}, {Latitude: 4}, {Latitude: 5}}
	shapes := [][]Point{points[:3], points[2:]}
	limit := baselineBatch().options(home, shops)[0].Duration
	share := limit / time.Duration(len(shapes))
	routing := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
		if len(avoid) == 0 {
			for _, shape := range shapes {
				if from == shape[0] && to == shape[len(shape)-1] {
					return Route{Edges: edgesOf(shape), Duration: share}, nil
				}
			}
		}
		return Route{}, ErrNoRoute
	})
	for _, tc := range []struct {
		name, multiplier string
		extra            time.Duration
		stretch          bool
	}{
		{"stated shares exceed tighter ceiling together", "0.9", 0, false},
		{"only the sum stretches", MaxCeilingMultiplier, time.Nanosecond, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := corridorPlanner(t, routing)
			p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{{{ID: 1}}, {{ID: 2}}}}
			stops := []Stop{{Zone: 1, At: points[1], Time: share}, {Zone: 2, At: points[3], Time: limit - share + tc.extra}}
			setTestCap(t, p, len(stops))
			req := Request{Origin: points[0], Intermediates: []Point{points[2]}, Destination: points[4], AdditionalTimeLimit: testLimit(t, journeySeconds(limit))}
			if err := WithCeilingMultiplier(testMultiplier(t, tc.multiplier))(p); err != nil {
				t.Fatal(err)
			}
			budget, err := newTimeBudget(req.AdditionalTimeLimit, p.ceiling)
			if err != nil {
				t.Fatal(err)
			}
			total := stops[0].Time + stops[1].Time
			ticks := func(d time.Duration) *big.Rat { return big.NewRat(int64(d), 1) }
			if (total > limit) != tc.stretch || (ticks(total).Cmp(budget.ceiling) <= 0) != tc.stretch {
				t.Fatalf("invalid pair cost %v for limit %v and multiplier %s", total, limit, tc.multiplier)
			}
			value := func(int32) (float64, error) { return 1, nil }
			evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
				road := b.Promotion().Route
				durations, legs, err := budgetLegs(road, stops)
				if err != nil || len(durations) != 2 || !slices.Equal(legs, []int{0, 1}) {
					t.Fatalf("stop legs %v, durations %v: %v", legs, durations, err)
				}
				shares := allocateLegs(budget.stated, durations)
				for i, s := range stops {
					cost := ticks(s.Time)
					if s.Time > limit || cost.Cmp(budget.ceiling) > 0 || (!tc.stretch && cost.Cmp(&shares[i]) > 0) {
						t.Fatalf("leg %d cost %v, stated share %s, ceiling %s", i, s.Time, &shares[i], budget.ceiling)
					}
				}
				// #46 caps the allocation before selection. Also send the intact
				// pair through the offer filter so pruning cannot mask a ceiling bug.
				if !tc.stretch {
					full, err := budget.assess(ctx, []Alternative{{Base: road, Journey: road, Stops: stops}})
					if err != nil {
						return nil, err
					}
					offered, err := offers(ctx, full, value)
					if err != nil {
						return nil, err
					}
					if len(offered) != 0 {
						t.Errorf("offer filter admitted pair costing %v", total)
					}
				}
				return admittedFixture(b, stops), nil
			}
			var shown []PresentedAlternative
			view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error { shown = offers; return nil }}
			if err := p.PresentRecommendations(t.Context(), req, nil, evaluate, value, view); err != nil {
				t.Fatal(err)
			}
			var single, pair bool
			for _, a := range shown {
				var visits []Stop
				var sum time.Duration
				for _, s := range a.Stops {
					visits = append(visits, s.Stop)
					sum += s.Time
				}
				if a.JourneyTotal != sum || a.Stretch != (sum > limit) || ticks(sum).Cmp(budget.ceiling) > 0 {
					t.Errorf("visits cost %v, shown %v, stretch %v, multiplier %s", sum, a.JourneyTotal, a.Stretch, tc.multiplier)
				}
				if len(visits) == 1 && slices.Contains(stops, visits[0]) {
					single = true
				}
				if slices.Equal(visits, stops) {
					pair = true
				}
			}
			if pair != tc.stretch || (!tc.stretch && !single) {
				t.Errorf("single offered %v, pair offered %v, want pair %v", single, pair, tc.stretch)
			}
		})
	}
}
