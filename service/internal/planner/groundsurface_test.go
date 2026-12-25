package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func sampleSurfaceWay() osmpbf.Way {
	return osmpbf.Way{ID: 72, Nodes: []int64{1, 2, 3, 1}, Tags: map[string]string{"area:highway": "service"}}
}

func sampleSurfaceRelation() osmpbf.Relation {
	return osmpbf.Relation{ID: 75, Tags: map[string]string{"type": "multipolygon", "area:highway": "service"},
		Members: []osmpbf.Member{{Type: osmpbf.MemberWay, Ref: 14, Role: "outer"}, {Type: osmpbf.MemberWay, Ref: 15, Role: "inner"}}}
}

func TestGroundFeatureSelection(t *testing.T) {
	t.Parallel()
	load := AccessLoad{ID: 1, SHA256: testExtract}
	for _, tc := range []struct {
		name           string
		tags           map[string]string
		valid, parking bool
	}{
		{"service surface", map[string]string{"area:highway": "service", "area": "yes", "surface": "asphalt"}, true, false},
		{"surface parking", map[string]string{"amenity": "parking", "parking": "surface"}, true, true},
		{"parking with metadata", map[string]string{"amenity": "parking", "parking": "surface", "name": "P", "source": "survey", "capacity": "8", "surface": "paving_stones", "access": "yes"}, true, true},
		{"negated amenity", map[string]string{"amenity": "parking", "parking": "surface", "not:amenity": "parking"}, false, false},
		{"negated parking", map[string]string{"amenity": "parking", "parking": "surface", "not:parking": "surface"}, false, false},
		{"negated road", map[string]string{"area:highway": "service", "not:area:highway": "service"}, false, false},
		{"qualifier", map[string]string{"area:highway": "service", "unknown:area:highway": "service"}, false, false},
		{"conflicting material", map[string]string{"area:highway": "service", "surface": "water"}, false, false},
		{"uninterpreted feature", map[string]string{"amenity": "parking", "parking": "surface", "unknown_feature": "value"}, false, false},
		{"outline alone", map[string]string{"amenity": "parking"}, false, false},
		{"parking alone", map[string]string{"parking": "surface"}, false, false},
		{"material", map[string]string{"surface": "asphalt"}, false, false},
		{"road centreline", map[string]string{"highway": "service", "area": "yes"}, false, false},
		{"ambiguous", map[string]string{"area:highway": "service", "amenity": "parking", "parking": "surface"}, false, false},
		{"other footprint", map[string]string{"area:highway": "footway", "amenity": "parking", "parking": "surface"}, false, false},
		{"subtype", map[string]string{"area:highway": "service", "service": "parking_aisle"}, false, false},
		{"garage", map[string]string{"amenity": "parking", "parking": "multi-storey"}, false, false},
		{"blank", map[string]string{"amenity": "parking", "parking": ""}, false, false},
		{"multiple", map[string]string{"amenity": "parking", "parking": "surface;underground"}, false, false},
		{"conditional", map[string]string{"amenity": "parking", "parking": "surface", "parking:conditional": ""}, false, false},
		{"area denied", map[string]string{"area:highway": "service", "area": "no"}, false, false},
		{"conflicting road", map[string]string{"area:highway": "service", "highway": "trunk"}, false, false},
		{"structure", map[string]string{"amenity": "parking", "parking": "surface", "building": "parking"}, false, false},
		{"parking bridge", map[string]string{"amenity": "parking", "parking": "surface", "man_made": "bridge"}, false, false},
		{"road bridge", map[string]string{"area:highway": "service", "man_made": "bridge"}, false, false},
		{"layer", map[string]string{"area:highway": "service", "layer:forward": "1"}, false, false},
		{"inactive", map[string]string{"area:highway": "service", "disused": "yes"}, false, false},
		{"grass", map[string]string{"amenity": "parking", "parking": "surface", "landuse": "grass"}, false, false},
		{"water", map[string]string{"area:highway": "service", "natural": "water"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := sampleSurfaceWay()
			w.Tags = tc.tags
			s, ok := GroundWay(load, w)
			if ok != tc.valid || s.NeedsDetail() != tc.parking {
				t.Fatalf("way %+v %v", s, ok)
			}
			r := sampleSurfaceRelation()
			r.Tags = tc.tags
			r.Tags["type"] = "multipolygon"
			s, ok = GroundRelation(load, r)
			if ok != tc.valid || s.NeedsDetail() != tc.parking {
				t.Fatalf("relation %+v %v", s, ok)
			}
		})
	}
}

