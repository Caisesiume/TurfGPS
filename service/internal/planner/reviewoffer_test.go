package planner

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func reviewCandidate(t *testing.T, b DetourBase, checks AccessChecks) DetourCandidate {
	t.Helper()
	got, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 1 {
		t.Fatalf("classification: %v, %v", got, err)
	}
	return got[0]
}

func withWeakReviewTerrain(t *testing.T, checks AccessChecks) AccessChecks {
	t.Helper()
	checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
		t.Fatal("reserve reached pricing")
		return Stop{}, nil
	}
	return checks.WithRouteServiceStops(func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
		g, err := sampleGround(ctx, s)
		g.CompleteProfile = false
		return g, err
	})
}

// Even a placement-only result would leak a restricted point into review.
func requireReviewWithheld(t *testing.T, b DetourBase, c DetourCandidate) {
	t.Helper()
	for _, use := range []ReviewUse{ReviewReplacement, ReviewReserve} {
		if got, err := b.CheckReviewAccess(t.Context(), c, use); got != OfferWithheld {
			t.Fatalf("use %d: got %v, %v", use, got, err)
		}
	}
}

func TestCheckReviewAccessParking(t *testing.T) {
	t.Parallel()
	for _, pool := range []struct {
		name  string
		use   ReviewUse
		class AccessClass
	}{
		{"replacement", ReviewReplacement, AccessDirectRoad},
		{"reserve", ReviewReserve, AccessUncertain},
	} {
		t.Run(pool.name, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			way := b.road.Route.Legs[0].Edges[0].WayID
			_, max := roadFixture(t)
			node := ParkingNode{ID: 777, At: shops, SiteChecked: true, Restriction: NoRestrictionRecorded}
			// The service road could independently qualify if the parking node disappeared.
			w := StoppingWayEvidence{Way: osmpbf.Way{ID: way, Tags: map[string]string{"highway": "service", "maxspeed": max}},
				LevelTagsComplete: true, ServiceRestriction: NoRestrictionRecorded, ParkingNodes: []ParkingNode{node}}
			source := parkingDiscoverySource{serviceSample{b.planner.markings, w}, b.load}
			b.planner.markings = source
			car := DrivingStop{At: shops, WayID: way, NodeID: node.ID, JoinedWays: []int64{way, way + 1}}
			b.road.resolve = func(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
				if pos.At != shops || pos.DrivingWayID != way || pos.Feature.Kind != MappedParking || pos.Feature.OSMID != node.ID {
					t.Fatalf("unexpected car position %+v", pos)
				}
				copy := car
				return &copy, nil
			}
			if pool.use == ReviewReserve {
				checks = withWeakReviewTerrain(t, checks)
			}
			c := reviewCandidate(t, b, checks)
			candidate := c.Candidate()
			_, assessed := candidate.Confidence()
			if candidate.Class() != pool.class || !assessed {
				t.Fatalf("unexpected classification %+v", candidate)
			}
			for _, use := range []ReviewUse{0, ReviewReplacement, ReviewReserve, 255} {
				want := OfferWithheld
				if use == pool.use {
					want = OfferEligible
				}
				if got, err := b.CheckReviewAccess(t.Context(), c, use); got != want || (want == OfferEligible && err != nil) {
					t.Fatalf("use %d: got %v, %v, want %v", use, got, err, want)
				}
			}
			e, priced := c.Candidate().Estimate()
			_, located := c.Candidate().Position()
			if priced != (pool.use == ReviewReplacement) || located != priced || priced && !e.Stop().Uncertainty.StoppingUnverified {
				t.Fatalf("price, position or warning changed: %+v", c.Candidate())
			}

			other, _ := directSiteFixture(t)
			requireReviewWithheld(t, other, c)
			requireReviewWithheld(t, b, DetourCandidate{})
			stale := b
			stale.load.ID++
			if got, err := stale.CheckReviewAccess(t.Context(), c, pool.use); got != OfferWithheld || !errors.Is(err, ErrExtractMismatch) {
				t.Fatalf("stale load: %v, %v", got, err)
			}

			for _, tc := range []struct {
				name   string
				change func(*parkingDiscoverySource)
			}{
				{"marked site", func(s *parkingDiscoverySource) { s.evidence.ParkingNodes[0].NamedByMarkedSite = true }},
				{"unchecked site", func(s *parkingDiscoverySource) { s.evidence.ParkingNodes[0].SiteChecked = false }},
				{"placement only", func(s *parkingDiscoverySource) { s.evidence.ParkingNodes[0].Restriction = RestrictionRecorded }},
				{"different parking", func(s *parkingDiscoverySource) { s.evidence.ParkingNodes[0].ID++ }},
				{"service fallback", func(s *parkingDiscoverySource) { s.evidence.ParkingNodes = nil }},
				{"marked approach", func(s *parkingDiscoverySource) { s.AccessMarkings = &tableFake{areas: map[int64]bool{way: true}} }},
			} {
				t.Run(tc.name, func(t *testing.T) {
					changed := source
					changed.evidence.ParkingNodes = []ParkingNode{node}
					tc.change(&changed)
					b.planner.markings = changed
					defer func() { b.planner.markings = source }()
					requireReviewWithheld(t, b, c)
				})
			}
			car.NodeID++
			requireReviewWithheld(t, b, c)
			car.NodeID = node.ID
			car.At.Latitude = math.Nextafter(shops.Latitude, 90)
			requireReviewWithheld(t, b, c)
			car.At = shops
			b.road.Route.Legs[0].Edges[0].WayID++
			requireReviewWithheld(t, b, c)
		})
	}
}

