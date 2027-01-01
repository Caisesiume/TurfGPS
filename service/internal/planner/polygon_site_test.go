package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

type polygonSites struct {
	AccessMarkings
	load   AccessLoad
	member string
}

func (s *polygonSites) ParkingSite(_ context.Context, load AccessLoad, kind string, id int64) (bool, error) {
	if load != s.load || id != 42 {
		return false, ErrAccessUnchecked
	}
	return kind == s.member, nil
}

// Supplied parking can reach uncertain terrain before the final price gate.
// Keep the original identification while the site changes its typed member.
func TestPolygonSiteBeforeAssessment(t *testing.T) {
	for _, kind := range []string{"w", "r"} {
		t.Run(kind, func(t *testing.T) {
			b, checks := chainFixture(t, 1)
			b.selecting = true
			sites := &polygonSites{AccessMarkings: b.planner.markings, load: b.load}
			b.planner.markings = sites
			identify := checks.Identify
			checks.Identify = func(ctx context.Context, z corridor.Zone) (StopFeature, *Point, error) {
				f, at, err := identify(ctx, z)
				f.OSMType = kind
				return f, at, err
			}
			for _, member := range []string{"w", "r", ""} {
				sites.member = member
				for _, uncertain := range []bool{false, true} {
					test := checks
					want := AccessParkAndWalk
					if uncertain {
						test.Walk = singleWalk(uncertainReviewWalk)
						want = AccessUncertain
					}
					if member == kind {
						want = AccessExcluded
					}
					cs, err := b.ClassifyAccess(t.Context(), test)
					if err != nil || len(cs) != 1 {
						t.Fatal(err, len(cs))
					}
					c := cs[0].Candidate()
					_, priced := c.Estimate()
					_, assessed := c.Confidence()
					if c.Class() != want || priced != (want == AccessParkAndWalk) || want == AccessExcluded && assessed {
						t.Errorf("member %q uncertain=%t: class=%v priced=%t assessed=%t, want class %v", member, uncertain, c.Class(), priced, assessed, want)
					}
					for _, use := range []ReviewUse{ReviewReplacement, ReviewReserve} {
						if offer, err := b.CheckReviewAccess(t.Context(), cs[0], use); err != nil || offer != OfferWithheld {
							t.Fatalf("supplied polygon entered review %v: %v %v", use, offer, err)
						}
					}
				}
			}
		})
	}
}