func TestGroundRequiresAreaIdentity(t *testing.T) {
	t.Parallel()
	load := AccessLoad{ID: 1, SHA256: testExtract}
	w := sampleSurfaceWay()
	if _, ok := GroundWay(AccessLoad{}, w); ok {
		t.Fatal("missing publication")
	}
	for _, nodes := range [][]int64{nil, {1, 2, 1}, {1, 2, 3, 4}, {1, 1, 3, 1}, {1, 2, 0, 1}} {
		w.Nodes = nodes
		if _, ok := GroundWay(load, w); ok {
			t.Fatal("accepted", nodes)
		}
	}
	for _, change := range []func(*osmpbf.Relation){
		func(r *osmpbf.Relation) { r.Tags["type"] = "boundary" },
		func(r *osmpbf.Relation) { r.ConflictingTags = true },
		func(r *osmpbf.Relation) { r.ID = 0 },
		func(r *osmpbf.Relation) { r.Members = r.Members[1:] },
		func(r *osmpbf.Relation) { r.Members[1].Type = osmpbf.MemberRelation },
		func(r *osmpbf.Relation) { r.Members[1].Role = "" },
		func(r *osmpbf.Relation) { r.Members[1].Ref = r.Members[0].Ref },
	} {
		r := sampleSurfaceRelation()
		change(&r)
		if _, ok := GroundRelation(load, r); ok {
			t.Fatal("accepted", r)
		}
	}
}

func TestParkingRequiresIndependentContinuity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*GroundEvidence)
	}{
		{"corroborated", nil},
		{"perimeter only", func(e *GroundEvidence) { e.ParkingDetail = nil }},
		{"same mapping", func(e *GroundEvidence) { e.ParkingDetail.IndependentMapping = false }},
		{"interrupted", func(e *GroundEvidence) { e.ParkingDetail.Continuous = false }},
		{"hole", func(e *GroundEvidence) {
			e.Geometry.Nodes[4] = osmpbf.Node{ID: 4, Latitude: e.Site.Stop.At.Latitude, Longitude: e.Site.Stop.At.Longitude}
		}},
		{"conflict", func(e *GroundEvidence) { e.ConflictsClear = false }},
		{"another lot", func(e *GroundEvidence) { e.ParkingDetail.Surface.id++ }},
		{"old publication", func(e *GroundEvidence) { e.ParkingDetail.Site.Load.ID++ }},
		{"another zone", func(e *GroundEvidence) { e.ParkingDetail.Site.ZoneID++ }},
		{"other point", func(e *GroundEvidence) { e.ParkingDetail.Site.Stop.At = e.Site.Target }},
		{"unknown barrier", func(e *GroundEvidence) { e.Barriers = 0 }},
		{"terrain missing", func(e *GroundEvidence) { e.CompleteProfile = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			checks.Walk = nil
			checks.ground = func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
				e, err := sampleGround(ctx, s)
				r := sampleSurfaceRelation()
				delete(r.Tags, "area:highway")
				r.Tags["amenity"], r.Tags["parking"] = "parking", "surface"
				e.Surface, _ = GroundRelation(s.Load, r)
				e.Geometry.Relations[r.ID] = r
				e.ParkingDetail = &ParkingDetail{Site: s, Surface: e.Surface, IndependentMapping: true, Continuous: true}
				if tc.change != nil {
					tc.change(&e)
				}
				return e, err
			}
			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatalf("classifying: %v", err)
			}
			c := got[0].Candidate()
			pos, priced := c.Position()
			if tc.change != nil {
				if priced || c.Class() != AccessUncertain {
					t.Fatalf("ambiguous parking evidence yielded %v", c.Class())
				}
			} else if !priced || c.Class() != AccessDirectRoad || !c.Uncertainty().StoppingUnverified || pos.At != shops || pos.Feature.Kind != MappedServiceRoad || pos.DrivingWayID != b.road.Route.Legs[0].Edges[0].WayID {
				t.Fatalf("unexpected stop %+v", c)
			}
		})
	}
}
