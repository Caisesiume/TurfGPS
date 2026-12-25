package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func detourCandidate(t *testing.T) ClassifiedCandidate {
	t.Helper()
	z := corridor.Zone{ID: 7, Latitude: 57.00001, Longitude: 11.1}
	pos := StoppingPosition{DrivingWayID: 1, At: shops, Feature: StopFeature{
		Kind: MappedParking, OSMType: "w", OSMID: 42, Restriction: NoRestrictionRecorded,
	}}
	estimate, err := NewAccessEstimate(Stop{network: &DrivingStop{At: shops, WayID: 1, NodeID: 5, admitted: []int64{2, 3, 4}, JoinedWays: []int64{1, 2, 3, 4}}, At: pos.At, Zone: z.ID, Time: time.Minute}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	return ClassifiedCandidate{class: AccessParkAndWalk, zone: z, position: pos, estimate: estimate}
}

type detourRouter func(from, to Point, avoid []Point) (Route, error)

func TestAreaDetourAtAnotherRequiredLocation(t *testing.T) {
	t.Parallel()
	other := northBy(50)(shops)
	shifted := northBy(5)(shops)
	in := Leg{Shape: []Point{home, shops}}
	out := Leg{Shape: []Point{shops, other}}
	base := Journey{Locations: []Point{home, other, shops}, Legs: []Leg{
		{Shape: []Point{home, other}},
		{Shape: []Point{other, shifted}},
	}}
	if !base.holdsAreaDetour(0, in, out) {
		t.Fatal("ordinary unmarked visits still use the end tolerance")
	}
	in.areaTo = true
	if base.holdsAreaDetour(0, in, out) {
		t.Fatal("ignored new area constraint at an existing location")
	}
	in.areaTo = false
	base.Legs[1].areaTo = true
	if base.holdsAreaDetour(0, in, out) {
		t.Fatal("ignored the base's area constraint at the new stop")
	}
}

// A detour between visits to the same waypoint must meet it on both
// sides, even if only one search encountered the restricted strip.
func TestAreaDetourCostAtRepeatedWaypoint(t *testing.T) {
	t.Parallel()
	mid := Point{Latitude: 57, Longitude: 11.0995}
	shifted := northBy(5)(mid)
	c := detourCandidate(t)
	for _, areaOnReturn := range []bool{false, true} {
		for _, other := range []Point{mid, shifted} {
			router := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
				if from != shops && to != shops {
					if len(avoid) > 0 {
						return Route{}, ErrNoRoute
					}
					return Route{Edges: lineOf(from, to, []int64{1})}, nil
				}
				returning := from == shops
				way := int64(3)
				if returning == areaOnReturn {
					if len(avoid) == 0 {
						edges := []Edge{{WayID: 9, Shape: []Point{mid, shifted}}, {WayID: 2, Shape: []Point{shifted, shops}}}
						if returning {
							edges = []Edge{{WayID: 2, Shape: []Point{shops, shifted}}, {WayID: 9, Shape: []Point{shifted, mid}}}
						}
						return Route{Edges: edges, Duration: time.Minute}, nil
					}
				} else {
					way = 4
					if returning {
						to = other
					} else {
						from = other
					}
				}
				return Route{Edges: lineOf(from, to, []int64{way}), Duration: time.Minute}, nil
			})
			p, req := detourPlanner(t, router)
			req.Intermediates = []Point{mid, mid}
			p.markings = &tableFake{areas: map[int64]bool{9: true}}
			p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{{c.Zone()}, {c.Zone()}, {c.Zone()}}}
			if err := EndsWithin(10)(p); err != nil {
				t.Fatal(err)
			}
			if err := AvoidUpTo(2)(p); err != nil {
				t.Fatal(err)
			}
			bases, err := p.DetourBases(t.Context(), req, nil)
			if err != nil || len(bases) != 1 {
				t.Fatalf("base: %d %v", len(bases), err)
			}
			bound := DetourCandidate{road: bases[0].road, candidate: c}
			cost, err := bases[0].DetourCost(t.Context(), 1, bound)
			if other == mid {
				if err != nil || cost != 2*time.Minute {
					t.Errorf("continuous return=%v: %v %v", areaOnReturn, cost, err)
				}
			} else if !errors.Is(err, ErrCrossesMarking) || cost != 0 {
				t.Errorf("discontinuous return=%v: %v %v", areaOnReturn, cost, err)
			}
		}
	}
}

func (f detourRouter) Route(_ context.Context, from, to Point, avoid []Point) (Route, error) {
	return f(from, to, avoid)
}

