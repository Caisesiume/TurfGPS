package planner

import (
	"context"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestOnlyProfiledWalksReachRecommendations(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 2)(shops)
	zones := []corridor.Zone{}
	for _, id := range []int32{7, 8, 9} {
		zones = append(zones, corridor.Zone{ID: id, Latitude: target.Latitude, Longitude: target.Longitude})
	}
	p, req := presentationFixture(t, nil, zones, nil)
	p.direct = tol
	p.stopping = testRoadPolicy(t)
	setTestCap(t, p, len(zones))
	req.AdditionalTimeLimit = testLimit(t, "1800")
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk, 8: AccessParkAndWalk, 9: AccessParkAndWalk})
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		switch z.ID {
		case 7:
			// Even a positive summary flag cannot supply a missing sample.
			v.Connection.Profile = append(v.Connection.Profile, WalkSegment{Metres: tol.metres})
		case 8:
			v.Terrain.CompleteProfile = false
			v.Connection.Profile = nil
			v.Connection.ProfileUnavailable = true
		}
		return v, nil
	})
	evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		got, err := b.ClassifyAccess(ctx, checks)
		for _, candidate := range got {
			c := candidate.Candidate()
			if c.zone.ID == 9 {
				continue
			}
			if _, priced := c.Estimate(); priced || c.Class() != AccessUncertain || !c.Uncertainty().IncompleteProfile {
				t.Fatalf("unprofiled walk %d class %v, priced %v", c.zone.ID, c.Class(), priced)
			}
			if _, ok := c.FallbackWalk(); ok != (c.zone.ID == 8) {
				t.Fatal("incorrect fallback")
			}
		}
		return got, err
	}
	seen := 0
	err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(id int32) (float64, error) {
		if id != 9 {
			t.Fatal("valued unprofiled stop")
		}
		return 1, nil
	}, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, a := range offers {
			for _, s := range a.Stops {
				if s.Zone != 9 {
					t.Fatal("unprofiled recommendation")
				}
				seen++
			}
		}
		return nil
	}})
	if err != nil || seen != 1 {
		t.Fatalf("expected one measured flat walk, got %d: %v", seen, err)
	}
}

func TestDurationAloneCannotEstablishProfile(t *testing.T) {
	t.Parallel()
	p, req := presentationFixture(t, nil, nil, nil)
	stop, err := PriceStop(shops, 7, StopComponents{Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second, ParkAndWalk: &WalkComponents{ExitAndLock: time.Second, RoundTrip: time.Minute, UnlockAndEnter: time.Second}}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	offers, err := p.Recommend(t.Context(), req, func(context.Context, Journey) ([]Stop, error) { return []Stop{stop}, nil }, func(int32) (float64, error) { t.Fatal("valued a raw walking duration"); return 0, nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range offers {
		if len(a.Stops) != 0 {
			t.Fatal("unverified walking time survived")
		}
	}
}
