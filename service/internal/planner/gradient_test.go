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

func TestSafetyGradientPrecedesUserPreferenceAndValue(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 3)(shops)
	zone := corridor.Zone{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}
	p, req := presentationFixture(t, nil, []corridor.Zone{zone}, nil)
	p.direct = tol
	p.stopping = testRoadPolicy(t)
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
	d := endDistance(shops, target)
	rise := math.Nextafter(d, math.Inf(1))
	// A user preference admits the walk to evaluation. It has no write
	// access to the elevation provider's enforcement constant.
	userMaximum := math.Nextafter(rise/d, math.Inf(1))
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		if rise/d > userMaximum {
			t.Fatal("fixture does not exercise a looser preference")
		}
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Connection.Profile = []WalkSegment{{Metres: d, RiseMetres: &rise}}
		return v, nil
	})
	checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, AccessClass) (Stop, error) {
		t.Fatal("priced a steep connection")
		return Stop{}, nil
	}
	evaluated := false
	evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		got, err := b.ClassifyAccess(ctx, checks)
		for _, c := range got {
			evaluated = true
			if c.Candidate().Class() != AccessExcluded {
				t.Fatal("preference overrode exclusion")
			}
		}
		return got, err
	}
	err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) { t.Fatal("valued excluded zone"); return math.MaxFloat64, nil }, RecommendationView{Show: func(_ context.Context, a []PresentedAlternative, _ string) error {
		for _, offer := range a {
			if len(offer.Stops) != 0 {
				t.Fatal("offered excluded zone")
			}
		}
		return nil
	}})
	if err != nil || !evaluated {
		t.Fatal("classification did not complete", err)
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
