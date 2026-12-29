package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestReserveTraversalDirect(t *testing.T) {
	b, checks := directSiteFixture(t)
	weak := reviewCandidate(t, b, withWeakReviewTerrain(t, checks))
	if got, err := b.CheckReviewAccess(t.Context(), weak, ReviewReserve); err != nil || got != OfferEligible {
		t.Fatalf("access prerequisite: %v %v", got, err)
	}
	if weak.Candidate().reserveTraversalOK() || reviewCandidate(t, b, checks).Candidate().reserveTraversalOK() {
		t.Fatal("incomplete ground or priced direct stop admitted as reserve")
	}
}

type reserveWalkStore struct {
	measuredStore
	stoppingWays
}

func TestReserveTraversalWalk(t *testing.T) {
	for _, tc := range []string{"complete", "production", "callback only", "return barred", "return different", "area unknown", "partial", "steep", "distance", "gain", "gradient", "excluded"} {
		t.Run(tc, func(t *testing.T) {
			b, checks := discoveryFixture(t, 1)
			way := b.road.Route.Legs[0].Edges[0].WayID
			b.planner.routing = walkEngine{b.planner.routing, func(a, d Point) (PedestrianPath, error) {
				id := way
				if tc == "return different" && d == shops {
					id++
				}
				return PedestrianPath{RequestedFrom: a, RequestedTo: d, Edges: []Edge{{WayID: id, Shape: []Point{a, d}}}}, nil
			}}
			reads := 0
			store := reserveWalkStore{stoppingWays: b.planner.markings.(stoppingWays)}
			store.AccessMarkings = b.planner.markings
			store.footSource = func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
				reads++
				tags := map[string]string{"highway": "service"}
				if tc == "return barred" && reads == 2 {
					tags["foot"] = "no"
				}
				id := ids[0]
				return PedestrianWayBatch{Load: l, Ways: map[int64]osmpbf.Way{id: {ID: id, Tags: tags}}}, nil
			}
			store.distances = func(AccessLoad, []WalkSpan) ([]float64, error) { return []float64{20}, nil }
			b.planner.markings = store
			terrain := func(_ context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
				low, high := 0., 2.
				if tc == "steep" {
					high = 200
				}
				return WalkTerrain{Site: s, Drivable: true, Connected: true, AreasClear: tc != "area unknown", Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: tc != "partial",
					Samples: []WalkSample{{spans[0], &GroundGrade{s.Load, spans[0], "survey", &high, &low}, "paved"}}}, nil
			}
			limit, _ := NewWalkingLimit(20)
			switch tc {
			case "distance":
				limit, _ = NewWalkingLimit(19)
			case "gain":
				limit, _ = limit.WithMaximumGain(1)
			case "gradient":
				limit, _ = limit.WithMaximumGradient(.09)
			case "excluded":
				checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
			}
			b.road.maximumWalk = limit
			if tc == "production" {
				c := reviewCandidate(t, b, checks.WithWalkTerrain(terrain)).Candidate()
				if c.Class() != AccessParkAndWalk || c.reserveTraversalOK() {
					t.Fatal("complete routed walk must remain a regular walk", c.Class())
				}
				return
			}
			checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
				t.Fatal("priced reserve")
				return Stop{}, nil
			}
			// Only the test supplies independent uncertainty after both routes were checked.
			route := b.routedWalk(terrain, nil)
			checks.Walk = func(ctx context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
				if tc == "callback only" {
					v := supportedAccess(z, pos, AccessParkAndWalk)
					v.Class = AccessUncertain
					return []AccessValidation{v}, nil
				}
				paths, err := route(ctx, z, pos)
				for i := range paths {
					paths[i].Class = AccessUncertain
				}
				return paths, err
			}
			c := reviewCandidate(t, b, checks).Candidate()
			if c.reserveTraversalOK() != (tc == "complete") {
				t.Fatalf("class %v, walk %+v, traversal %v", c.Class(), c.walk, c.reserveTraversalOK())
			}
			if tc != "complete" {
				return
			}
			for name, change := range map[string]func(*ClassifiedCandidate){
				"visit":       func(c *ClassifiedCandidate) { c.routeIndex++ },
				"zone":        func(c *ClassifiedCandidate) { c.zone.ID++ },
				"target":      func(c *ClassifiedCandidate) { c.zone.Latitude++ },
				"feature":     func(c *ClassifiedCandidate) { c.reviewPosition.Feature.OSMID++; c.identified = c.reviewPosition },
				"stop":        func(c *ClassifiedCandidate) { c.reviewPosition.At.Latitude++; c.identified = c.reviewPosition },
				"measurement": func(c *ClassifiedCandidate) { c.walk.GainMetres++ },
			} {
				other := c
				change(&other)
				if other.reserveTraversalOK() {
					t.Error("proof reused for changed", name)
				}
			}
		})
	}
}