func detourPlanner(t *testing.T, routing RoutingProvider) (*Planner, Request) {
	t.Helper()
	p, _ := corridorPlanner(t, routing)
	setTestCap(t, p, 8)
	return p, Request{Origin: home, Destination: Point{Latitude: 57, Longitude: 11.2}, AdditionalTimeLimit: testLimit(t, "1800")}
}

// #103 AC1/AC2. The zone is just off the road. Only the return from
// the far exit reaches the parking position on the other carriageway.
func TestDetourCostThroughMappedStop(t *testing.T) {
	t.Parallel()
	c := detourCandidate(t)
	exit := Point{Latitude: 57, Longitude: 11.18}
	end := Point{Latitude: 57, Longitude: 11.2}
	var calls [][2]Point
	var approach time.Duration
	router := detourRouter(func(from, to Point, _ []Point) (Route, error) {
		calls = append(calls, [2]Point{from, to})
		switch [2]Point{from, to} {
		case [2]Point{home, shops}:
			return Route{Edges: []Edge{{WayID: 3, Shape: []Point{home, exit, shops}}}, Duration: approach}, nil
		case [2]Point{shops, end}:
			return Route{Edges: lineOf(from, to, []int64{4}), Duration: 8 * time.Minute}, nil
		default:
			t.Fatalf("unexpected routing request %v to %v", from, to)
			return Route{}, ErrNoRoute
		}
	})
	baselines := 0
	p, req := detourPlanner(t, routeBatch{router, func(from, to Point) []Route {
		baselines++
		return []Route{
			{Edges: lineOf(from, to, []int64{1}), Duration: 8 * time.Minute},
			{Edges: lineOf(from, to, []int64{2}), Duration: 12 * time.Minute},
		}
	}})
	p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{{c.Zone()}, {c.Zone()}}}
	bases, err := p.DetourBases(t.Context(), req, nil)
	if err != nil || len(bases) != 2 {
		t.Fatalf("checked bases: %d, %v", len(bases), err)
	}
	bound := DetourCandidate{road: bases[1].road, candidate: c}
	// Both roads promoted zone 7. The classification belongs to road 1.
	if got, err := bases[0].DetourCost(t.Context(), 0, bound); !errors.Is(err, ErrNotCorresponding) || got != 0 || len(calls) != 0 {
		t.Errorf("classification transferred between roads: %v, %v, calls %v", got, err, calls)
	}
	// A consumer of the promotion cannot alter the checked baseline.
	scratch := bases[1].Promotion()
	scratch.Route.Legs[0].Duration = 0
	scratch.Route.Locations[0] = Point{}
	scratch.Zones[0].ID = 0
	for _, tc := range []struct{ in, want time.Duration }{{24, 20}, {3, -1}} {
		approach = tc.in * time.Minute
		calls = nil
		got, err := bases[1].DetourCost(t.Context(), 0, bound)
		if err != nil || got != tc.want*time.Minute {
			t.Fatalf("approach %d min: driving detour %v, %v", tc.in, got, err)
		}
		if baselines != 1 || !slices.Equal(calls, [][2]Point{{home, shops}, {shops, end}}) {
			t.Fatalf("baseline calls %d, routed %v", baselines, calls)
		}
	}
}

func TestDetourCostPreservesWaypointsAndChecksWholeDrive(t *testing.T) {
	t.Parallel()
	first := Point{Latitude: 57, Longitude: 11.05}
	last := Point{Latitude: 57, Longitude: 11.15}
	var calls [][2]Point
	var approach time.Duration
	router := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
		if len(avoid) > 0 {
			return Route{}, ErrNoRoute
		}
		calls = append(calls, [2]Point{from, to})
		d := time.Second
		if to == shops {
			d = approach
		}
		return Route{Edges: lineOf(from, to, []int64{1}), Duration: d}, nil
	})
	p, req := detourPlanner(t, router)
	req.Intermediates = []Point{first, last, first, last}
	bases, err := p.DetourBases(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Intermediates[2] = home
	calls = nil
	c := DetourCandidate{road: bases[0].road, candidate: detourCandidate(t)}
	approach = 2 * time.Minute
	got, err := bases[0].DetourCost(t.Context(), 3, c)
	if err != nil || got != approach || !slices.Equal(calls, [][2]Point{{first, shops}, {shops, last}}) {
		t.Fatalf("detour %v via %v: %v", got, calls, err)
	}
	for _, approach = range []time.Duration{math.MaxInt64, math.MaxInt64 - 2*time.Second, math.MaxInt64 - 6*time.Second} {
		if got, err := bases[0].DetourCost(t.Context(), 3, c); got != 0 || !errors.Is(err, ErrDurationOverflow) {
			t.Errorf("approach %v returned %v, %v", approach, got, err)
		}
	}
}

