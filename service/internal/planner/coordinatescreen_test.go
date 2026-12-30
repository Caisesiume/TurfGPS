package planner

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func measuredCoordinate(s GroundSite, metres float64) CoordinateMeasurement {
	return CoordinateMeasurement{"copy", s.ZoneID, s.Target, metres, "survey"}
}

func reviewedCoordinate(s CoordinateScreen) CoordinateReview {
	return CoordinateReview{s, "review"}
}

func TestCoordinateScreenDirect(t *testing.T) {
	b, checks := directSiteFixture(t)
	original := reviewCandidate(t, b, checks).Candidate()
	pos, ok := original.Position()
	if !ok || original.Class() != AccessDirectRoad {
		t.Fatal("missing supported direct stop")
	}
	z := original.Zone()
	target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
	gap := b.road.direct.metres - endDistance(pos.At, target)
	for _, tc := range []struct {
		name     string
		metres   float64
		screened bool
	}{
		{"inside", gap, false}, {"crosses", math.Nextafter(gap, math.Inf(1)), true}, {"absent", 0, false}, {"negative", -1, false}, {"infinite", math.Inf(1), false}, {"nan", math.NaN(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			measured := false
			ordered := checks.WithCoordinateScreen("copy", func(s GroundSite) CoordinateMeasurement {
				measured = true
				return measuredCoordinate(s, tc.metres)
			}, func(s CoordinateScreen) CoordinateReview {
				called = true
				if s.Vertex != original.routeIndex || s.Site != (GroundSite{b.load, pos, z.ID, target}) || s.DirectMetres != b.road.direct.metres {
					t.Fatalf("wrong visit %+v", s)
				}
				return reviewedCoordinate(s)
			})
			ordered.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
				if !measured || tc.screened {
					t.Fatal("priced before screening or despite borderline measurement")
				}
				return checks.BasePrice(ctx, z, pos, road, class)
			}
			got := reviewCandidate(t, b, ordered).Candidate()
			_, priced := got.Estimate()
			if got.Uncertainty().CoordinateBorderline != tc.screened || called != tc.screened || got.reserveTraversalOK() != tc.screened || priced == tc.screened {
				t.Fatalf("review=%v class=%v priced=%v traversal=%v", called, got.Class(), priced, got.reserveTraversalOK())
			}
		})
	}
}

func TestCoordinateScreenWalkOrdering(t *testing.T) {
	for _, tc := range []struct {
		name    string
		proofs  []bool
		want    AccessClass
		reviews int
	}{
		{"verified first", []bool{true, false}, AccessUncertain, 1},
		{"verified last", []bool{false, true}, AccessUncertain, 1},
		{"missing proof", []bool{false}, AccessUncertain, 0},
		{"over maximum", []bool{true}, AccessExcluded, 0},
		{"no measurement", []bool{false}, AccessParkAndWalk, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := discoveryFixture(t, 1)
			if tc.want == AccessExcluded {
				b.road.maximumWalk, _ = NewWalkingLimit(1)
			}
			checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
				var paths []AccessValidation
				for _, proof := range tc.proofs {
					v := supportedAccess(z, pos, AccessParkAndWalk)
					if proof {
						v.checkedWalk = &GroundSite{b.load, pos, z.ID, v.Connection.To}
					}
					paths = append(paths, v)
				}
				return paths, nil
			}
			reviews := 0
			checks = checks.WithCoordinateScreen("copy", func(s GroundSite) CoordinateMeasurement {
				if tc.want == AccessParkAndWalk {
					return CoordinateMeasurement{}
				}
				return measuredCoordinate(s, endDistance(s.Stop.At, s.Target)-b.road.direct.metres)
			}, func(s CoordinateScreen) CoordinateReview {
				reviews++
				return reviewedCoordinate(s)
			})
			if tc.want != AccessParkAndWalk {
				checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
					t.Fatal("priced borderline or excluded walk")
					return Stop{}, nil
				}
			}
			c := reviewCandidate(t, b, checks).Candidate()
			_, priced := c.Estimate()
			if c.Class() != tc.want || priced != (tc.want == AccessParkAndWalk) || c.Uncertainty().CoordinateBorderline != (tc.want == AccessUncertain) || reviews != tc.reviews || c.reserveTraversalOK() != (tc.reviews > 0) {
				t.Fatalf("class=%v priced=%v uncertainty=%+v reviews=%d reserve=%v", c.Class(), priced, c.Uncertainty(), reviews, c.reserveTraversalOK())
			}
		})
	}
}

