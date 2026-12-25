package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func chainFixture(t *testing.T, count int) (DetourBase, AccessChecks) {
	t.Helper()
	tol := testDirectTolerance(t)
	zones := make([]corridor.Zone, count)
	classes := map[int32]AccessClass{}
	for i := range zones {
		at := northBy(tol.metres * (3 + float64(i)))(shops)
		id := int32(i + 1)
		zones[i] = corridor.Zone{ID: id, Latitude: at.Latitude, Longitude: at.Longitude}
		classes[id] = AccessParkAndWalk
	}
	p, req := presentationFixture(t, nil, zones, nil)
	p.stopping, p.direct = testRoadPolicy(t), tol
	setTestCap(t, p, count)
	bases, err := p.DetourBases(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	return bases[1], fixtureChecks(t, classes)
}

func verifiedLink(a, b corridor.Zone) WalkingLeg {
	from, to := Point{Latitude: a.Latitude, Longitude: a.Longitude}, Point{Latitude: b.Latitude, Longitude: b.Longitude}
	return WalkingLeg{From: from, To: to, Terrain: fullTerrain(), ReturnVerified: true, BarrierFree: true, LevelsCompatible: true,
		Ways:    []PedestrianWay{{WayID: 7, Checked: true}},
		Profile: []WalkSegment{{Metres: endDistance(from, to), RiseMetres: new(float64)}}}
}

func TestWalkingStopsRequireValidatedLegs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		reason string
		change func(*WalkingLeg)
	}{
		{"verified", nil},
		{"no evidence", func(l *WalkingLeg) { *l = WalkingLeg{} }},
		{"fence", func(l *WalkingLeg) { l.BarrierFree = false }},
		{"wrong level", func(l *WalkingLeg) { l.LevelsCompatible = false }},
		{"disconnected", func(l *WalkingLeg) { l.Terrain.ConnectedPath = false }},
		{"missing terrain", func(l *WalkingLeg) { l.Terrain.KnownSurface = false }},
		{"wrong start", func(l *WalkingLeg) { l.From = shops }},
		{"short end", func(l *WalkingLeg) { l.To.Latitude = math.Nextafter(l.To.Latitude, 0) }},
		{"no return", func(l *WalkingLeg) { l.ReturnVerified = false }},
		{"unchecked", func(l *WalkingLeg) { l.Ways[0].Checked = false }},
		{"barred", func(l *WalkingLeg) { l.Ways[0].PedestriansBarred = true }},
		{"restricted", func(l *WalkingLeg) { l.Ways[0].AccessRestricted = true }},
		{"missing elevation", func(l *WalkingLeg) { l.Profile[0].RiseMetres = nil }},
		{"steep", func(l *WalkingLeg) { l.Profile[0].RiseMetres = new(-math.Nextafter(l.Profile[0].Metres, math.Inf(1))) }},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			b, checks := chainFixture(t, 2)
			var evaluated []int32
			identify := checks.Identify
			checks.Identify = func(ctx context.Context, z corridor.Zone) (StopFeature, *Point, error) {
				evaluated = append(evaluated, z.ID)
				return identify(ctx, z)
			}
			groups, err := b.FormWalkingStops(t.Context(), checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
				l := verifiedLink(a, z)
				if tc.change != nil {
					tc.change(&l)
				}
				return l, nil
			})
			if err != nil || !slices.Equal(evaluated, []int32{1, 2}) {
				t.Fatalf("evaluated %v, err %v", evaluated, err)
			}
			if tc.change == nil {
				if len(groups) != 1 || !slices.Equal(groups[0].ZoneIDs(), []int32{1, 2}) {
					t.Fatalf("no shared stop: %v", groups)
				}
			} else if len(groups) != 2 || !slices.Equal(groups[0].ZoneIDs(), []int32{1}) || !slices.Equal(groups[1].ZoneIDs(), []int32{2}) {
				t.Fatal("failed leg must keep separate stops")
			}
		})
	}
}

func TestWalkingStopsRecheckExclusionsAtSharedPosition(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	identify := checks.Identify
	checks.Identify = func(ctx context.Context, z corridor.Zone) (StopFeature, *Point, error) {
		feature, point, err := identify(ctx, z)
		feature.OSMID = int64(z.ID)
		return feature, point, err
	}
	checks.Excluded = func(_ context.Context, z corridor.Zone, pos StoppingPosition) (bool, error) {
		return z.ID == 2 && pos.Feature.OSMID == 1 && pos.DrivingWayID == 0, nil
	}
	groups, err := b.FormWalkingStops(t.Context(), checks, func(context.Context, corridor.Zone, corridor.Zone) (WalkingLeg, error) {
		t.Fatal("routed from an excluded parking position")
		return WalkingLeg{}, nil
	})
	if err != nil || len(groups) != 2 {
		t.Fatalf("expected separate stops, got %v, %v", groups, err)
	}
}

func TestWalkingStopsCheckTheCombinedWalkAgainstTheLimit(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	target := b.road.Zones[1]
	maximum := endDistance(shops, Point{Latitude: target.Latitude, Longitude: target.Longitude})
	limit, err := NewWalkingLimit(maximum)
	if err != nil {
		t.Fatal(err)
	}
	b.road.maximumWalk = limit
	groups, err := b.FormWalkingStops(t.Context(), checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		leg := verifiedLink(a, z)
		leg.Profile[0].Metres = maximum
		return leg, nil
	})
	if err != nil || len(groups) != 2 {
		t.Fatalf("overlong combined walk must stay separate: %v, %v", groups, err)
	}
}

func TestWalkingStopsCheckEveryExtension(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 3)
	groups, err := b.FormWalkingStops(t.Context(), checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		l := verifiedLink(a, z)
		l.BarrierFree = a.ID == 1 && z.ID == 2
		return l, nil
	})
	if err != nil || len(groups) != 2 || !slices.Equal(groups[0].ZoneIDs(), []int32{1, 2}) || !slices.Equal(groups[1].ZoneIDs(), []int32{3}) {
		t.Fatalf("unchecked continuation: %v, %v", groups, err)
	}
	failed := errors.New("route failed")
	groups, err = b.FormWalkingStops(t.Context(), checks, func(context.Context, corridor.Zone, corridor.Zone) (WalkingLeg, error) {
		return WalkingLeg{}, failed
	})
	if !errors.Is(err, failed) || groups != nil {
		t.Fatal("provider failure produced partial groups")
	}
}
