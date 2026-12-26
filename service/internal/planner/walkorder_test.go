package planner

import (
	"context"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// The first trial is already profitable. Until the opposite order is
// checked, none of its savings or combined captures may enter the offer.
func TestSharedWalkBudgetDiscardsPartialWinner(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	candidates, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil {
		t.Fatal(err)
	}
	for _, budget := range []int{0, 2, 3, 4} {
		calls := 0
		groups, err := b.searchWalks(t.Context(), checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
			calls++
			return verifiedLink(a, z), nil
		}, candidates, budget)
		if err != nil {
			t.Fatal(err)
		}
		if budget == 4 {
			if len(groups) != 1 || len(groups[0].zones) != 2 || calls != 2 {
				t.Fatalf("complete search: %v, %d calls", groups, calls)
			}
			continue
		}
		if len(groups) != 2 || calls != budget/2 {
			t.Fatalf("budget %d, groups %v, calls %d", budget, groups, calls)
		}
		for i, g := range groups {
			original := candidates[i].candidate
			if len(g.zones) != 1 || g.zones[0] != original.zone.ID || g.walk != original.walk || g.anchor.candidate.estimate != original.estimate {
				t.Fatal("unproved walk changed a separate stop")
			}
		}
	}
}

func TestSharedWalkBoundsProviderWorkPerRoad(t *testing.T) {
	t.Parallel()
	for _, count := range []int{6, 7} {
		b, checks := chainFixture(t, count)
		for _, missing := range []bool{false, true} {
			seen := map[[2]int32]bool{}
			between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
				key := [2]int32{a.ID, z.ID}
				if seen[key] {
					t.Fatalf("repeated leg %v", key)
				}
				seen[key] = true
				if missing {
					return WalkingLeg{}, nil
				}
				return verifiedLink(a, z), nil
			}
			got, err := WalkingRecommendations(checks, between, testTimings, nil, false)(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			stops, err := b.admittedStops(got)
			if err != nil || len(seen) > walkLinkBudget {
				t.Fatalf("%d legs: %v", len(seen), err)
			}
			if missing && len(seen) != walkLinkBudget {
				t.Fatalf("expected to check %d unavailable links, checked %d", walkLinkBudget, len(seen))
			}
			if count == 6 && !missing {
				if len(stops) != 1 || len(stops[0].ZoneIDs()) != count {
					t.Fatal("did not complete the supported search")
				}
			} else if len(stops) != count {
				t.Fatalf("expected %d independent stops, got %v", count, stops)
			}
		}
	}
}

// A shortcut to the intermediate capture looks good on the first step
// but makes the complete walk longer. Compare costs, not visit order.
func TestSharedWalkCompetingShortcut(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 4)
	d := testDirectTolerance(t).metres
	flat := func(units ...float64) []WalkSegment {
		var segments []WalkSegment
		for _, u := range units {
			segments = append(segments, WalkSegment{Metres: u * d, RiseMetres: new(float64)})
		}
		return segments
	}
	approaches := map[int32][]WalkSegment{1: flat(3), 4: flat(3, 4), 3: flat(3, 3), 2: flat(3, 3, 3)}
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Connection.Profile = approaches[z.ID]
		return v, nil
	})
	links := map[[2]int32][]WalkSegment{
		{1, 4}: flat(4), {4, 3}: flat(2), {3, 2}: flat(3), {1, 3}: flat(3), {4, 2}: flat(2, 3), {1, 2}: flat(3, 3),
	}
	between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		leg := verifiedLink(a, z)
		profile, ok := links[[2]int32{a.ID, z.ID}]
		if !ok {
			profile = slices.Clone(links[[2]int32{z.ID, a.ID}])
			slices.Reverse(profile)
		}
		leg.Profile = profile
		return leg, nil
	}
	evaluate := WalkingRecommendations(checks, between, testTimings, nil, false)
	price := func(ids ...int32) Stop {
		t.Helper()
		road := *b.road
		road.Zones = nil
		for _, id := range ids {
			road.Zones = append(road.Zones, b.road.Zones[id-1])
		}
		base := b
		base.road = &road
		got, err := evaluate(t.Context(), base)
		if err != nil {
			t.Fatal(err)
		}
		stops, err := base.admittedStops(got)
		if err != nil || len(stops) != 1 || len(stops[0].ZoneIDs()) != len(ids) {
			t.Fatalf("expected one walk including %v, got %v, err %v", ids, stops, err)
		}
		return stops[0]
	}
	before := price(1, 2, 4)
	for _, after := range []Stop{price(1, 2, 3, 4), price(4, 3, 2, 1)} {
		if after.walk != before.walk || after.Time-before.Time != takeoverTime(nil, false) {
			t.Errorf("walk %v -> %v, price %v -> %v", before.walk.RoundTrip, after.walk.RoundTrip, before.Time, after.Time)
		}
	}
	// Exercise the offer boundary, including the last tick below the price.
	priceWithCapture := before.Time + takeoverTime(nil, false)
	single := price(1)
	for _, limit := range []time.Duration{priceWithCapture, priceWithCapture - time.Nanosecond} {
		p, req := presentationFixture(t, nil, b.road.Zones, nil)
		setTestCap(t, p, len(b.road.Zones))
		p.direct, p.stopping = testDirectTolerance(t), testRoadPolicy(t)
		req.AdditionalTimeLimit = testLimit(t, big.NewRat(int64(limit), int64(time.Second)).FloatString(9))
		var shown []int32
		err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(id int32) (float64, error) {
			return float64(id), nil
		}, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
			for _, a := range offers {
				for _, stop := range a.Stops {
					if a.Stretch || a.JourneyTotal > limit || (limit < priceWithCapture && a.JourneyTotal != single.Time) {
						t.Fatalf("limit %v: unexpected walk cost %v", limit, a.JourneyTotal)
					}
					shown = append(shown, stop.ZoneIDs()...)
				}
			}
			return nil
		}})
		slices.Sort(shown)
		want := single.ZoneIDs()
		if limit == priceWithCapture {
			want = []int32{1, 2, 3, 4}
		}
		if err != nil || !slices.Equal(shown, want) {
			t.Fatalf("limit %v: got zones %v, want %v, err %v", limit, shown, want, err)
		}
	}
}