func TestDetourAccessAtBothEnds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		in, out []int64
		want    time.Duration
		failure error
	}{
		{"marked approach", []int64{7, 1, 8}, []int64{1}, 0, ErrCrossesMarking},
		{"marked departure", []int64{7, 1}, []int64{8, 1}, 0, ErrCrossesMarking},
		{"changed entrance", []int64{1}, []int64{1}, 0, ErrAccessUnchecked},
		{"same entered run", []int64{7, 1}, []int64{1}, time.Minute, nil},
		{"avoided departure", []int64{7, 1}, []int64{8, 1}, 6 * time.Minute, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
				if len(avoid) > 0 {
					if from == shops && tc.failure == nil {
						return Route{Edges: lineOf(from, to, []int64{2}), Duration: 6 * time.Minute}, nil
					}
					return Route{}, ErrNoRoute
				}
				ways := []int64{7, 1}
				switch {
				case to == shops:
					ways = tc.in
				case from == shops:
					ways = tc.out
				}
				return Route{Edges: lineOf(from, to, ways), Duration: time.Minute}, nil
			})
			p, req := detourPlanner(t, router)
			if err := AvoidUpTo(1)(p); err != nil {
				t.Fatal(err)
			}
			p.markings = &tableFake{marked: map[int64]bool{7: true, 8: true}, run: admitted(1)}
			bases, err := p.DetourBases(t.Context(), req, nil)
			if err != nil {
				t.Fatal(err)
			}
			c := detourCandidate(t)
			c.class = AccessDirectRoad
			bound := DetourCandidate{road: bases[0].road, candidate: c}
			got, err := bases[0].DetourCost(t.Context(), 0, bound)
			if !errors.Is(err, tc.failure) || got != tc.want {
				t.Fatalf("got %v, %v, want %v, %v", got, err, tc.want, tc.failure)
			}
		})
	}
}

func TestDetourRejectsIncompleteEvidenceBeforeRouting(t *testing.T) {
	t.Parallel()
	r := &timedRouting{took: func(_, _ Point) time.Duration { return time.Minute }}
	p, req := detourPlanner(t, r)
	bases, err := p.DetourBases(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	before := len(r.answered)
	base := bases[0]
	valid := DetourCandidate{road: base.road, candidate: detourCandidate(t)}
	for _, change := range []func(*ClassifiedCandidate){
		func(c *ClassifiedCandidate) { c.class = AccessUncertain },
		func(c *ClassifiedCandidate) { c.class = AccessExcluded },
		func(c *ClassifiedCandidate) { c.restricted = true },
		func(c *ClassifiedCandidate) { c.estimate = AccessEstimate{} },
		func(c *ClassifiedCandidate) { c.position.At = home },
		func(c *ClassifiedCandidate) { c.zone.ID++ },
	} {
		c := valid
		change(&c.candidate)
		if got, err := base.DetourCost(t.Context(), 0, c); err == nil || got != 0 {
			t.Errorf("priced invalid candidate %+v: %v", c, got)
		}
	}
	for _, leg := range []int{-1, 1} {
		if _, err := base.DetourCost(t.Context(), leg, valid); !errors.Is(err, ErrNotCorresponding) {
			t.Errorf("leg %d: %v", leg, err)
		}
	}
	if len(r.answered) != before {
		t.Fatal("routed without a valid classification and baseline leg")
	}
}

func TestDetourAbortsWithoutPrice(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		want  error
		calls int
	}{
		{"reload since baseline", ErrExtractMismatch, 0},
		{"canceled before routing", context.Canceled, 0},
		{"canceled on approach", context.Canceled, 1},
		{"canceled on departure", context.Canceled, 2},
		{"unreachable", ErrNoRoute, 1},
		{"snap outside tolerance", ErrEndBeyondTolerance, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			router := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
				if len(avoid) > 0 {
					return Route{}, ErrNoRoute
				}
				if to == shops || from == shops {
					calls++
					switch tc.want {
					case context.Canceled:
						if calls == tc.calls {
							cancel()
						}
					case ErrNoRoute:
						return Route{}, ErrNoRoute
					case ErrEndBeyondTolerance:
						to.Longitude += 0.01
					}
				}
				return Route{Edges: lineOf(from, to, []int64{1}), Duration: time.Minute}, nil
			})
			p, req := detourPlanner(t, router)
			if err := EndsWithin(1)(p); err != nil {
				t.Fatal(err)
			}
			m := &reloadAtCheck{current: AccessLoad{ID: 1, SHA256: testExtract}}
			p.markings = m
			bases, err := p.DetourBases(ctx, req, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == ErrExtractMismatch {
				m.current.ID++
			} else if tc.calls == 0 {
				cancel()
			}
			bound := DetourCandidate{road: bases[0].road, candidate: detourCandidate(t)}
			got, err := bases[0].DetourCost(ctx, 0, bound)
			if !errors.Is(err, tc.want) || got != 0 || calls != tc.calls {
				t.Fatalf("got %v, %v after %d calls", got, err, calls)
			}
		})
	}
}

