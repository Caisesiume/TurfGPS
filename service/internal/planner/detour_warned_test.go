package planner

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The provider finds a different, clear approach when asked for the stop.
// Both independent PlanLeg calls succeed, but the drive changes.
type splitDetourRouter struct {
	*network
}

func (r splitDetourRouter) Route(ctx context.Context, from, to Point, avoid []Point) (Route, error) {
	if from != shops && to != shops {
		return r.network.Route(ctx, from, to, avoid)
	}
	way := int64(1)
	if from == shops {
		way = 2
	}
	return Route{Edges: lineOf(from, to, []int64{way}), Duration: time.Minute}, nil
}

type detourTraceTable struct {
	*tableFake
	trace func(AccessLoad, [][]Edge) ([][]SourceSpan, error)
}

func (m detourTraceTable) WarnedTrace(_ context.Context, load AccessLoad, drives [][]Edge) ([][]SourceSpan, error) {
	return m.trace(load, drives)
}

func TestDetourCostWarnedSource(t *testing.T) {
	for _, tc := range []struct {
		name                           string
		clean, missing, stale, blocked bool
		wantCalls                      int
	}{
		{name: "different approach", wantCalls: 1},
		{name: "missing source", missing: true},
		{name: "different publication", stale: true},
		{name: "independently refused approach", blocked: true},
		{name: "clean ordinary", clean: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := &tableFake{}
			if !tc.clean {
				table.barriers = barrierOn(9)
			}
			if tc.blocked {
				table.barriers = barrierOn(9, 1)
			}
			engine := splitDetourRouter{&network{table: table, connections: [][]int64{{9, 2}}}}
			p, req := detourPlanner(t, engine)
			if err := AvoidUpTo(3)(p); err != nil {
				t.Fatal(err)
			}
			p.markings = table
			calls := 0
			if !tc.missing {
				p.markings = detourTraceTable{table, func(load AccessLoad, drives [][]Edge) ([][]SourceSpan, error) {
					calls++
					if load != (AccessLoad{ID: 1, SHA256: testExtract}) || len(drives) != 3 ||
						len(drives[0]) != 2 || drives[0][0].WayID != 9 || drives[0][1].WayID != 2 ||
						len(drives[1]) != 1 || drives[1][0].WayID != 1 ||
						len(drives[2]) != 1 || drives[2][0].WayID != 2 {
						t.Fatalf("trace input %v %v", load, drives)
					}
					end := SourceSpan{WayID: 2, A: 5, B: 6, To: 1}
					return [][]SourceSpan{
						{{WayID: 9, A: 3, B: 50, GateB: true, To: 1}, {WayID: 9, Segment: 1, A: 50, B: 5, GateA: true, To: 1}, end},
						{{WayID: 1, A: 3, B: 5, To: 1}},
						{end},
					}, nil
				}}
			}
			bases, err := p.DetourBases(t.Context(), req, nil)
			if err != nil || len(bases) != 1 {
				t.Fatal(len(bases), err)
			}
			b := bases[0]
			if !tc.clean && !b.road.Route.unchangedWarning(0) {
				t.Fatal("missing ordinary warned drive")
			}
			if tc.stale {
				b.road.Route.ordinary.load.ID++
			}
			got, err := b.DetourCost(t.Context(), 0, DetourCandidate{road: b.road, candidate: detourCandidate(t)})
			if tc.clean {
				if err != nil || got != 2*time.Minute {
					t.Fatalf("clean cost %v, %v", got, err)
				}
			} else if got != 0 || !errors.Is(err, ErrCrossesMarking) {
				t.Errorf("unproved drive priced: %v, %v", got, err)
			}
			if calls != tc.wantCalls {
				t.Fatalf("WarnedTrace calls %d, want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestDetourCostWarnedVisit(t *testing.T) {
	b, _ := warnedOfferBase(t)
	// Prepend a clean leg. Both routes through shops on that leg meet
	// the same driving way as the verified arrival on the warned leg.
	start := northBy(100)(home)
	route := &b.road.Route
	route.Locations = append([]Point{start}, route.Locations...)
	route.Legs = append([]Leg{{Shape: []Point{start, home}, Edges: lineOf(start, home, []int64{2})}}, route.Legs...)
	route.ordinary = &warnedDrive{load: b.load, route: selectionCopy(*route)}
	b.planner.routing = detourRouter(func(from, to Point, _ []Point) (Route, error) {
		return Route{Edges: lineOf(from, to, []int64{2}), Duration: time.Minute}, nil
	})
	b.selecting = true
	b.road.stopping, b.road.direct = testRoadPolicy(t), testDirectTolerance(t)
	b.road.resolve = func(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
		return &DrivingStop{At: pos.At, WayID: 2}, nil
	}
	b.road.Zones = b.road.Zones[:1]
	z := &b.road.Zones[0]
	z.ID, z.Latitude, z.Longitude = 1, shops.Latitude, shops.Longitude
	candidates, err := b.ClassifyAccess(t.Context(), fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad}))
	if err != nil || len(candidates) != 1 {
		t.Fatal(len(candidates), err)
	}
	c := candidates[0]
	stop := c.candidate.estimate.Stop()
	if stop.verified == nil || stop.verified.visit.leg != 1 || checkOnRoute(*route, []Stop{stop}) != nil {
		t.Fatal("expected a verified stop on the warned second leg")
	}
	if got, err := b.DetourCost(t.Context(), 0, c); got != 0 || !errors.Is(err, ErrNotCorresponding) {
		t.Fatalf("warned visit priced on clean leg: %v, %v", got, err)
	}

	// A matching visit still has to pass independent routing.
	b.planner.routing = detourRouter(func(_, _ Point, _ []Point) (Route, error) {
		return Route{}, ErrNoRoute
	})
	if got, err := b.DetourCost(t.Context(), 1, c); got != 0 || !errors.Is(err, ErrNoRoute) {
		t.Fatalf("matching visit bypassed routing or failed qualification: %v, %v", got, err)
	}
	for name, change := range map[string]func(*Stop){
		"another drive":   func(s *Stop) { s.verified.drive = new(*s.verified.drive) },
		"wrong vertex":    func(s *Stop) { s.verified.visit.vertex-- },
		"wrong ordinal":   func(s *Stop) { s.routeVertex = new(*s.routeVertex - 1) },
		"missing ordinal": func(s *Stop) { s.routeVertex = nil },
		"another network": func(s *Stop) { s.network = new(*s.network) },
		"another zone":    func(s *Stop) { s.verified.zone++ },
		"another class":   func(s *Stop) { s.access = AccessParkAndWalk },
	} {
		t.Run(name, func(t *testing.T) {
			changed := c
			s := &changed.candidate.estimate.stop
			s.verified = new(*s.verified)
			change(s)
			if got, err := b.DetourCost(t.Context(), 1, changed); got != 0 || !errors.Is(err, ErrNotCorresponding) {
				t.Fatalf("mismatched visit: %v, %v", got, err)
			}
		})
	}
	route.ordinary.load.ID++
	if got, err := b.DetourCost(t.Context(), 1, c); got != 0 || !errors.Is(err, ErrExtractMismatch) {
		t.Fatalf("different publication: %v, %v", got, err)
	}
}
