package planner

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// #46 FR-050. Both early visits fit the journey allowance together,
// but only the short one fits the first leg. The full set exceeds the
// ceiling, and the single-stop fallback (#49) cannot recover the pair.
func TestPresentRecommendationsLegShares(t *testing.T) {
	t.Parallel()
	points := []Point{{Latitude: 1}, {Latitude: 2}, {Latitude: 3}, {Latitude: 4}, {Latitude: 5}, {Latitude: 6}}
	locations := []Point{points[0], points[3], points[5]}
	shapes := [][]Point{points[:4], points[3:]}
	limit := baselineBatch().options(home, shops)[0].Duration
	share := limit / time.Duration(len(shapes))
	short := share / 2
	excessive := share + short/2
	routing := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
		if len(avoid) > 0 {
			return Route{}, ErrNoRoute
		}
		for _, shape := range shapes {
			if from == shape[0] && to == shape[len(shape)-1] {
				return Route{Edges: edgesOf(shape), Duration: share}, nil
			}
		}
		t.Errorf("unexpected leg %v to %v", from, to)
		return Route{}, ErrNoRoute
	})
	req := Request{
		Origin: locations[0], Intermediates: []Point{locations[1]}, Destination: locations[2],
		AdditionalTimeLimit: testLimit(t, journeySeconds(limit)),
	}
	early := Stop{Zone: 1, At: points[1], Time: short}
	extra := Stop{Zone: 2, At: points[2], Time: excessive}
	late := Stop{Zone: 3, At: points[4], Time: short}
	for _, tc := range []struct {
		name  string
		first []corridor.Zone
		stops []Stop
	}{
		{"affordable pair", []corridor.Zone{{ID: 1}}, []Stop{early, late}},
		{"excessive early stop", []corridor.Zone{{ID: 1}, {ID: 2}}, []Stop{early, extra, late}},
		{"early leg spends later allowance", []corridor.Zone{{ID: 1}, {ID: 2}}, []Stop{
			early, {Zone: 2, At: extra.At, Time: share - short + time.Nanosecond},
			{Zone: 3, At: late.At, Time: short - time.Nanosecond},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := corridorPlanner(t, routing)
			p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{tc.first, {{ID: 3}}}}
			setTestCap(t, p, len(tc.stops))
			if err := WithCeilingMultiplier(testMultiplier(t, "1"))(p); err != nil {
				t.Fatal(err)
			}
			evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
				return admittedFixture(b, tc.stops), nil
			}
			var shown []PresentedAlternative
			view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
				shown = offers
				return nil
			}}
			value := func(int32) (float64, error) { return 1, nil }
			if err := p.PresentRecommendations(t.Context(), req, nil, evaluate, value, view); err != nil {
				t.Fatal(err)
			}
			var captures [][]int32
			found := false
			for _, a := range shown {
				for _, road := range []Journey{a.Base, a.Journey} {
					if !slices.Equal(road.Locations, locations) || len(road.Legs) != len(shapes) {
						t.Fatalf("lost mandatory route: %+v", road)
					}
					for i, leg := range road.Legs {
						if !slices.Equal(leg.Shape, shapes[i]) || leg.Duration != share {
							t.Errorf("changed leg %d: %+v", i, leg)
						}
					}
				}
				var ids []int32
				var spent [2]time.Duration
				for _, s := range a.Stops {
					ids = append(ids, s.ZoneIDs()...)
					for i, shape := range shapes {
						if slices.Contains(shape, s.At) {
							spent[i] += s.Time
						}
					}
				}
				if spent[0] > share || spent[1] > share {
					t.Errorf("zones %v spend %v, share per leg %v", ids, spent, share)
				}
				if total := spent[0] + spent[1]; total > limit || a.JourneyTotal != total {
					t.Errorf("zones %v cost %v, shown %v, ceiling %v", ids, total, a.JourneyTotal, limit)
				}
				captures = append(captures, ids)
				if len(a.Stops) == 2 && a.Stops[0].Stop == early && a.Stops[1].Stop == tc.stops[len(tc.stops)-1] && !a.Stretch {
					found = true
				}
			}
			if !found {
				t.Errorf("want affordable pair [1 3], got %v", captures)
			}
		})
	}
}
