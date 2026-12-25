package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func discoveryFixture(t *testing.T, n int) (DetourBase, AccessChecks) {
	t.Helper()
	b, checks := chainFixture(t, n)
	_, max := roadFixture(t)
	b.planner.markings = roadSample{b.planner.markings, func(_ context.Context, _ AccessLoad, id int64) (osmpbf.Way, error) {
		return osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": max}}, nil
	}}
	return b, checks.WithRouteServiceStops(sampleGround)
}

func TestDiscoveredVisitsFollowRoad(t *testing.T) {
	t.Parallel()
	b, _ := discoveryFixture(t, 2)
	leg := b.road.Route.Legs[0]
	first, last := leg.Shape[0], leg.Shape[2]
	b.road.Zones = []corridor.Zone{{ID: 1, Latitude: last.Latitude, Longitude: last.Longitude}, {ID: 2, Latitude: first.Latitude, Longitude: first.Longitude}}
	// Both also have earlier or later walking-range alternatives.
	b.road.halfWidths[0] = 2 * endDistance(first, last)
	checks := fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad}).WithRouteServiceStops(sampleGround)
	source := b.planner.markings.(roadSample)
	lookup := source.lookup
	reads := 0
	source.lookup = func(ctx context.Context, l AccessLoad, id int64) (osmpbf.Way, error) {
		if l != b.load || id != leg.Edges[0].WayID {
			t.Fatal("unexpected lookup", l, id)
		}
		reads++
		return lookup(ctx, l, id)
	}
	b.planner.markings = source
	evaluate := WalkingRecommendations(checks, func(context.Context, corridor.Zone, corridor.Zone) (WalkingLeg, error) {
		t.Fatal("unexpected walk")
		return WalkingLeg{}, nil
	}, testTimings, nil, false)
	for pass := 1; pass <= 2; pass++ {
		visits, err := evaluate(t.Context(), b)
		if err != nil || len(visits) != 2 || reads != pass {
			t.Fatalf("visits=%d reads=%d err=%v", len(visits), reads, err)
		}
		var stops []Stop
		for i, at := range []Point{first, last} {
			c := visits[i].Candidate()
			pos, ok := c.Position()
			if !ok || c.Class() != AccessDirectRoad || pos.At != at || pos.Feature.OSMID != leg.Edges[0].WayID || !c.Uncertainty().StoppingUnverified {
				t.Fatalf("visit %d: %+v", i, c)
			}
			stops = append(stops, c.estimate.stop)
		}
		if err := checkOnRoute(b.road.Route, stops); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiscoveredWalkingAnchorKeepsVisitOrder(t *testing.T) {
	t.Parallel()
	for _, n := range []int{2, 3} {
		b, _ := discoveryFixture(t, n)
		// Promote the walk(s) to shops before the earlier direct visit.
		pivot := b.road.Route.Legs[0].Shape[1]
		direct := int32(n)
		b.road.Zones[n-1] = corridor.Zone{ID: direct, Latitude: pivot.Latitude, Longitude: pivot.Longitude}
		checks := fixtureChecks(t, map[int32]AccessClass{1: AccessParkAndWalk, 2: AccessParkAndWalk, direct: AccessDirectRoad})
		evaluate := WalkingRecommendations(checks.WithRouteServiceStops(sampleGround), func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) { return verifiedLink(a, z), nil }, testTimings, nil, false)
		visits, err := evaluate(t.Context(), b)
		if err != nil || len(visits) != 2 {
			t.Fatalf("%d zones, visits=%d err=%v", n, len(visits), err)
		}
		var stops []Stop
		for _, v := range visits {
			estimate, ok := v.Candidate().Estimate()
			if !ok || !estimate.Stop().Uncertainty.StoppingUnverified {
				t.Fatal("missing visit or warning")
			}
			stops = append(stops, estimate.Stop())
		}
		if err := checkOnRoute(b.road.Route, stops); err != nil || stops[0].At != pivot || stops[1].At != shops {
			t.Errorf("%d zones, visits at %v then %v, err=%v", n, stops[0].At, stops[1].At, err)
		}
	}
}