// FR-087. Use the same planner, zone, stop, way IDs and extract throughout.
// The far exit is needed only in one direction. Later, even that same
// directed pair has a new approach time.
func TestDetourFreshForEachJourneyAndDirection(t *testing.T) {
	t.Parallel()
	end := Point{Latitude: 57, Longitude: 11.2}
	exit := Point{Latitude: 57, Longitude: 11.18}
	zone := corridor.Zone{ID: 7, Latitude: shops.Latitude, Longitude: shops.Longitude}
	var calls [][2]Point
	var eastApproach time.Duration
	router := detourRouter(func(from, to Point, avoid []Point) (Route, error) {
		if len(avoid) > 0 {
			return Route{}, ErrNoRoute
		}
		pair := [2]Point{from, to}
		calls = append(calls, pair)
		switch pair {
		case [2]Point{home, shops}:
			return Route{Edges: []Edge{{WayID: 3, Shape: []Point{home, exit, shops}}}, Duration: eastApproach}, nil
		case [2]Point{shops, end}:
			return Route{Edges: lineOf(from, to, []int64{4}), Duration: 6 * time.Minute}, nil
		case [2]Point{end, shops}:
			return Route{Edges: lineOf(from, to, []int64{4}), Duration: 5 * time.Minute}, nil
		case [2]Point{shops, home}:
			return Route{Edges: lineOf(from, to, []int64{3}), Duration: 7 * time.Minute}, nil
		default:
			t.Fatalf("unplanned leg %v", pair)
			return Route{}, ErrNoRoute
		}
	})
	p, req := detourPlanner(t, routeBatch{router, func(from, to Point) []Route {
		calls = append(calls, [2]Point{from, to})
		return []Route{{Edges: lineOf(from, to, []int64{1}), Duration: 10 * time.Minute}}
	}})
	p.stopping = testRoadPolicy(t)
	p.direct = testDirectTolerance(t)
	p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{{zone}, {zone}, {zone}}}
	checks := fixtureChecks(t, map[int32]AccessClass{zone.ID: AccessDirectRoad})
	var first DetourCandidate
	for i, trip := range []struct {
		from, to       Point
		approach, want time.Duration
	}{
		{home, end, 18 * time.Minute, 14 * time.Minute},
		{end, home, 18 * time.Minute, 2 * time.Minute},
		{home, end, 12 * time.Minute, 8 * time.Minute},
	} {
		calls = nil
		eastApproach = trip.approach
		req.Origin, req.Destination = trip.from, trip.to
		bases, err := p.DetourBases(t.Context(), req, nil)
		if err != nil || len(bases) != 1 {
			t.Fatalf("trip %d: bases %d, %v", i, len(bases), err)
		}
		b := bases[0]
		if i > 0 {
			if got, err := b.DetourCost(t.Context(), 0, first); got != 0 || !errors.Is(err, ErrNotCorresponding) {
				t.Fatalf("trip %d reused first classification: %v, %v", i, got, err)
			}
		}
		candidates, err := b.ClassifyAccess(t.Context(), checks)
		if err != nil || len(candidates) != 1 {
			t.Fatalf("trip %d: candidates %d, %v", i, len(candidates), err)
		}
		if i == 0 {
			first = candidates[0]
		}
		got, err := b.DetourCost(t.Context(), 0, candidates[0])
		wantCalls := [][2]Point{{trip.from, trip.to}, {trip.from, shops}, {shops, trip.to}}
		if err != nil || got != trip.want || !slices.Equal(calls, wantCalls) {
			t.Fatalf("trip %d: cost %v, want %v, error %v, routed %v", i, got, trip.want, err, calls)
		}
	}
}