func TestCoordinateScreenRequiresExactReview(t *testing.T) {
	b, checks := directSiteFixture(t)
	measure := func(site GroundSite) CoordinateMeasurement { return measuredCoordinate(site, b.road.direct.metres) }
	for name, change := range map[string]func(*CoordinateReview){
		"absent":      nil,
		"empty":       func(r *CoordinateReview) { *r = CoordinateReview{} },
		"provenance":  func(r *CoordinateReview) { r.Source = " " },
		"snapshot":    func(r *CoordinateReview) { r.Screen.Measurement.Snapshot += "old" },
		"measurement": func(r *CoordinateReview) { r.Screen.Measurement.Metres++ },
		"source":      func(r *CoordinateReview) { r.Screen.Measurement.Source += "old" },
		"zone":        func(r *CoordinateReview) { r.Screen.Site.ZoneID++ },
		"coordinate":  func(r *CoordinateReview) { r.Screen.Site.Target.Latitude++ },
		"stop":        func(r *CoordinateReview) { r.Screen.Site.Stop.At.Longitude++ },
		"way":         func(r *CoordinateReview) { r.Screen.Site.Stop.DrivingWayID++ },
		"type":        func(r *CoordinateReview) { r.Screen.Site.Stop.Feature.OSMType = "n" },
		"feature":     func(r *CoordinateReview) { r.Screen.Site.Stop.Feature.OSMID++ },
		"vertex":      func(r *CoordinateReview) { r.Screen.Vertex++ },
		"publication": func(r *CoordinateReview) { r.Screen.Site.Load.ID++ },
		"extract":     func(r *CoordinateReview) { r.Screen.Site.Load.SHA256 += "old" },
		"limit":       func(r *CoordinateReview) { r.Screen.DirectMetres++ },
	} {
		t.Run(name, func(t *testing.T) {
			var review func(CoordinateScreen) CoordinateReview
			if change != nil {
				review = func(s CoordinateScreen) CoordinateReview { r := reviewedCoordinate(s); change(&r); return r }
			}
			c := reviewCandidate(t, b, checks.WithCoordinateScreen("copy", measure, review)).Candidate()
			if _, priced := c.Estimate(); priced || !c.Uncertainty().CoordinateBorderline || c.Class() != AccessUncertain || c.reserveTraversalOK() {
				t.Fatalf("class=%v priced=%v traversal=%v", c.Class(), priced, c.reserveTraversalOK())
			}
		})
	}
}

func TestCoordinateMeasurementUnavailable(t *testing.T) {
	b, checks := directSiteFixture(t)
	for name, change := range map[string]func(*CoordinateMeasurement){
		"snapshot": func(m *CoordinateMeasurement) { m.Snapshot = "old" },
		"zone":     func(m *CoordinateMeasurement) { m.ZoneID++ },
		"target":   func(m *CoordinateMeasurement) { m.Target.Latitude++ },
		"source":   func(m *CoordinateMeasurement) { m.Source = " " },
	} {
		t.Run(name, func(t *testing.T) {
			c := reviewCandidate(t, b, checks.WithCoordinateScreen("copy", func(s GroundSite) CoordinateMeasurement {
				m := measuredCoordinate(s, b.road.direct.metres)
				change(&m)
				return m
			}, func(CoordinateScreen) CoordinateReview {
				t.Fatal("reviewed without measurement")
				return CoordinateReview{}
			})).Candidate()
			if _, priced := c.Estimate(); !priced || c.Class() != AccessDirectRoad {
				t.Fatal("missing measurement changed supported classification")
			}
		})
	}
}

// The presentation fixture fails on any attempt to price or score zone 2.
func TestCoordinateScreenRejection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		review func(CoordinateScreen) CoordinateReview
		want   int32
	}{{"unreviewed", nil, 0}, {"reviewed", reviewedCoordinate, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			limit := testDirectTolerance(t).metres
			near := northBy(limit / 2)(shops)
			zones := []corridor.Zone{{ID: 1, Latitude: home.Latitude, Longitude: home.Longitude}, {ID: 2, Latitude: near.Latitude, Longitude: near.Longitude}}
			p, req := presentationFixture(t, nil, nil, zones)
			checks := fixtureChecks(t, nil).WithCoordinateScreen("copy", func(s GroundSite) CoordinateMeasurement {
				if s.ZoneID == 2 {
					return measuredCoordinate(s, limit)
				}
				return CoordinateMeasurement{}
			}, tc.review)
			a, _ := presentWithChecks(t, p, req, []time.Duration{16 * time.Second}, checks)
			if len(a.Stops) != 1 || a.Stops[0].Zone != 1 || !a.review.candidates[2].candidate.Uncertainty().CoordinateBorderline {
				t.Fatal("missing screened candidate or incorrect ranking")
			}
			z := NewZoneReviewWithBound(a, reserveCheckBound(t, time.Second))
			if z == nil || z.reserve != 0 {
				t.Fatal("unexpected initial reserve")
			}
			next, replacement := rejectZone(t, z, 1)
			if id, err := next.RecheckReserve(t.Context()); err != nil || id != tc.want || replacement != 0 {
				t.Fatalf("reserve %d replacement %d error %v", id, replacement, err)
			}
		})
	}
}

func TestCoordinateScreenRequiresSupportedTraversal(t *testing.T) {
	b, checks := directSiteFixture(t)
	checks = withWeakReviewTerrain(t, checks).WithCoordinateScreen("copy", func(GroundSite) CoordinateMeasurement {
		t.Fatal("screened without complete ground evidence")
		return CoordinateMeasurement{}
	}, reviewedCoordinate)
	c := reviewCandidate(t, b, checks).Candidate()
	if c.Class() != AccessUncertain || c.Uncertainty().CoordinateBorderline || c.reserveTraversalOK() {
		t.Fatal("incomplete ground promoted to coordinate reserve")
	}
}
