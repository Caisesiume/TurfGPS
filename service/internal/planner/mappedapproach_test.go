package planner

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type approachProvider struct {
	check CheckWalkTerrain
	read  func(GroundSite) ([]MappedApproach, error)
}

func (p approachProvider) CheckWalkTerrain(ctx context.Context, site GroundSite, spans []WalkSpan) (WalkTerrain, error) {
	return p.check(ctx, site, spans)
}

func (p approachProvider) MappedApproaches(_ context.Context, s GroundSite) ([]MappedApproach, error) {
	return p.read(s)
}

func TestMappedApproaches(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"both", "car only", "zone only", "private return", "missing return", "wrong return", "stale", "wrong site", "different core", "ambiguous", "missing", "gap", "steep", "unverified", "failed"} {
		t.Run(tc, func(t *testing.T) {
			b, checks := chainFixture(t, 1)
			z := b.road.Zones[0]
			target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
			mid := northBy(testDirectTolerance(t).metres)(shops)
			near := northBy(testDirectTolerance(t).metres * 2)(shops)
			full := []WalkSpan{{42, shops, mid}, {43, mid, near}, {44, near, target}}
			core := full[1:2]
			if tc == "car only" {
				core = full[1:]
			}
			if tc == "zone only" {
				core = full[:2]
			}
			reverse := func(path []WalkSpan) []WalkSpan {
				var out []WalkSpan
				for i := len(path) - 1; i >= 0; i-- {
					s := path[i]
					out = append(out, WalkSpan{s.WayID, s.To, s.From})
				}
				return out
			}
			b.planner.routing = walkEngine{b.planner.routing, func(a, d Point) (PedestrianPath, error) {
				path := core
				if a == target {
					path = reverse(core)
				}
				var edges []Edge
				for _, s := range path {
					edges = append(edges, Edge{WayID: s.WayID, Shape: []Point{s.From, s.To}})
				}
				return PedestrianPath{a, d, edges}, nil
			}}
			store := measuredStore{}
			store.AccessMarkings = b.planner.markings
			store.footSource = func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
				ways := map[int64]osmpbf.Way{}
				for _, id := range ids {
					tags := map[string]string{"highway": "footway"}
					if tc == "private return" && id == 44 && ids[0] == 44 {
						tags["foot"] = "no"
					}
					ways[id] = osmpbf.Way{ID: id, Tags: tags}
				}
				return PedestrianWayBatch{Load: l, Ways: ways}, nil
			}
			store.distances = func(l AccessLoad, spans []WalkSpan) ([]float64, error) {
				if l != b.load || !slices.Equal(spans, full) {
					t.Fatal(l, spans)
				}
				return []float64{2, 7, 3}, nil
			}
			b.planner.markings = store
			called := false
			p := approachProvider{}
			p.read = func(site GroundSite) ([]MappedApproach, error) {
				a := MappedApproach{Site: site, Outbound: slices.Clone(full), Return: reverse(full)}
				switch tc {
				case "missing return":
					a.Return = nil
				case "wrong return":
					a.Return[0].WayID++
				case "wrong site":
					a.Site.ZoneID++
				case "stale":
					a.Site.Load.ID++
				case "different core":
					a.Outbound[1].WayID++
					a.Return = reverse(a.Outbound)
				case "gap":
					a.Outbound[1].From = northBy(0.01)(mid)
					a.Return = reverse(a.Outbound)
				case "ambiguous":
					return []MappedApproach{a, a}, nil
				case "missing":
					return nil, nil
				case "failed":
					return nil, errors.New("source failure")
				}
				return []MappedApproach{a}, nil
			}
			p.check = func(_ context.Context, site GroundSite, spans []WalkSpan) (WalkTerrain, error) {
				called = true
				if !slices.Equal(spans, full) {
					t.Fatal(spans)
				}
				e := WalkTerrain{Site: site, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: true}
				for i, s := range spans {
					g := &GroundGrade{site.Load, s, "survey", new(float64), new(float64)}
					if i == 2 && tc == "steep" {
						*g.EndMetres = 50
					}
					if i == 0 && tc == "unverified" {
						g = nil
					}
					e.Samples = append(e.Samples, WalkSample{s, g, "stone"})
				}
				return e, nil
			}
			checks.Walking.SegmentMPS = func(float64, float64, string) float64 { return 1 }
			got, err := b.ClassifyAccess(t.Context(), checks.WithMappedApproaches(p))
			if tc == "failed" {
				if !errors.Is(err, ErrAccessUnchecked) || got != nil {
					t.Fatal(got, err)
				}
				return
			}
			if err != nil || len(got) != 1 {
				t.Fatal(got, err)
			}
			c := got[0].Candidate()
			price, priced := c.Estimate()
			walk, measured := c.MeasuredWalk()
			switch tc {
			case "both", "car only", "zone only":
				if !called || !priced || !measured || walk.OutboundMetres != 12 || walk.RoundTrip != 24*time.Second || price.stop.Time != 84*time.Second {
					t.Fatal(c.Class(), walk, price)
				}
			case "unverified":
				if !called || priced || measured || c.Class() != AccessUncertain {
					t.Fatal(c.Class())
				}
			default:
				if called != (tc == "steep") || priced || measured || c.Class() != AccessExcluded {
					t.Fatal(c.Class(), called)
				}
			}
		})
	}
}
