package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// The direct-admission tests below supply no positive walking evidence
// when FR-071 asks for a second evaluation.
func uncertainWalk(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
	v := supportedAccess(z, pos, AccessParkAndWalk)
	v.Class = AccessUncertain
	return v, nil
}

// The two zones straddle the configured tolerance at the same established
// stop. Choose the validator before pricing. Proximity never supplies a link.
func TestValidationRegimes(t *testing.T) {
	t.Parallel()
	for _, walking := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			change func(*AccessValidation)
			weak   bool
		}{
			{"supported", func(v *AccessValidation) {}, false},
			{"radius only", func(v *AccessValidation) { v.Connection = nil }, true},
			{"wrong start", func(v *AccessValidation) { v.Connection.From.At = home }, true},
			{"wrong feature at same point", func(v *AccessValidation) { v.Connection.From.Feature.OSMID++ }, true},
			{"wrong target", func(v *AccessValidation) { v.Connection.To = home }, true},
			{"wrong regime", func(v *AccessValidation) {
				v.Class = AccessParkAndWalk
				if walking {
					v.Class = AccessDirectRoad
				}
			}, true},
			{"no drivable way", func(v *AccessValidation) { v.Drivable = false }, true},
			{"unknown barriers alone", func(v *AccessValidation) { v.Terrain.KnownBarriers = false }, true},
			{"missing surface", func(v *AccessValidation) { v.Terrain.KnownSurface = false }, true},
			{"unmapped approach", func(v *AccessValidation) { v.Terrain.MappedTerrain = false }, true},
			{"ambiguous structure", func(v *AccessValidation) { v.Terrain.ClearStructures = false }, true},
			{"unknown levels", func(v *AccessValidation) { v.Terrain.KnownLevels = false }, true},
			{"incompatible levels", func(v *AccessValidation) { v.LevelsCompatible = false }, !walking},
			{"intervening barrier", func(v *AccessValidation) { v.BarrierFree = false }, !walking},
			{"uncertain connectivity", func(v *AccessValidation) { v.Terrain.ConnectedPath = false }, walking},
			{"incomplete elevation", func(v *AccessValidation) { v.Terrain.CompleteProfile = false }, walking},
			{"straight line", func(v *AccessValidation) { v.Terrain.RoutedDistance = false }, walking},
		} {
			branch := "direct"
			if walking {
				branch = "walk"
			}
			t.Run(branch+"/"+tc.name, func(t *testing.T) {
				checks := fixtureChecks(t, nil)
				dist := testDirectTolerance(t).metres / 2
				want := AccessDirectRoad
				if walking {
					dist = testDirectTolerance(t).metres * 2
					want = AccessParkAndWalk
				}
				target := northBy(dist)(shops)
				p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}}}
				checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
					point := shops
					return StopFeature{Kind: MappedLayBy, OSMType: "n", OSMID: 42, Restriction: NoRestrictionRecorded}, &point, nil
				}
				calls := 0
				check := func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
					calls++
					v := supportedAccess(z, pos, want)
					// Direct access never queries a walking path or profile.
					if !walking {
						v.Terrain.ConnectedPath = false
						v.Terrain.CompleteProfile = false
						v.Terrain.RoutedDistance = false
					}
					tc.change(&v)
					return v, nil
				}
				if walking {
					checks.Walk = singleWalk(check)
					checks.Direct = nil
				} else {
					checks.Direct = check
					checks.Walk = nil
					if tc.name == "incompatible levels" || tc.name == "intervening barrier" {
						checks.Walk = singleWalk(uncertainWalk)
					}
				}
				price := checks.BasePrice
				checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
					if tc.weak || class != want || calls != 1 {
						t.Fatal("unvalidated price")
					}
					return price(ctx, z, pos, road, class)
				}
				got, err := p.ClassifyAccess(t.Context(), checks)
				if err != nil || len(got) != 1 || calls != 1 {
					t.Fatalf("calls=%d classification %v", calls, err)
				}
				label, recorded := got[0].Confidence()
				estimate, priced := got[0].Estimate()
				if walking && (tc.name == "radius only" || tc.name == "wrong start") {
					if recorded || priced || got[0].Class() != AccessExcluded {
						t.Fatal("no walking path after identifying the stop")
					}
					return
				}
				if tc.weak {
					if !recorded || label != checks.Labels.Uncertain || priced || got[0].Class() != AccessUncertain {
						t.Fatalf("expected unpriced reserve: %+v", got[0])
					}
				} else if !recorded || label != checks.Labels.Supported || !priced || estimate.Confidence() != label || got[0].Class() != want {
					t.Fatalf("unexpected result %+v", got[0])
				}
				reasons := got[0].Uncertainty()
				if reasons.UnmappedApproach != (tc.name == "unmapped approach") || reasons.IncompleteProfile != (walking && tc.name == "incomplete elevation") {
					t.Fatalf("wrong grounds: %+v", reasons)
				}
			})
		}
	}
}

