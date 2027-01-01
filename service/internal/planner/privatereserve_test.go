package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func privateReserveFixture(t *testing.T, joined bool) (DetourBase, []DetourCandidate) {
	t.Helper()
	b := privateReviewFixture(t).review.base
	if joined {
		b.road.resolve = func(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
			car, _ := fixtureDrive(ctx, pos)
			car.NodeID = 42
			car.JoinedWays = []int64{car.WayID, 99}
			return car, nil
		}
	}
	checks := fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad, 3: AccessDirectRoad}).WithRouteServiceStops(sampleGround).
		WithCoordinateScreen("copy", func(site GroundSite) CoordinateMeasurement { return measuredCoordinate(site, b.road.direct.metres+1) }, reviewedCoordinate)
	checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
		t.Fatal("priced reserve")
		return Stop{}, nil
	}
	ds, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if !d.candidate.reserveTraversalOK() {
			t.Fatal("missing coordinate screen")
		}
	}
	return b, ds
}

func TestPrivateReserveVisit(t *testing.T) {
	b, ds := privateReserveFixture(t, false)
	for i, want := range []PrivateVisit{{0, 1, 0}, {0, 2, 0}, {1, 1, -1}} {
		d := ds[i]
		s, v, err := b.privateReserveVisit(t.Context(), d)
		if err != nil || v != want || s.Time != 0 || s.Zone != d.candidate.zone.ID ||
			s.Uncertainty != d.candidate.uncertainty || !s.network.singleWay() || s.routeVertex == nil || *s.routeVertex != d.candidate.routeIndex ||
			(s.verified != nil) != (want.Mark >= 0) || checkOnRoute(b.road.Route, []Stop{s}) != nil {
			t.Fatalf("stop %+v visit %+v err %v", s, v, err)
		}
		if offer, err := b.CheckReviewAccess(t.Context(), d, ReviewReserve); err != nil || offer != OfferWithheld {
			t.Fatal("reserve gate changed")
		}
	}
}

func TestPrivateReserveRefused(t *testing.T) {
	for _, name := range []string{"original junction", "fresh junction", "wrong way", "missing review", "missing ground", "stale target", "other drive", "changed mark", "overlapping marks", "missing identity", "changed way", "changed vertex", "wrong occurrence", "repeated point", "group", "load", "cancel"} {
		t.Run(name, func(t *testing.T) {
			b, ds := privateReserveFixture(t, name == "original junction")
			d := ds[0]
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch name {
			case "original junction":
				b.road.resolve = fixtureDrive
			case "fresh junction", "wrong way":
				b.road.resolve = func(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
					car, _ := fixtureDrive(ctx, pos)
					if name == "wrong way" {
						car.WayID++
					} else {
						car.NodeID = 1
					}
					return car, nil
				}
			case "missing review":
				d.candidate.traversal.coordinate = nil
			case "missing ground":
				d.candidate.traversal.coordinate.checks.ground = nil
			case "stale target":
				b.planner.zones.(*promotionCopy).sets[0][0].Latitude += 0.1
			case "other drive":
				copy := *b.road.Route.ordinary
				b.road.Route.ordinary = &copy
			case "changed mark":
				b.road.Route.Legs[0].Marked[0].OSMID++
			case "missing identity":
				d.candidate.traversal.coordinate.identity = privateReserveIdentity{}
			case "changed way":
				d.candidate.traversal.coordinate.identity.way++
			case "changed vertex":
				d.candidate.traversal.coordinate.identity.visit.vertex++
			case "overlapping marks":
				j := b.road.Route
				for _, leg := range []*Leg{&j.Legs[0], &j.ordinary.route.Legs[0]} {
					leg.Marked = append(leg.Marked, leg.Marked[0])
				}
			case "wrong occurrence":
				d.candidate.routeIndex++
				d.candidate.traversal.visit++
			case "repeated point":
				// Replaying a different occurrence cannot transfer the proof.
				j := b.road.Route
				for _, leg := range []*Leg{&j.Legs[1], &j.ordinary.route.Legs[1]} {
					leg.Shape[1] = d.candidate.reviewPosition.At
					leg.Edges[0].Shape = leg.Shape
					leg.Edges[0].WayID = 1
				}
				if _, v, err := b.privateReserveVisit(ctx, d); err != nil || v != (PrivateVisit{0, 1, 0}) {
					t.Fatal("lost original occurrence", v, err)
				}
				proof := &d.candidate.traversal.coordinate.identity
				proof.visit, proof.mark = offerVisit{1, 1}, -1
			case "group":
				d.individuals = ds
			case "load":
				b.load.ID++
			case "cancel":
				cancel()
			}
			if s, v, err := b.privateReserveVisit(ctx, d); err == nil || s != (Stop{}) || v != (PrivateVisit{}) {
				t.Fatalf("unexpected proof %+v %+v %v", s, v, err)
			}
		})
	}
}

func TestPrivateReserveWalk(t *testing.T) {
	b := privateReviewFixture(t).review.base
	z := b.road.Zones[2]
	target := northBy(b.road.direct.metres + 10)(shops)
	z.Latitude, z.Longitude = target.Latitude, target.Longitude
	b.road.Zones = []corridor.Zone{z}
	b.planner.zones = &promotionCopy{sets: [][]corridor.Zone{{z}}}
	b.road.halfWidths[1] = b.road.direct.metres + 20
	checks := fixtureChecks(t, nil).WithRouteServiceStops(sampleGround).WithCoordinateScreen("copy", func(site GroundSite) CoordinateMeasurement { return measuredCoordinate(site, 20) }, reviewedCoordinate)
	var way int64 = 2
	checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		site := GroundSite{b.load, pos, z.ID, target}
		v.checkedWalk = &site
		v.path = &checkedWalkPath{site: site, outbound: []Point{pos.At, target}, back: []Point{target, pos.At}, retraced: []WalkSpan{{way, pos.At, target}}}
		return []AccessValidation{v}, nil
	}
	ds, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(ds) != 1 {
		t.Fatal(err)
	}
	s, v, err := b.privateReserveVisit(t.Context(), ds[0])
	if err != nil || v != (PrivateVisit{1, 1, -1}) || s.path == nil || s.walk.RoundTrip <= 0 || s.Time != 0 {
		t.Fatalf("walk %+v visit %+v err %v", s, v, err)
	}
	way++
	if _, _, err := b.privateReserveVisit(t.Context(), ds[0]); err == nil {
		t.Fatal("accepted different retraced way at identical coordinates")
	}
}
