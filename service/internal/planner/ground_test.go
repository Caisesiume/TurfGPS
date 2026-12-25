package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func sampleGround(_ context.Context, site GroundSite) (GroundEvidence, error) {
	surface, _ := GroundWay(site.Load, sampleSurfaceWay())
	return GroundEvidence{Site: site, Drivable: true, KnownSurface: true,
		Structures: StructuresClear, Barriers: BarriersClear, Surface: surface, Geometry: sampleGeometry(site), ConflictsClear: true,
		CompatibleTerrain: true, CompleteProfile: true}, nil
}

func directSiteFixture(t *testing.T) (DetourBase, AccessChecks) {
	t.Helper()
	b, checks := discoveryFixture(t, 1)
	target := northBy(b.road.direct.metres / 2)(shops)
	b.road.Zones[0] = corridor.Zone{ID: 1, Latitude: target.Latitude, Longitude: target.Longitude}
	return b, checks
}

func TestGroundEvidenceAtServiceStop(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*GroundEvidence)
		want   AccessClass
	}{
		{"shared surface", nil, AccessDirectRoad},
		{"relation", func(e *GroundEvidence) { e.Surface, _ = GroundRelation(e.Site.Load, sampleSurfaceRelation()) }, AccessDirectRoad},
		{"unresolved crossing", func(e *GroundEvidence) { e.Structures = 0; e.Barriers = BarrierBetween }, AccessUncertain},
		{"structure separation", func(e *GroundEvidence) { e.Structures = LevelsSeparated; e.Geometry = nil }, AccessParkAndWalk},
		{"barrier", func(e *GroundEvidence) { e.Barriers = BarrierBetween }, AccessParkAndWalk},
		{"unknown barrier", func(e *GroundEvidence) { e.Barriers = 0 }, AccessUncertain},
		{"unknown surface", func(e *GroundEvidence) { e.KnownSurface = false }, AccessUncertain},
		{"no driving", func(e *GroundEvidence) { e.Drivable = false }, AccessUncertain},
		{"point", func(e *GroundEvidence) { e.Surface.osmType = "n" }, AccessUncertain},
		{"no mapped feature", func(e *GroundEvidence) { e.Surface = GroundSurface{} }, AccessUncertain},
		{"surface from old load", func(e *GroundEvidence) { e.Surface.load.ID++ }, AccessUncertain},
		{"conflicting surfaces", func(e *GroundEvidence) { e.ConflictsClear = false }, AccessUncertain},
		{"gap", func(e *GroundEvidence) { e.Geometry = nil }, AccessUncertain},
		{"coarse cell", func(e *GroundEvidence) { e.SharedCellOnly = true }, AccessUncertain},
		{"partial terrain", func(e *GroundEvidence) { e.CompleteProfile = false; e.Barriers = BarrierBetween }, AccessUncertain},
		{"unknown terrain", func(e *GroundEvidence) { e.CompatibleTerrain = false }, AccessUncertain},
		{"other zone", func(e *GroundEvidence) { e.Site.ZoneID++ }, AccessUncertain},
		{"moved target", func(e *GroundEvidence) { e.Site.Target = shops }, AccessUncertain},
		{"other stop", func(e *GroundEvidence) { e.Site.Stop.At = e.Site.Target }, AccessUncertain},
		{"other way", func(e *GroundEvidence) { e.Site.Stop.DrivingWayID++ }, AccessUncertain},
		{"republished", func(e *GroundEvidence) { e.Site.Load.ID++ }, AccessUncertain},
		{"other digest", func(e *GroundEvidence) { e.Site.Load.SHA256 += "x"; e.Structures = LevelsSeparated }, AccessUncertain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			checks.ground = func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
				if s.Stop.At != shops || s.Stop.DrivingWayID != b.road.Route.Legs[0].Edges[0].WayID || s.Load != b.load || s.ZoneID != 1 || s.Target.Latitude != b.road.Zones[0].Latitude {
					t.Fatalf("wrong site %+v", s)
				}
				e, err := sampleGround(ctx, s)
				if tc.change != nil {
					tc.change(&e)
				}
				return e, err
			}
			walk := checks.Walk
			walked := false
			checks.Walk = func(ctx context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
				walked = true
				return walk(ctx, z, pos)
			}
			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatalf("classifying: %v", err)
			}
			c := got[0].Candidate()
			e, priced := c.Estimate()
			if c.Class() != tc.want || priced != (tc.want != AccessUncertain) || walked != (tc.want == AccessParkAndWalk) || (priced && !e.Stop().Uncertainty.StoppingUnverified) {
				t.Fatalf("class %v, priced %v, walked %v", c.Class(), priced, walked)
			}
		})
	}
}

func TestLegacyServicePublicationCannotProveGround(t *testing.T) {
	t.Parallel()
	for _, direct := range []bool{true, false} {
		b, checks := discoveryFixture(t, 1)
		if direct {
			b.road.Zones[0] = corridor.Zone{ID: 1, Latitude: shops.Latitude, Longitude: shops.Longitude}
			checks.Walk = nil // Uncertain level must not fall through to walking.
		}
		_, max := roadFixture(t)
		b.planner.markings = serviceSample{b.planner.markings, StoppingWayEvidence{
			Way:                osmpbf.Way{Tags: map[string]string{"highway": "service", "maxspeed": max}},
			ServiceRestriction: NoRestrictionRecorded,
		}}
		got, err := b.ClassifyAccess(t.Context(), checks)
		if err != nil || len(got) != 1 {
			t.Fatalf("classifying: %v", err)
		}
		c := got[0].Candidate()
		_, priced := c.Estimate()
		if direct && (priced || c.Class() != AccessUncertain) || !direct && (!priced || c.Class() != AccessParkAndWalk) {
			t.Fatalf("direct range %v, class %v, priced %v", direct, c.Class(), priced)
		}
	}
}

func TestGroundDoesNotOverrideTaggedWay(t *testing.T) {
	t.Parallel()
	for _, tag := range []string{"bridge", "tunnel", "layer", "level", "covered", "indoor", "location", "cutting", "embankment", "ele", "bridge:structure", "layer:forward"} {
		t.Run(tag, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			source := b.planner.markings.(roadSample)
			lookup := source.lookup
			source.lookup = func(ctx context.Context, l AccessLoad, id int64) (osmpbf.Way, error) {
				w, err := lookup(ctx, l, id)
				w.Tags[tag] = "yes"
				if tag == "layer" {
					w.Tags[tag] = "-1"
				}
				return w, err
			}
			b.planner.markings = source
			checks.Walk = nil
			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 || got[0].Candidate().Class() != AccessUncertain {
				t.Fatalf("tag %s: %v %v", tag, got, err)
			}
		})
	}
}

func TestGroundErrorAbortsEvaluation(t *testing.T) {
	t.Parallel()
	b, checks := directSiteFixture(t)
	unavailable := errors.New("terrain unavailable")
	checks.ground = func(context.Context, GroundSite) (GroundEvidence, error) { return GroundEvidence{}, unavailable }
	if got, err := b.ClassifyAccess(t.Context(), checks); got != nil || !errors.Is(err, unavailable) {
		t.Fatalf("got %v, %v", got, err)
	}
}
