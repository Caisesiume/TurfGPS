package planner

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// Synthetic approaches and crossing. The bridge ID from swarm.plan is a
// control for way identity, not a claim about the real bridge's accessibility.
func TestBarrierCrossing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		barrier BarrierResult
		levels  StructureResult
		routes  int
		want    AccessClass
	}{
		{"same bank", BarriersClear, StructuresClear, 0, AccessDirectRoad},
		{"incomplete coverage", 0, StructuresClear, 0, AccessUncertain},
		{"connected crossing", BarrierBetween, StructuresClear, 2, AccessParkAndWalk},
		{"different level", BarriersClear, LevelsSeparated, 2, AccessParkAndWalk},
		{"unproven return", BarrierBetween, StructuresClear, 2, AccessUncertain},
		{"different return way", BarrierBetween, StructuresClear, 2, AccessUncertain},
		{"blocked crossing", BarrierBetween, StructuresClear, 2, AccessExcluded},
		{"disconnected approach", BarrierBetween, StructuresClear, 1, 0},
		{"car gap", BarrierBetween, StructuresClear, 2, AccessExcluded},
		{"target gap", BarrierBetween, StructuresClear, 2, AccessExcluded},
		{"return gap", BarrierBetween, StructuresClear, 2, AccessExcluded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := directSiteFixture(t)
			z := b.road.Zones[0]
			target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
			checks.ground = func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
				e, err := sampleGround(ctx, s)
				e.Barriers, e.Structures = tc.barrier, tc.levels
				return e, err
			}
			const bridge = 44500665
			near, far := shops, target
			near.Longitude += 0.0001
			far.Longitude = near.Longitude
			road := b.road.Route.Legs[0].Edges[0].WayID
			full := []WalkSpan{{road, shops, near}, {bridge, near, far}, {44, far, target}}
			calls := 0
			b.planner.routing = walkEngine{b.planner.routing, func(a, d Point) (PedestrianPath, error) {
				calls++
				start, end := shops, target
				// Even matching outbound and return snaps can leave an unverified gap.
				if tc.name == "car gap" {
					start = northBy(0.01)(shops)
				}
				if tc.name == "target gap" {
					end = northBy(-0.01)(target)
				}
				edges := []Edge{{WayID: road, Shape: []Point{start, near}}, {WayID: bridge, Shape: []Point{near, far}}, {WayID: 44, Shape: []Point{far, end}}}
				if calls == 2 {
					if a != target || d != shops {
						t.Fatal(a, d)
					}
					slices.Reverse(edges)
					for _, e := range edges {
						slices.Reverse(e.Shape)
					}
					if tc.name == "different return way" {
						edges[1].WayID++
					}
					if tc.name == "return gap" {
						edges[2].Shape[1] = northBy(0.01)(shops)
					}
				} else if a != shops || d != target {
					t.Fatal(a, d)
				}
				if tc.name == "disconnected approach" {
					edges[1].Shape[0] = northBy(0.01)(near)
				}
				return PedestrianPath{a, d, edges}, nil
			}}
			store := measuredStore{}
			store.AccessMarkings = b.planner.markings
			store.footSource = func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
				ways := map[int64]osmpbf.Way{}
				for _, id := range ids {
					if tc.name == "unproven return" && calls == 2 && id == bridge {
						continue
					}
					tags := map[string]string{"highway": "footway"}
					if id == bridge {
						tags["bridge"] = "yes"
					}
					if id == road {
						tags["highway"] = "service"
					}
					ways[id] = osmpbf.Way{ID: id, Tags: tags}
				}
				return PedestrianWayBatch{Load: l, Ways: ways}, nil
			}
			store.distances = func(l AccessLoad, spans []WalkSpan) ([]float64, error) {
				if l != b.load || !slices.Equal(spans, full) {
					t.Fatal(l, spans)
				}
				return []float64{7, 6, 7}, nil
			}
			b.planner.markings = struct {
				measuredStore
				stoppingWays
			}{store, b.planner.markings.(stoppingWays)}
			checks.Walking.ConfiguredMPS = 1
			checks = checks.WithWalkTerrain(func(_ context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
				if (tc.want != AccessParkAndWalk && tc.name != "blocked crossing") || calls != 2 || s.Load != b.load || s.Stop.At != shops || s.Target != target || !slices.Equal(spans, full) {
					t.Fatal("unexpected terrain request", s, spans)
				}
				e := WalkTerrain{Site: s, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: true}
				if tc.name == "blocked crossing" {
					e.Barriers = BarrierBetween
				}
				for _, span := range full {
					g := &GroundGrade{s.Load, span, "synthetic survey", new(float64), new(float64)}
					e.Samples = append(e.Samples, WalkSample{span, g, "paved"})
				}
				return e, nil
			})
			got, err := b.ClassifyAccess(t.Context(), checks)
			if tc.name == "disconnected approach" {
				if !errors.Is(err, ErrAccessUnchecked) || got != nil || calls != tc.routes {
					t.Fatal(got, err, calls)
				}
				return
			}
			if err != nil || len(got) != 1 {
				t.Fatal(len(got), err)
			}
			c := got[0].Candidate()
			price, priced := c.Estimate()
			walk, measured := c.MeasuredWalk()
			_, fallback := c.FallbackWalk()
			if calls != tc.routes || c.Class() != tc.want || priced != (tc.want == AccessDirectRoad || tc.want == AccessParkAndWalk) || measured != (tc.want == AccessParkAndWalk) || fallback {
				t.Fatalf("class %v want %v, routes %d, priced %v, measured %v, fallback %v", c.Class(), tc.want, calls, priced, measured, fallback)
			}
			if measured && (walk.OutboundMetres != 20 || walk.RoundTrip != 40*time.Second || price.Stop().Time != time.Minute+walk.RoundTrip) {
				t.Fatal(walk, price.Stop())
			}
		})
	}
}
