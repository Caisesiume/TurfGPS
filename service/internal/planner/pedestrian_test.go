package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestPedestrianWayAdmission(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 3)(shops)
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: tol, Zones: []corridor.Zone{{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}}}
	open := PedestrianWay{WayID: 42, Checked: true}
	for _, tc := range []struct {
		name string
		ways []PedestrianWay
	}{
		{"pedestrians barred", []PedestrianWay{open, {WayID: 11, Checked: true, PedestriansBarred: true}, open}},
		{"restricted", []PedestrianWay{{WayID: 12, Checked: true, AccessRestricted: true}, open}},
		{"unchecked", []PedestrianWay{{WayID: 13}}},
		{"unidentified", []PedestrianWay{{Checked: true}}},
		{"missing", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, alternative := range []bool{false, true} {
				checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
				d := endDistance(shops, target)
				checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
					short := supportedAccess(z, pos, AccessParkAndWalk)
					short.Connection.Ways = tc.ways
					short.Connection.Profile = []WalkSegment{{Metres: d, RiseMetres: new(float64)}}
					if !alternative {
						fallback := supportedAccess(z, pos, AccessParkAndWalk)
						fallback.Connection.Ways = tc.ways
						fallback.Terrain.CompleteProfile = false
						fallback.Connection.Profile = nil
						fallback.Connection.ProfileUnavailable = true
						return []AccessValidation{short, fallback}, nil
					}
					long := supportedAccess(z, pos, AccessParkAndWalk)
					long.Connection.Ways = []PedestrianWay{open}
					long.Connection.Profile = []WalkSegment{{Metres: d + d, RiseMetres: new(float64)}}
					return []AccessValidation{short, long}, nil
				}
				got, err := p.ClassifyAccess(t.Context(), checks)
				if err != nil || len(got) != 1 {
					t.Fatal(err)
				}
				c := got[0]
				m, measured := c.MeasuredWalk()
				_, priced := c.Estimate()
				_, fallback := c.FallbackWalk()
				if priced != alternative || measured != alternative || fallback || alternative && (m.OutboundMetres != d+d || c.Class() != AccessParkAndWalk) {
					t.Fatalf("alternative %v, candidate %+v", alternative, c)
				}
			}
		})
	}
}

func TestPartialWalkCannotMaskUsableAlternative(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 4)(shops)
	half := northBy(tol.metres * 2)(shops)
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: tol, Zones: []corridor.Zone{{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}}}
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
	for _, order := range []string{"partial first", "complete first", "independent exclusion"} {
		t.Run(order, func(t *testing.T) {
			checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
				barred := supportedAccess(z, pos, AccessParkAndWalk)
				barred.Connection.Ways[0].PedestriansBarred = true
				partial := supportedAccess(z, pos, AccessParkAndWalk)
				partial.Class = AccessUncertain
				partial.Terrain.ConnectedPath = false
				partial.Connection.WalkEnd = &half
				complete := supportedAccess(z, pos, AccessParkAndWalk)
				if order == "partial first" {
					return []AccessValidation{barred, partial, complete}, nil
				}
				if order == "complete first" {
					return []AccessValidation{barred, complete, partial}, nil
				}
				return []AccessValidation{barred, complete, partial, {Class: AccessExcluded}}, nil
			}
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatal(err)
			}
			want := AccessParkAndWalk
			if order == "independent exclusion" {
				want = AccessExcluded
			}
			if _, priced := got[0].Estimate(); priced != (want == AccessParkAndWalk) || got[0].Class() != want {
				t.Fatalf("class %v, priced %v", got[0].Class(), priced)
			}
		})
	}
}
