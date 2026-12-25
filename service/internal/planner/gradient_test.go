package planner

import (
	"context"
	"math"
	"strconv"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// A synthetic threshold derived from fixture geometry only.
func fixtureGradient(t *testing.T) GradientThreshold {
	t.Helper()
	d := testDirectTolerance(t).metres
	g, err := ParseGradientThreshold(strconv.FormatFloat(d/d, 'f', -1, 64), "synthetic profile")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestWalkExclusionAfterIdentifyingStop(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 3)(shops)
	z := corridor.Zone{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: tol, Zones: []corridor.Zone{z}}
	d := endDistance(shops, target)
	steep := math.Nextafter(d, math.Inf(1))
	for _, tc := range []struct {
		name string
		want AccessClass
	}{
		{"no position", AccessUncertain}, {"no path", AccessExcluded}, {"missing link", AccessExcluded}, {"disconnected", AccessExcluded}, {"ascent", AccessExcluded}, {"descent", AccessExcluded}, {"final approach", AccessExcluded}, {"partial profile", AccessExcluded}, {"safe alternative", AccessParkAndWalk}, {"at threshold", AccessParkAndWalk},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
			if tc.name == "no position" {
				checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) { return StopFeature{}, nil, nil }
			}
			checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
				v := supportedAccess(z, pos, AccessParkAndWalk)
				v.Connection.Profile = []WalkSegment{{Metres: d, RiseMetres: &steep}}
				switch tc.name {
				case "no position":
					t.Fatal("evaluated without stop")
				case "no path":
					return nil, nil
				case "missing link":
					v.Connection = nil
				case "disconnected":
					v.Connection.Disconnected = true
					v.Connection.Profile = nil
					v.Connection.ProfileUnavailable = true
					v.Terrain.CompleteProfile = false
				case "descent":
					v.Connection.Profile[0].RiseMetres = new(-steep)
				case "at threshold":
					v.Connection.Profile[0].RiseMetres = &d
				case "partial profile":
					v.Terrain.CompleteProfile = false
					v.Connection.Profile = append([]WalkSegment{{Metres: d}}, v.Connection.Profile...)
				case "final approach":
					node := northBy(tol.metres)(shops)
					v.Connection.WalkEnd = &node
					v.Connection.Unmapped = &FinalApproach{From: node, To: target, Profile: v.Connection.Profile}
					v.Connection.Profile = []WalkSegment{{Metres: d, RiseMetres: new(float64)}}
				case "safe alternative":
					return []AccessValidation{v, supportedAccess(z, pos, AccessParkAndWalk)}, nil
				}
				return []AccessValidation{v}, nil
			}
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 || got[0].Class() != tc.want {
				t.Fatalf("expected %v, got %+v err %v", tc.want, got, err)
			}
			if _, ok := got[0].Estimate(); ok != (tc.want == AccessParkAndWalk) || got[0].fallbackWalk != 0 {
				t.Fatal("unexpected price or fallback")
			}
		})
	}
}

// FR-077: exercise the request settings and scoring used by the offer,
// with an ordinary eligible stop on the very same road as a control.
func TestSafetyPrecedesTerrainAndAttributeValue(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 3)(shops)
	d := endDistance(shops, target)
	steep := math.Nextafter(d, math.Inf(1))
	priority := new(int16(9))
	zones := []corridor.Zone{
		{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude, TypeID: priority},
		{ID: 8, Latitude: target.Latitude, Longitude: target.Longitude},
	}
	value := AttributePreferences{*priority: math.MaxFloat64}.ZoneValue(map[int32]*int16{7: priority, 8: nil}, 1)
	if worth, err := value(7); err != nil || worth != math.MaxFloat64 {
		t.Fatal("excluded candidate must carry the highest preference")
	}
	for _, reason := range []string{"unsafe", "restricted", "disconnected", "steep", "user gain", "user gradient"} {
		t.Run(reason, func(t *testing.T) {
			p, req := presentationFixture(t, nil, zones, nil)
			setTestCap(t, p, len(zones))
			p.direct, p.stopping = tol, testRoadPolicy(t)
			req.AdditionalTimeLimit = testLimit(t, "1800")
			req.MaximumWalk = terrainLimits(t, d+d, steep+steep, math.Nextafter(steep/d, math.Inf(1)))
			// Positive controls: each preference alone can also narrow
			// admission for a climb at the provider's inclusive boundary.
			switch reason {
			case "user gain":
				req.MaximumWalk = terrainLimits(t, d+d, math.Nextafter(d, 0), steep/d)
			case "user gradient":
				req.MaximumWalk = terrainLimits(t, d+d, steep+steep, math.Nextafter(d/d, 0))
			}
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk, 8: AccessParkAndWalk})
			checks.Excluded = func(_ context.Context, z corridor.Zone, _ StoppingPosition) (bool, error) {
				return z.ID == 7 && reason == "unsafe", nil
			}
			checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				v := supportedAccess(z, pos, AccessParkAndWalk)
				if z.ID == 7 {
					v.Connection.Profile = []WalkSegment{{Metres: d, RiseMetres: &d}}
					switch reason {
					case "restricted":
						v.Connection.Ways[0].AccessRestricted = true
					case "disconnected":
						v.Connection.Disconnected = true
					case "steep":
						v.Connection.Profile[0].RiseMetres = &steep
						if !req.MaximumWalk.permits(checks.Walking.measure(v.Connection)) {
							t.Fatal("user limits must admit the unsafe climb")
						}
					}
				}
				return v, nil
			})
			price := checks.BasePrice
			checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
				if z.ID == 7 {
					t.Fatal("priced excluded candidate")
				}
				return price(ctx, z, pos, road, class)
			}
			excluded, shown := false, false
			evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
				got, err := b.ClassifyAccess(ctx, checks)
				for _, c := range got {
					if c.Candidate().Zone().ID == 7 {
						excluded = c.Candidate().Class() == AccessExcluded
					}
				}
				return got, err
			}
			err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(id int32) (float64, error) {
				if id == 7 {
					t.Fatal("scored excluded candidate")
				}
				return value(id)
			}, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
				for _, a := range offers {
					for _, s := range a.Stops {
						if s.Zone != 8 {
							t.Fatalf("offered zone %d", s.Zone)
						}
						shown = true
					}
				}
				return nil
			}})
			if err != nil || !excluded || !shown {
				t.Fatalf("excluded=%t control offered=%t err=%v", excluded, shown, err)
			}
		})
	}
}

func TestNoImplicitGradientThreshold(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", "NaN", "-1", "0"} {
		if _, err := ParseGradientThreshold(s, "fixture"); err == nil {
			t.Fatal("accepted invalid gradient")
		}
	}
	if _, err := ParseGradientThreshold(fixtureGradient(t).maximum.FloatString(0), " "); err == nil {
		t.Fatal("missing origin")
	}
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
	checks.Walking.Threshold = GradientThreshold{}
	if got, err := p.ClassifyAccess(t.Context(), checks); err == nil || got != nil {
		t.Fatal("classified without threshold")
	}
}
