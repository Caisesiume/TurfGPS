package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type measuredStore struct {
	walkStore
	distances func(AccessLoad, []WalkSpan) ([]float64, error)
}

func (s measuredStore) WalkingDistances(_ context.Context, l AccessLoad, p []WalkSpan) ([]float64, error) {
	return s.distances(l, p)
}

func TestRoutedWalkProfile(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{
		"supported", "barred", "wrong way back", "different return", "snapped", "disconnected",
		"unknown surface", "missing level", "barrier", "area unknown", "no permission to drive",
		"missing sample", "partial profile", "wrong site", "reloaded", "wrong span", "reordered",
		"nonfinite", "no rise", "step", "steep", "steep despite missing", "steep after gap",
		"unverified jump", "unverified flat",
		"no ground", "wrong ground load", "wrong ground span", "steep after unverified",
		"over limit", "terrain failure", "distance failure", "missing distance", "bad distance", "cancel",
		"other barrier", "other level", "reordered barrier", "incomplete barrier", "separated", "barrier without heights",
	} {
		t.Run(tc, func(t *testing.T) {
			b, checks := chainFixture(t, 1)
			z := b.road.Zones[0]
			target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
			mid := northBy(testDirectTolerance(t).metres)(shops)
			want := []WalkSpan{{42, shops, mid}, {42, mid, target}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			failure := errors.New("source unavailable")
			b.planner.routing = walkEngine{b.planner.routing, func(a, d Point) (PedestrianPath, error) {
				p := PedestrianPath{RequestedFrom: a, RequestedTo: d, Edges: []Edge{{WayID: 42, Shape: []Point{a, mid, d}}}}
				if a == target {
					p.Edges = []Edge{{WayID: 42, Shape: []Point{a, mid}}, {WayID: 42, Shape: []Point{mid, d}}}
					switch tc {
					case "wrong way back":
						p.Edges[1].WayID = 43
					case "different return":
						p.Edges[0].Shape[1] = northBy(1)(mid)
						p.Edges[1].Shape[0] = p.Edges[0].Shape[1]
					case "snapped":
						p.Edges[0].Shape[0] = northBy(1)(target)
					}
				} else if tc == "snapped" {
					p.Edges[0].Shape[2] = northBy(1)(target)
				}
				return p, nil
			}}
			store := measuredStore{}
			store.AccessMarkings = b.planner.markings
			store.footSource = func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
				ways := map[int64]osmpbf.Way{}
				for _, id := range ids {
					tags := map[string]string{"highway": "path"}
					if tc == "barred" {
						tags["access"] = "private"
					}
					ways[id] = osmpbf.Way{ID: id, Tags: tags}
				}
				return PedestrianWayBatch{Load: l, Ways: ways}, nil
			}
			store.distances = func(l AccessLoad, spans []WalkSpan) ([]float64, error) {
				if l != b.load || !slices.Equal(spans, want) {
					t.Fatal(l, spans)
				}
				switch tc {
				case "distance failure":
					return nil, failure
				case "bad distance":
					return []float64{8, math.Inf(1)}, nil
				case "missing distance":
					return []float64{8}, nil
				}
				return []float64{8, 12}, nil
			}
			b.planner.markings = store
			called := false
			checks = checks.WithWalkTerrain(func(_ context.Context, site GroundSite, spans []WalkSpan) (WalkTerrain, error) {
				called = true
				if site.Load != b.load || site.ZoneID != z.ID || site.Stop.At != shops || site.Target != target || !slices.Equal(spans, want) {
					t.Fatal(site, spans)
				}
				low, high := 0.0, 2.0
				e := WalkTerrain{Site: site, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: true,
					Samples: []WalkSample{
						{spans[0], &GroundGrade{site.Load, spans[0], "survey/1", &low, &high}, "gravel"},
						{spans[1], &GroundGrade{site.Load, spans[1], "survey/2", &high, &low}, "paved"},
					}}
				switch tc {
				case "unverified jump", "unverified flat", "wrong ground load", "wrong ground span":
					high = 13
					for _, s := range e.Samples {
						switch tc {
						case "wrong ground load":
							s.Ground.Load.ID++
						case "wrong ground span":
							s.Ground.Span.WayID++
						default:
							s.Ground.Source = " "
						}
					}
					if tc == "unverified flat" {
						high = low
					}
				case "no ground":
					e.Samples[1].Ground = nil
				case "steep after unverified":
					e.Samples[0].Ground = nil
					high = 13
				case "disconnected":
					e.Connected = false
				case "unknown surface":
					e.Samples[1].Surface = ""
				case "missing level":
					e.Structures = 0
				case "barrier":
					e.Barriers = BarrierBetween
				case "other barrier", "other level":
					other := northBy(1)(mid)
					e.Samples[0].Span = WalkSpan{43, shops, other}
					e.Samples[1].Span = WalkSpan{43, other, target}
					if tc == "other barrier" {
						e.Barriers = BarrierBetween
					} else {
						e.Structures = LevelsSeparated
					}
				case "reordered barrier":
					slices.Reverse(e.Samples)
					e.Barriers = BarrierBetween
				case "incomplete barrier":
					e.Samples = e.Samples[1:]
					e.Barriers = BarrierBetween
				case "separated":
					e.Structures = LevelsSeparated
				case "barrier without heights":
					e.Samples[1].Ground = nil
					e.Barriers = BarrierBetween
				case "area unknown":
					e.AreasClear = false
				case "no permission to drive":
					e.Drivable = false
				case "missing sample":
					e.Samples = e.Samples[:1]
				case "partial profile":
					e.CompleteProfile = false
				case "wrong site":
					e.Site.ZoneID++
				case "reloaded":
					e.Site.Load.ID++
				case "wrong span":
					spans[1].WayID++
					e.Samples[1].Span = spans[1]
				case "reordered":
					slices.Reverse(e.Samples)
				case "nonfinite":
					low = math.NaN()
				case "no rise":
					e.Samples[1].Ground.EndMetres = nil
				case "step":
					e.Samples[1].Ground.StartMetres = &low
				case "steep":
					high = 9
				case "steep despite missing":
					high = 9
					e.Samples = e.Samples[:1]
				case "steep after gap":
					high = 13
					e.Samples = e.Samples[1:]
				case "terrain failure":
					return e, failure
				case "cancel":
					cancel()
				}
				return e, nil
			})
			if tc == "over limit" {
				b.road.maximumWalk, _ = NewWalkingLimit(19)
			}
			var surfaces []string
			checks.Walking.SegmentMPS = func(_ float64, grade float64, s string) float64 {
				surfaces = append(surfaces, s)
				if grade > 0 {
					return 1
				}
				return 2
			}
			got, err := b.ClassifyAccess(ctx, checks)
			switch tc {
			case "terrain failure", "distance failure", "missing distance", "bad distance", "cancel":
				cause := ErrAccessUnchecked
				if tc == "cancel" {
					cause = context.Canceled
				}
				if tc == "terrain failure" || tc == "distance failure" {
					cause = failure
				}
				if got != nil || !errors.Is(err, cause) {
					t.Fatal(got, err)
				}
				return
			case "snapped", "wrong way back", "different return", "barred":
				if called {
					t.Fatal("unverified walk reached terrain provider")
				}
			}
			if err != nil || len(got) != 1 {
				t.Fatal(got, err)
			}
			c := got[0].Candidate()
			price, priced := c.Estimate()
			_, fallback := c.FallbackWalk()
			switch tc {
			case "supported":
				walk, ok := c.MeasuredWalk()
				if !ok || !priced || walk.RoundTrip != 30*time.Second || walk.OutboundMetres != 20 || walk.GainMetres != 4 || price.stop.Time != 90*time.Second || !slices.Equal(surfaces, []string{"gravel", "paved", "paved", "gravel"}) {
					t.Fatalf("walk %+v stop %+v surfaces %v", walk, price, surfaces)
				}
				return
			case "other barrier", "other level", "reordered barrier", "incomplete barrier", "unverified jump", "unverified flat",
				"no ground", "wrong ground load", "wrong ground span":
				if c.Class() != AccessUncertain {
					t.Fatal(c.Class())
				}
			case "steep", "steep despite missing", "steep after gap", "steep after unverified", "barrier", "barred", "snapped", "over limit", "separated", "barrier without heights":
				if c.Class() != AccessExcluded {
					t.Fatal(c.Class())
				}
			}
			if priced || fallback || c.Class() == AccessParkAndWalk {
				t.Fatalf("unsupported price %+v", c)
			}
		})
	}
}