func TestCheckReviewAccessMissingEvidence(t *testing.T) {
	t.Parallel()
	for _, reason := range []string{"missing car", "wrong way", "excluded", "caller supplied"} {
		t.Run(reason, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			switch reason {
			case "missing car":
				b.road.resolve = func(context.Context, StoppingPosition) (*DrivingStop, error) { return nil, nil }
			case "wrong way":
				b.road.resolve = func(_ context.Context, p StoppingPosition) (*DrivingStop, error) {
					return &DrivingStop{At: p.At, WayID: p.DrivingWayID + 1}, nil
				}
			case "excluded":
				checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
			case "caller supplied":
				b, checks = chainFixture(t, 1)
			}
			c := reviewCandidate(t, b, checks)
			_, priced := c.Candidate().Estimate()
			if priced != (reason == "caller supplied") || (reason == "excluded" && c.Candidate().Class() != AccessExcluded) {
				t.Fatalf("premise: %+v", c.Candidate())
			}
			requireReviewWithheld(t, b, c)
		})
	}
}

func TestCheckReviewAccessComposite(t *testing.T) {
	t.Parallel()
	b, checks := discoveryFixture(t, 2)
	evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) { return verifiedLink(a, z), nil }, testTimings, nil, false)
	got, err := evaluate(t.Context(), b)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	e, ok := got[0].Candidate().Estimate()
	if !ok || len(e.Stop().ZoneIDs()) != 2 {
		t.Fatal("expected a priced shared walk")
	}
	requireReviewWithheld(t, b, got[0])
}

func TestCheckReviewAccessReloadDuringLookup(t *testing.T) {
	t.Parallel()
	b, checks := directSiteFixture(t)
	c := reviewCandidate(t, b, withWeakReviewTerrain(t, checks))
	if got, err := b.CheckReviewAccess(t.Context(), c, ReviewReserve); got != OfferEligible || err != nil {
		t.Fatal(got, err)
	}
	source := &changedPublication{roadSample: b.planner.markings.(roadSample), current: b.load}
	lookup := source.lookup
	source.lookup = func(ctx context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
		source.current.ID++
		return lookup(ctx, load, id)
	}
	b.planner.markings = source
	if got, err := b.CheckReviewAccess(t.Context(), c, ReviewReserve); got != OfferWithheld || !errors.Is(err, ErrExtractMismatch) || source.current == b.load {
		t.Fatalf("reload: %v, %v", got, err)
	}
}

func TestCheckReviewAccessReserveNeverCompetes(t *testing.T) {
	t.Parallel()
	fixture, checks := directSiteFixture(t)
	p, req := presentationFixture(t, nil, fixture.Promotion().Zones, nil)
	p.markings, p.stopping, p.direct = fixture.planner.markings, fixture.road.stopping, fixture.road.direct
	checks = withWeakReviewTerrain(t, checks)
	checked, shown := false, false
	evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		cs, err := b.ClassifyAccess(ctx, checks)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			if got, err := b.CheckReviewAccess(ctx, c, ReviewReserve); got != OfferEligible || err != nil {
				t.Fatal(got, err)
			}
			checked = true
		}
		return cs, nil
	}
	value := func(id int32) (float64, error) { t.Fatalf("reserve %d scored", id); return 0, nil }
	err := p.PresentRecommendations(t.Context(), req, nil, evaluate, value, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, a := range offers {
			shown = true
			if len(a.Stops) != 0 {
				t.Fatal("reserve appeared as a recommendation")
			}
		}
		return nil
	}})
	if err != nil || !checked || !shown {
		t.Fatalf("checked=%v shown=%v err=%v", checked, shown, err)
	}
}
