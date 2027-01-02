package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type walkEngine struct {
	RoutingProvider
	path func(Point, Point) (PedestrianPath, error)
}

func (r walkEngine) PedestrianPath(_ context.Context, a, b Point) (PedestrianPath, error) {
	return r.path(a, b)
}

type walkStore struct {
	AccessMarkings
	footSource
}

func TestRoutedWalkAdmission(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"open", "outbound private", "return barred", "missing", "changed", "gap", "cancel", "store failure", "router failure", "bad request", "broken", "collapsed", "absent router", "absent source"} {
		t.Run(tc, func(t *testing.T) {
			b, checks := chainFixture(t, 1)
			z := b.road.Zones[0]
			target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls, reads := 0, 0
			failure := errors.New("unavailable")
			buffer := []Edge{{Shape: make([]Point, 2)}}
			if tc != "absent router" {
				b.planner.routing = walkEngine{b.planner.routing, func(a, d Point) (PedestrianPath, error) {
					calls++
					if calls == 1 && (a != shops || d != target) || calls == 2 && (a != target || d != shops) {
						t.Fatalf("route %d %v to %v", calls, a, d)
					}
					buffer[0].WayID = int64(calls)
					buffer[0].Shape[0], buffer[0].Shape[1] = a, d
					p := PedestrianPath{a, d, buffer}
					if calls == 2 {
						switch tc {
						case "router failure":
							return p, failure
						case "bad request":
							p.RequestedFrom = shops
						case "gap":
							buffer[0].Shape[1] = northBy(1)(shops)
						case "broken":
							p.Edges = append(buffer, Edge{WayID: 3, Shape: []Point{target, shops}})
						case "collapsed":
							buffer[0].Shape[1] = a
						}
					}
					return p, nil
				}}
			}
			if tc != "absent source" {
				b.planner.markings = walkStore{b.planner.markings, func(_ context.Context, l AccessLoad, ids []int64) (PedestrianWayBatch, error) {
					reads++
					if l != b.load || len(ids) != 1 || ids[0] != int64(reads) {
						t.Fatal(l, ids)
					}
					id := ids[0]
					tags := map[string]string{"highway": "footway", "surface": "asphalt"}
					batch := PedestrianWayBatch{Load: l, Ways: map[int64]osmpbf.Way{id: {ID: id, Tags: tags}}}
					if tc == "outbound private" && reads == 1 {
						tags["access"] = "private"
					}
					if reads == 2 {
						switch tc {
						case "return barred":
							tags["foot"] = "no"
						case "missing":
							batch.Ways = nil
						case "changed":
							batch.Load.ID++
						case "cancel":
							cancel()
						case "store failure":
							return batch, failure
						}
					}
					return batch, nil
				}}
			}
			walk := checks.Walk
			checks = checks.WithPedestrianRoutes()
			checks.Walk = walk // a synthetic pass must never bypass the bound walk
			if _, err := b.Promotion().ClassifyAccess(ctx, checks); !errors.Is(err, ErrAccessUnchecked) {
				t.Fatal(err)
			}
			got, err := b.ClassifyAccess(ctx, checks)
			want := AccessUncertain
			switch tc {
			case "outbound private", "return barred", "gap":
				want = AccessExcluded
			case "missing", "open":
			default:
				cause := ErrAccessUnchecked
				if tc == "cancel" {
					cause = context.Canceled
				}
				if tc == "store failure" || tc == "router failure" {
					cause = failure
				}
				if got != nil || !errors.Is(err, cause) {
					t.Fatal(got, err)
				}
				return
			}
			if err != nil || len(got) != 1 || calls != 2 || reads != 2 {
				t.Fatal(got, err, calls, reads)
			}
			c := got[0].Candidate()
			_, measured := c.MeasuredWalk()
			_, priced := c.Estimate()
			_, fallback := c.FallbackWalk()
			if c.Class() != want || measured || priced || fallback {
				t.Fatalf("unexpected walk %+v", c)
			}
		})
	}
}

func TestTraceWalkDirection(t *testing.T) {
	for i, direction := range []string{"outbound", "return"} {
		t.Run(direction, func(t *testing.T) {
			failure := errors.New("trace refused")
			calls, reads := 0, 0
			router := walkEngine{path: func(a, b Point) (PedestrianPath, error) {
				calls++
				p := PedestrianPath{a, b, []Edge{{WayID: 1, Shape: []Point{a, b}}}}
				if calls == i+1 {
					return p, failure
				}
				return p, nil
			}}
			source := footSource(func(_ context.Context, l AccessLoad, _ []int64) (PedestrianWayBatch, error) {
				reads++
				return PedestrianWayBatch{Load: l}, nil
			})
			got, err := TraceWalk(t.Context(), router, source, AccessLoad{ID: 1, SHA256: "test"}, shops, northBy(1)(shops))
			if calls != i+1 || reads != i || got.Outbound.Edges != nil || got.Return.Edges != nil || got.Ways != nil ||
				!errors.Is(err, ErrAccessUnchecked) || !errors.Is(err, failure) ||
				err.Error() != ErrAccessUnchecked.Error()+": "+direction+" walking route: trace refused" {
				t.Fatalf("%d routes, %d reads, error %v", calls, reads, err)
			}
		})
	}
}