func TestDirectDiscoveryStopsAfterCancelledLookup(t *testing.T) {
	t.Parallel()
	b, checks := discoveryFixture(t, 1)
	at := b.road.Route.Legs[0].Shape[0]
	b.road.Zones[0] = corridor.Zone{ID: 1, Latitude: at.Latitude, Longitude: at.Longitude}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := b.planner.markings.(roadSample)
	lookup := source.lookup
	source.lookup = func(ctx context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
		w, err := lookup(ctx, load, id)
		cancel()
		return w, err
	}
	b.planner.markings = source
	calls := 0
	checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) {
		calls++
		return false, errors.New("exclusion store unavailable")
	}
	got, err := b.ClassifyAccess(ctx, checks)
	if !errors.Is(err, context.Canceled) || got != nil || calls != 0 {
		t.Fatalf("got %v, exclusions %d, err %v", got, calls, err)
	}
}

func TestRouteServiceDiscovery(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"walk", "outside", "shift", "other way", "join", "excluded", "failed lookup", "cancel", "no publication", "restricted", "speed unknown"} {
		t.Run(tc, func(t *testing.T) {
			b, checks := discoveryFixture(t, 1)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			source := b.planner.markings.(roadSample)
			lookup := source.lookup
			var wantErr error
			leg := &b.road.Route.Legs[0]
			id := leg.Edges[0].WayID
			switch tc {
			case "outside":
				b.road.halfWidths[0] = b.road.direct.metres
			case "join":
				leg.Shape = append(leg.Shape, leg.Shape[0])
				leg.Edges = append(leg.Edges, Edge{WayID: id + 1, Shape: leg.Shape[2:]})
			case "excluded":
				checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
			case "failed lookup", "cancel", "restricted", "speed unknown":
				if tc == "failed lookup" {
					wantErr = ErrAccessUnchecked
				}
				if tc == "cancel" {
					wantErr = context.Canceled
				}
				source.lookup = func(ctx context.Context, l AccessLoad, id int64) (osmpbf.Way, error) {
					w, err := lookup(ctx, l, id)
					switch tc {
					case "failed lookup":
						return osmpbf.Way{}, errors.New("store unavailable")
					case "cancel":
						cancel()
					case "restricted":
						w.Tags["parking:both"] = "no"
					case "speed unknown":
						delete(w.Tags, "maxspeed")
					}
					return w, err
				}
				b.planner.markings = source
			case "no publication":
				b.planner.markings = source.AccessMarkings
				wantErr = ErrAccessUnchecked
			}
			resolves := 0
			b.road.resolve = func(_ context.Context, p StoppingPosition) (*DrivingStop, error) {
				resolves++
				s := &DrivingStop{At: p.At, WayID: p.Feature.OSMID}
				switch tc {
				case "shift":
					s.At = northBy(b.road.direct.metres / 10)(s.At)
				case "other way":
					s.WayID++
				}
				return s, nil
			}
			got, err := b.ClassifyAccess(ctx, checks)
			if !errors.Is(err, wantErr) {
				t.Fatalf("error %v, want %v", err, wantErr)
			}
			if err != nil {
				if got != nil {
					t.Fatal("partial result")
				}
				return
			}
			c := got[0].Candidate()
			pos, priced := c.Position()
			if tc == "walk" {
				if !priced || pos.At != shops || c.Class() != AccessParkAndWalk || !c.Uncertainty().StoppingUnverified {
					t.Fatalf("walk %+v", c)
				}
			} else if priced || (tc != "shift" && tc != "other way" && resolves > 0) {
				t.Fatalf("priced=%v resolves=%d", priced, resolves)
			}
		})
	}
}