func TestValidationFailsClosed(t *testing.T) {
	t.Parallel()
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad})
	p.direct = DirectTolerance{}
	if got, err := p.ClassifyAccess(t.Context(), checks); got != nil || err == nil {
		t.Fatal("missing tolerance accepted")
	}
	p.direct = testDirectTolerance(t)
	checks.Direct = nil
	if got, err := p.ClassifyAccess(t.Context(), checks); got != nil || err == nil {
		t.Fatal("missing direct validation accepted")
	}
	checks.Direct = func(context.Context, corridor.Zone, StoppingPosition) (AccessValidation, error) {
		return AccessValidation{Class: AccessExcluded}, nil
	}
	got, err := p.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 1 || got[0].Class() != AccessExcluded {
		t.Fatal("independent exclusion lost to missing evidence")
	}
}

func TestPriceCannotOverrideAccessEvidence(t *testing.T) {
	t.Parallel()
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad})
	original := checks.BasePrice
	checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
		stop, err := original(ctx, z, pos, road, class)
		stop.Uncertainty.UnmappedApproach = true
		return stop, err
	}
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
	if got, err := p.ClassifyAccess(t.Context(), checks); got != nil || err == nil {
		t.Fatal("price contradicted the evidence")
	}
}

// FR-070. A node on the approach and the stopping way can share coordinates.
// Only evidence about the admitted stopping way can establish direct access.
func TestDirectEvidenceOnStoppingWay(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                      string
		way                       int64
		compatible, clear, direct bool
	}{
		{"incompatible bridge, tunnel or layer", 103, false, true, false},
		{"recorded barrier", 103, true, false, false},
		{"clear approach instead of bridge", 104, true, true, false},
		{"unidentified way", 0, true, true, false},
		{"compatible and clear", 103, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad})
			p.resolve = func(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
				return &DrivingStop{At: pos.At, WayID: 103}, nil
			}
			road := checks.road
			checks.road = func(ctx context.Context, pos StoppingPosition) (StoppingRoad, error) {
				r, err := road(ctx, pos)
				r.WayID = 103
				return r, err
			}
			checks.Walk = nil
			if tc.way == 103 && !tc.direct {
				checks.Walk = singleWalk(uncertainWalk)
			}
			called := false
			checks.Direct = func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				called = true
				v := supportedAccess(z, pos, AccessDirectRoad)
				v.DirectWayID = tc.way
				v.LevelsCompatible = tc.compatible
				v.BarrierFree = tc.clear
				return v, nil
			}
			price := checks.BasePrice
			checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, a AccessClass) (Stop, error) {
				if !tc.direct {
					t.Fatal("priced without compatible levels and clear barriers on the stopping way")
				}
				return price(ctx, z, pos, road, a)
			}
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || !called || len(got) != 1 {
				t.Fatalf("direct check %v, error %v", called, err)
			}
			want := AccessUncertain
			if tc.direct {
				want = AccessDirectRoad
			}
			if _, priced := got[0].Estimate(); priced != tc.direct || got[0].Class() != want {
				t.Fatalf("class %v, priced %v", got[0].Class(), priced)
			}
		})
	}
}

