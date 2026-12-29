package planner

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type parkingDiscoverySource struct {
	serviceSample
	load AccessLoad
}

func (s parkingDiscoverySource) ParkingSite(_ context.Context, load AccessLoad, kind string, id int64) (bool, error) {
	node := s.evidence.ParkingNodes[0]
	if load != s.load || kind != "n" || id != node.ID || !node.SiteChecked {
		return false, ErrAccessUnchecked
	}
	return node.NamedByMarkedSite, nil
}

func TestRouteParkingDiscovery(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{
		"walk", "direct", "service with parking", "restricted", "unchecked restriction", "marked site", "unchecked site",
		"near vertex", "outside driven stretch", "car drift", "other car way", "excluded", "marked approach",
		"duplicate point", "no car", "missing car way", "other car node", "way only",
		"unknown speed", "refused road", "incomplete ground", "disconnected walk", "walk limit", "overflow",
	} {
		t.Run(tc, func(t *testing.T) {
			b, checks := discoveryFixture(t, 1)
			leg := b.road.Route.Legs[0]
			way := leg.Edges[0].WayID
			// Keep the node distinct from the driving way and beyond exact float64 integer precision.
			const nodeID int64 = 1<<53 + 1
			want := StoppingPosition{At: shops, DrivingWayID: way, Feature: StopFeature{Kind: MappedParking, OSMType: "n", OSMID: nodeID, Restriction: NoRestrictionRecorded, SiteChecked: true}}
			_, max := roadFixture(t)
			w := StoppingWayEvidence{
				Way:               osmpbf.Way{ID: way, Tags: map[string]string{"highway": "residential", "maxspeed": max}},
				LevelTagsComplete: true, ServiceRestriction: NoRestrictionRecorded,
				ParkingNodes: []ParkingNode{{ID: nodeID, At: shops, Restriction: NoRestrictionRecorded, SiteChecked: true}},
			}
			node := &w.ParkingNodes[0]
			// A service road would qualify on its own. A rejected parking point must not fall through.
			switch tc {
			case "service with parking", "restricted", "unchecked restriction", "marked site", "unchecked site", "duplicate point":
				w.Tags["highway"] = "service"
			}
			markings := b.planner.markings
			switch tc {
			case "direct", "incomplete ground":
				target := northBy(b.road.direct.metres / 2)(shops)
				b.road.Zones[0] = corridor.Zone{ID: 1, Latitude: target.Latitude, Longitude: target.Longitude}
				if tc == "incomplete ground" {
					checks.ground = func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
						g, err := sampleGround(ctx, s)
						g.CompleteProfile = false
						return g, err
					}
				}
			case "duplicate point":
				other := *node
				other.ID++
				w.ParkingNodes = append(w.ParkingNodes, other)
			case "restricted":
				node.Restriction = RestrictionRecorded
			case "unchecked restriction":
				node.Restriction = 0
			case "marked site":
				node.NamedByMarkedSite = true
			case "unchecked site":
				node.SiteChecked = false
			case "near vertex":
				node.At.Latitude = math.Nextafter(shops.Latitude, 90)
			case "outside driven stretch":
				node.At = northBy(b.road.direct.metres)(shops)
			case "excluded":
				checks.Excluded = func(_ context.Context, _ corridor.Zone, pos StoppingPosition) (bool, error) { return pos == want, nil }
			case "marked approach":
				markings = &tableFake{areas: map[int64]bool{way: true}}
			case "unknown speed":
				delete(w.Tags, "maxspeed")
			case "refused road":
				w.Tags["motorroad"] = "yes"
			case "disconnected walk":
				checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
					v := supportedAccess(z, pos, AccessParkAndWalk)
					v.Terrain.ConnectedPath = false
					return v, nil
				})
			case "walk limit":
				limit, err := NewWalkingLimit(b.road.direct.metres)
				if err != nil {
					t.Fatal(err)
				}
				b.road.maximumWalk = limit
			}
			b.planner.markings = parkingDiscoverySource{serviceSample{markings, w}, b.load}
			resolved := false
			b.road.resolve = func(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
				if pos != want {
					t.Fatalf("before car correlation got %+v, want %+v", pos, want)
				}
				resolved = true
				car := &DrivingStop{At: pos.At, WayID: way, NodeID: nodeID, JoinedWays: []int64{way, way + 1}}
				switch tc {
				case "no car":
					return nil, nil
				case "missing car way":
					car.WayID = 0
				case "other car node":
					car.NodeID++
				case "way only":
					car.NodeID = 0
					car.JoinedWays = nil
				case "car drift":
					car.At.Longitude = math.Nextafter(shops.Longitude, 180)
				case "other car way":
					car.WayID = way + 1
				}
				return car, nil
			}
			const base = 73 * time.Second
			priced := false
			checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
				if pos != want || road.WayID != way {
					t.Fatalf("pricing %+v on %d", pos, road.WayID)
				}
				priced = true
				stop := Stop{Zone: z.ID, At: pos.At, Time: base}
				if tc == "overflow" {
					stop.Time = math.MaxInt64
				}
				return stop, nil
			}
			got, err := b.ClassifyAccess(t.Context(), checks)
			if tc == "overflow" {
				if !priced || err == nil || got != nil {
					t.Fatalf("overflow priced=%v got %v, %v", priced, got, err)
				}
				return
			}
			if err != nil || len(got) != 1 {
				t.Fatalf("classification %v, %v", got, err)
			}
			c := got[0].Candidate()
			e, ok := c.Estimate()
			pos, located := c.Position()
			if tc != "walk" && tc != "direct" && tc != "service with parking" && tc != "way only" {
				if priced || ok || located {
					t.Fatalf("rejected parking reached pricing or offer: %+v", c)
				}
				switch tc {
				case "car drift", "other car way", "no car", "missing car way", "other car node":
					if !resolved {
						t.Fatal("did not test car correlation")
					}
				case "duplicate point":
					if resolved {
						t.Fatal("ambiguous parking reached car correlation")
					}
				}
				return
			}
			class := AccessParkAndWalk
			if tc == "direct" {
				class = AccessDirectRoad
			}
			if !resolved || !priced || !ok || !located || pos != want || c.Class() != class {
				t.Fatalf("parking candidate %+v", c)
			}
			s := e.Stop()
			if !c.Uncertainty().StoppingUnverified || !s.Uncertainty.StoppingUnverified || e.Confidence() != checks.Labels.Uncertain {
				t.Fatalf("missing parking uncertainty %+v", e)
			}
			if (s.walk.RoundTrip > 0) != (class == AccessParkAndWalk) || s.Time != base+s.walk.RoundTrip {
				t.Fatalf("stop time %v, walk %v", s.Time, s.walk.RoundTrip)
			}
			if s.routeVertex == nil || leg.Shape[*s.routeVertex] != shops || s.At != shops || s.network == nil || s.network.WayID != way || s.network.permitsStop(shops, way+1) {
				t.Fatalf("lost exact route stop %+v", s)
			}
			if err := checkOnRoute(b.road.Route, []Stop{s}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type parkingVisitWays map[int64]StoppingWayEvidence

func (ways parkingVisitWays) StoppingWay(_ context.Context, _ AccessLoad, id int64) (StoppingWayEvidence, error) {
	return ways[id], nil
}

func TestServiceStopParkingOnAnotherVisit(t *testing.T) {
	t.Parallel()
	b, checks := discoveryFixture(t, 1)
	_, max := roadFixture(t)
	z := corridor.Zone{ID: 1, Latitude: shops.Latitude, Longitude: shops.Longitude}
	// Only the two visits to shops are in range.
	turn := northBy(2 * b.road.direct.metres)(shops)
	shape := []Point{shops, turn, shops}
	b.road.halfWidths[0] = b.road.direct.metres
	b.road.Route.Legs = []Leg{{Shape: shape, Edges: []Edge{
		{WayID: 41, Shape: shape[:2]}, {WayID: 42, Shape: shape[1:]},
	}}}
	for _, tc := range []struct {
		way     int64
		at      Point
		noSpeed bool
	}{
		{42, turn, false}, {41, shops, false}, {42, shops, false},
		{42, turn, true}, {41, shops, true}, {42, shops, true},
	} {
		ways := parkingVisitWays{}
		for _, id := range []int64{41, 42} {
			w := StoppingWayEvidence{
				Way:                osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": max}},
				ServiceRestriction: NoRestrictionRecorded, LevelTagsComplete: true, ParkingNodes: []ParkingNode{},
			}
			if id == tc.way {
				w.ParkingNodes = []ParkingNode{{ID: 73, At: tc.at, SiteChecked: true, Restriction: RestrictionRecorded}}
				if tc.noSpeed {
					delete(w.Tags, "maxspeed")
				}
			}
			ways[id] = w
		}
		checks.road = publishedRoad(ways, b.load)
		pos, _, err := b.road.serviceStop(t.Context(), z, checks)
		if err != nil {
			t.Fatal(err)
		}
		if tc.at == turn {
			if pos == nil || pos.At != shops || pos.Feature.Kind != MappedServiceRoad || pos.DrivingWayID != 41 {
				t.Fatalf("clear service visit (noSpeed=%v): %+v", tc.noSpeed, pos)
			}
		} else if pos != nil {
			t.Fatalf("restricted parking on way %d (noSpeed=%v) allowed %+v", tc.way, tc.noSpeed, pos)
		}
	}
}
