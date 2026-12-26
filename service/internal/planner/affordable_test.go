package planner

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-042, SPECIFICATION.md § User time constraints. Reuse an interior
// short duration from baselineBatch as sample input, independent of which
// road carries the stops. The quickest road can be entirely empty.
func TestPresentRecommendationsAffordable(t *testing.T) {
	t.Parallel()
	roads := baselineBatch().options(home, shops)
	limit := roads[0].Duration
	deviation := roads[0].Duration - roads[1].Duration
	promoted := []int32{7, 8}
	zones := []corridor.Zone{{ID: 7}, {ID: 8}, {ID: 9}}
	for _, tc := range []struct {
		name          string
		slow          bool
		first, second time.Duration
		ceiling       string
		uncertain     bool
		wantFit       []int32
	}{
		{name: "expensive stop before exact fit", first: limit + time.Nanosecond, second: limit, wantFit: promoted[1:]},
		{name: "deviation consumes remaining time", slow: true, first: limit, second: limit - deviation + time.Nanosecond},
		{name: "exact fit including deviation", slow: true, first: limit, second: limit - deviation, wantFit: promoted[1:]},
		{name: "preserve fitting visits", first: limit / 2, second: limit - limit/2, wantFit: promoted},
		{name: "stretch cannot mask a fit", first: limit/2 + time.Nanosecond, second: limit/2 + time.Nanosecond, ceiling: MaxCeilingMultiplier, wantFit: promoted},
		{name: "uncertain fit cannot rescue expensive road", first: limit + time.Nanosecond, second: limit, uncertain: true},
		{name: "stated fit exceeds tighter ceiling", first: limit + time.Nanosecond, second: limit, ceiling: "0.9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var slow, fast []corridor.Zone
			if tc.slow {
				slow = zones
			} else {
				fast = zones
			}
			p, req := presentationFixture(t, slow, fast, nil)
			req.AdditionalTimeLimit = testLimit(t, journeySeconds(limit))
			setTestCap(t, p, len(promoted))
			if tc.ceiling != "" {
				if err := WithCeilingMultiplier(testMultiplier(t, tc.ceiling))(p); err != nil {
					t.Fatal(err)
				}
			}
			choose := func(context.Context, Journey, []corridor.Zone, int) ([]int32, error) {
				return slices.Clone(promoted), nil
			}
			evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
				road := b.Promotion()
				if len(road.Zones) == 0 {
					return nil, nil
				}
				if len(road.Zones) != len(promoted) {
					t.Fatal("promotion cap changed")
				}
				candidates := admittedFixture(b, []Stop{
					{Zone: 7, At: shops, Time: tc.first},
					{Zone: 8, At: shops, Time: tc.second, Uncertainty: AccessUncertainty{UnmappedApproach: true}},
				})
				if tc.uncertain {
					candidates[1].candidate.class = AccessUncertain
				}
				return candidates, nil
			}
			value := func(id int32) (float64, error) {
				if !slices.Contains(promoted, id) || tc.wantFit == nil || (id == 7 && tc.first > limit) {
					t.Fatalf("valued ineligible zone %d", id)
				}
				return 1, nil
			}
			shown := false
			view := RecommendationView{
				CandidateLimitNotice: "limited", UnmappedApproachNotice: "approach",
				Show: func(_ context.Context, offers []PresentedAlternative, notice string) error {
					shown = true
					if notice != "limited" {
						t.Errorf("missing promotion disclosure: %q", notice)
					}
					found := false
					for _, a := range offers {
						if len(a.Stops) == 0 {
							continue
						}
						var ids []int32
						for _, s := range a.Stops {
							ids = append(ids, s.Zone)
							if s.Zone == 8 && !slices.Contains(s.AccessNotices, "approach") {
								t.Error("lost approach disclosure")
							}
						}
						if tc.ceiling == MaxCeilingMultiplier {
							// Either visit fits alone. The combined stretch cannot satisfy FR-042.
							if a.Stretch && slices.Equal(ids, promoted) && a.JourneyTotal == tc.first+tc.second {
								continue
							}
							if !a.Stretch && len(ids) == 1 && slices.Contains(promoted, ids[0]) && a.JourneyTotal == tc.first {
								found = true
								continue
							}
							t.Errorf("unexpected stretch-case captures %v, total %v, stretch %v", ids, a.JourneyTotal, a.Stretch)
							continue
						}
						if a.Stretch || a.JourneyTotal != limit || !slices.Equal(ids, tc.wantFit) {
							t.Errorf("unexpected captures %v, total %v, stretch %v", ids, a.JourneyTotal, a.Stretch)
						}
						found = true
					}
					if tc.wantFit != nil && !found {
						t.Errorf("missing within-limit capture %v", tc.wantFit)
					}
					return nil
				},
			}
			if err := p.PresentRecommendations(t.Context(), req, choose, evaluate, value, view); err != nil {
				t.Fatal(err)
			}
			if !shown {
				t.Fatal("search did not reach presentation")
			}
		})
	}
}