// FR-071. Only a confirmed separation at this stopping way opens a
// second evaluation. Its result comes entirely from the walking path.
func TestEstablishedDirectFailureChecksWalk(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres / 2)(shops)
	zone := corridor.Zone{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: tol, Zones: []corridor.Zone{zone}}
	for _, tc := range []struct {
		name   string
		change func(*AccessValidation)
		walk   bool
		want   AccessClass
	}{
		{"different level", func(v *AccessValidation) { v.LevelsCompatible = false }, true, AccessParkAndWalk},
		{"recorded barrier", func(v *AccessValidation) { v.BarrierFree = false }, true, AccessParkAndWalk},
		{"unpriced direct mismatch", func(v *AccessValidation) { v.Class = AccessUncertain; v.LevelsCompatible = false }, true, AccessParkAndWalk},
		{"no profile", func(v *AccessValidation) { v.LevelsCompatible = false }, true, AccessUncertain},
		{"broken path", func(v *AccessValidation) { v.BarrierFree = false }, true, AccessExcluded},
		{"unresolved level and known barrier", func(v *AccessValidation) { v.Terrain.KnownLevels = false; v.BarrierFree = false }, false, AccessUncertain},
		{"ambiguous bridge", func(v *AccessValidation) { v.Terrain.ClearStructures = false; v.LevelsCompatible = false }, false, AccessUncertain},
		{"unknown barrier", func(v *AccessValidation) { v.Terrain.KnownBarriers = false; v.BarrierFree = false }, false, AccessUncertain},
		{"different way", func(v *AccessValidation) { v.DirectWayID++; v.LevelsCompatible = false }, false, AccessUncertain},
		{"different target", func(v *AccessValidation) { v.Connection.To = home; v.BarrierFree = false }, false, AccessUncertain},
		{"independent exclusion", func(v *AccessValidation) { v.Class = AccessExcluded; v.BarrierFree = false }, false, AccessExcluded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
			var directAt StoppingPosition
			checks.Direct = func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				directAt = pos
				v := supportedAccess(z, pos, AccessDirectRoad)
				tc.change(&v)
				return v, nil
			}
			walks := 0
			checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				walks++
				if pos != directAt || pos.At != shops || z.ID != zone.ID {
					t.Fatal("walk moved to another stop or zone")
				}
				v := supportedAccess(z, pos, AccessParkAndWalk)
				switch tc.want {
				case AccessUncertain:
					v.Terrain.CompleteProfile = false
					v.Connection.Profile = nil
					v.Connection.ProfileUnavailable = true
				case AccessExcluded:
					v.Connection.Disconnected = true
				}
				return v, nil
			})
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatalf("classifying: %v", err)
			}
			estimate, priced := got[0].Estimate()
			if (walks == 1) != tc.walk || walks > 1 || got[0].Class() != tc.want || priced != (tc.want == AccessParkAndWalk) {
				t.Fatalf("walks=%d, class=%v, priced=%v", walks, got[0].Class(), priced)
			}
			if priced && (estimate.Stop().access != AccessParkAndWalk || estimate.Stop().walk.RoundTrip <= 0) {
				t.Fatal("walk not charged")
			}
		})
	}
}

// FR-072. Unlike a known mismatch, an unresolved level cannot be
// remedied by looking for a walk from another position.
func TestAmbiguousDirectRelationshipStopsEvaluation(t *testing.T) {
	t.Parallel()
	tolerance := testDirectTolerance(t)
	target := northBy(tolerance.metres / 2)(shops)
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: tolerance, Zones: []corridor.Zone{{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}}}
	for _, tc := range []struct {
		name             string
		structure, level bool
	}{
		{"bridge or tunnel unresolved", false, true},
		{"layer unresolved", true, false},
		{"both unresolved", false, false},
		{"compatible", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad})
			identify := checks.Identify
			checks.Identify = func(ctx context.Context, z corridor.Zone) (StopFeature, *Point, error) {
				feature, _, err := identify(ctx, z)
				at := shops
				return feature, &at, err
			}
			direct := checks.Direct
			calls := 0
			checks.Direct = func(ctx context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				calls++
				if pos.At != shops {
					t.Fatal("checked a different position")
				}
				v, err := direct(ctx, z, pos)
				v.Terrain.ClearStructures = tc.structure
				v.Terrain.KnownLevels = tc.level
				return v, err
			}
			checks.WalkingPosition = func(context.Context, corridor.Zone, StoppingPosition) (StopFeature, *Point, error) {
				t.Fatal("searched for an alternative stop")
				return StopFeature{}, nil, nil
			}
			checks.Walk = func(context.Context, corridor.Zone, StoppingPosition) ([]AccessValidation, error) {
				t.Fatal("sent ambiguous evidence to walking validation")
				return nil, nil
			}
			supported := tc.structure && tc.level
			want, label := AccessUncertain, checks.Labels.Uncertain
			if supported {
				want, label = AccessDirectRoad, checks.Labels.Supported
			}
			price := checks.BasePrice
			checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
				if !supported {
					t.Fatal("priced unresolved relationship")
				}
				return price(ctx, z, pos, road, class)
			}
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 || calls != 1 {
				t.Fatalf("direct calls %d, err %v", calls, err)
			}
			confidence, recorded := got[0].Confidence()
			_, priced := got[0].Estimate()
			if !recorded || confidence != label || priced != supported || got[0].Class() != want {
				t.Fatalf("unexpected classification %+v", got[0])
			}
		})
	}
}
