package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestWalkingToZoneCoordinate(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 4)(shops)
	node := northBy(tol.metres * 2)(shops)
	z := corridor.Zone{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: tol, Zones: []corridor.Zone{z}}
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
	mapped := WalkSegment{Metres: endDistance(shops, node), RiseMetres: new(float64)}
	final := WalkSegment{Metres: endDistance(node, target), RiseMetres: new(tol.metres)}
	run := func(change func(*AccessValidation)) ClassifiedCandidate {
		checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
			v := supportedAccess(z, pos, AccessParkAndWalk)
			v.Connection.WalkEnd = &node
			v.Connection.Profile = []WalkSegment{mapped}
			v.Connection.Unmapped = &FinalApproach{From: node, To: target, Profile: []WalkSegment{final}}
			change(&v)
			return []AccessValidation{v}, nil
		}
		got, err := p.ClassifyAccess(t.Context(), checks)
		if err != nil || len(got) != 1 {
			t.Fatal(err)
		}
		return got[0]
	}
	for _, class := range []AccessClass{AccessParkAndWalk, AccessUncertain} {
		c := run(func(v *AccessValidation) { v.Class = class })
		m, measured := c.MeasuredWalk()
		want, _ := checks.Walking.roundTrip([]WalkSegment{mapped, final})
		short, _ := checks.Walking.roundTrip([]WalkSegment{mapped})
		if !measured || m.OutboundMetres != mapped.Metres+final.Metres || m.RoundTrip != want || want <= short {
			t.Fatalf("missing approach: %+v", m)
		}
		if _, priced := c.Estimate(); priced || c.Class() != AccessUncertain || !c.Uncertainty().UnmappedApproach {
			t.Fatal("unmapped approach admitted")
		}
	}
	for _, change := range []func(*AccessValidation){
		func(v *AccessValidation) { v.Connection.Unmapped = nil },
		func(v *AccessValidation) { v.Connection.WalkEnd = nil },
		func(v *AccessValidation) {
			v.Connection.WalkEnd = nil
			end := northBy(tol.metres * 3)(shops)
			v.Connection.Unmapped.To = end
			v.Connection.Unmapped.Profile = []WalkSegment{{Metres: endDistance(node, end), RiseMetres: new(float64)}}
		},
		func(v *AccessValidation) {
			v.Connection.WalkEnd = &Point{Latitude: 91}
			v.Connection.Unmapped.To = node
		},
		func(v *AccessValidation) { v.Connection.Unmapped.To = node },
		func(v *AccessValidation) { v.Connection.Unmapped.From = shops },
		func(v *AccessValidation) { v.Connection.Unmapped.Profile = nil },
		func(v *AccessValidation) { v.Connection.Profile = nil },
		func(v *AccessValidation) {
			v.Connection.Unmapped = nil
			v.Connection.Profile = nil
			v.Terrain.CompleteProfile = false
			v.Connection.ProfileUnavailable = true
		},
	} {
		want := AccessUncertain
		c := run(func(v *AccessValidation) {
			change(v)
			link := v.Connection
			if link.Unmapped == nil || link.Unmapped.From != node || link.Unmapped.To != target {
				want = AccessExcluded
			}
		})
		if _, ok := c.MeasuredWalk(); ok || c.Class() != want || c.fallbackWalk != 0 {
			t.Fatal("accepted a partial path")
		}
	}
	c := run(func(v *AccessValidation) {
		v.Connection.WalkEnd = &target
		v.Connection.Unmapped = nil
		v.Connection.Profile = []WalkSegment{mapped, final}
	})
	if _, ok := c.Estimate(); !ok || c.Class() != AccessParkAndWalk {
		t.Fatal("rejected complete mapped route")
	}
}
