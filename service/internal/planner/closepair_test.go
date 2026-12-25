package planner

import (
	"context"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-032 AC2 continues the sync and corridor fixtures through the offer.
// One road contains two distinct captures, plus a third zone so that the
// candidate selector has to run. Only a verified leg can combine visits.
func TestClosePairSurvivesRecommendation(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 3)(shops)
	for _, tc := range []struct {
		name     string
		latitude float64
		linked   bool
	}{
		{"coincident separate", target.Latitude, false},
		{"adjacent separate", math.Nextafter(target.Latitude, 90), false},
		{"adjacent shared", math.Nextafter(target.Latitude, 90), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := corridor.Zone{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}
			b := corridor.Zone{ID: 8, Latitude: tc.latitude, Longitude: target.Longitude}
			other := corridor.Zone{ID: 9, Latitude: shops.Latitude, Longitude: shops.Longitude}
			p, req := presentationFixture(t, nil, []corridor.Zone{a, other, b}, nil)
			p.direct, p.stopping = tol, testRoadPolicy(t)
			setTestCap(t, p, 2)
			req.AdditionalTimeLimit = testLimit(t, strconv.FormatInt(math.MaxInt64/int64(time.Second), 10))
			choose := func(_ context.Context, _ Journey, zones []corridor.Zone, n int) ([]int32, error) {
				if n != 2 || !slices.Contains(zones, a) || !slices.Contains(zones, b) {
					t.Fatalf("selector received %+v", zones)
				}
				return []int32{b.ID, a.ID}, nil
			}
			checks := fixtureChecks(t, map[int32]AccessClass{a.ID: AccessParkAndWalk, b.ID: AccessParkAndWalk})
			between := func(_ context.Context, from, to corridor.Zone) (WalkingLeg, error) {
				if !tc.linked {
					return WalkingLeg{}, nil
				}
				leg := verifiedLink(from, to)
				// Supply an actual routed length independently of the tiny separation.
				leg.Profile[0].Metres = tol.metres
				return leg, nil
			}
			evaluate := WalkingRecommendations(checks, between, testTimings, nil, false)
			var scored, shown []int32
			value := func(id int32) (float64, error) { scored = append(scored, id); return 1, nil }
			view := RecommendationView{CandidateLimitNotice: "Candidate limit reached", Show: func(_ context.Context, offers []PresentedAlternative, notice string) error {
				if notice == "" {
					t.Fatal("the candidate selector never ran")
				}
				for _, offer := range offers {
					if len(offer.Stops) == 0 {
						continue
					}
					if (len(offer.Stops) == 1) != tc.linked {
						t.Fatalf("unexpected stop grouping: %+v", offer.Stops)
					}
					for _, stop := range offer.Stops {
						shown = append(shown, stop.ZoneIDs()...)
					}
				}
				return nil
			}}
			err := p.PresentRecommendations(t.Context(), req, choose, evaluate, value, view)
			slices.Sort(shown)
			want := []int32{a.ID, b.ID}
			if err != nil || !slices.Equal(scored, want) || !slices.Equal(shown, want) {
				t.Fatalf("scored %v, displayed %v, err %v", scored, shown, err)
			}
		})
	}
}
