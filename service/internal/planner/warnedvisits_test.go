package planner

import (
	"context"
	"errors"
	"testing"
)

func TestWarnedVisitRejectsBareStop(t *testing.T) {
	b, _ := warnedOfferBase(t)
	_, err := b.planner.Alternatives(t.Context(), Request{Origin: home, Destination: shops}, func(context.Context, Journey) ([]Stop, error) {
		return []Stop{{At: shops, Zone: 1, Time: 1}}, nil
	})
	if !errors.Is(err, ErrStopNotOnRoute) {
		t.Fatalf("unverified stop: %v", err)
	}
}

func TestWarnedVisitOrdinaryGate(t *testing.T) {
	table := &tableFake{barriers: barrierOn(9, 8)}
	n := &network{table: table, connections: [][]int64{{1, 9, 2}, {1, 8, 2}}}
	p, _ := corridorPlanner(t, n)
	p.markings = table
	if err := AvoidUpTo(3)(p); err != nil {
		t.Fatal(err)
	}
	setTestCap(t, p, 2)
	bases, err := p.DetourBases(t.Context(), Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "180")}, nil)
	if err != nil || len(bases) != 2 {
		t.Fatal(len(bases), err)
	}
	for i, want := range []StopOffer{OfferEligible, OfferWithheld} {
		got, err := bases[i].SelectStopOffer(t.Context(), 0, offerParking())
		if err != nil || got != want {
			t.Errorf("road %d: %v, %v", i, got, err)
		}
	}
}

func TestWarnedVisitDriveIdentity(t *testing.T) {
	b, _ := warnedOfferBase(t)
	route := b.Promotion().Route
	// Supply test stopping evidence at opposite ends of the checked drive.
	b.selecting = true
	b.road.stopping, b.road.direct = testRoadPolicy(t), testDirectTolerance(t)
	b.road.resolve = func(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
		way := int64(1)
		if pos.At == shops {
			way = 2
		}
		return &DrivingStop{At: pos.At, WayID: way}, nil
	}
	for i, at := range []Point{home, shops} {
		z := &b.road.Zones[i]
		z.ID, z.Latitude, z.Longitude = int32(i+1), at.Latitude, at.Longitude
	}
	candidates, err := b.ClassifyAccess(t.Context(), fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad}))
	if err != nil {
		t.Fatal(err)
	}
	ordered, err := b.admittedStops(candidates)
	if err != nil || len(ordered) != 2 || ordered[0].At != home || ordered[1].At != shops {
		t.Fatal(ordered, err)
	}
	first, last := ordered[0], ordered[1]
	build := func(stops []Stop) ([]Alternative, error) {
		return b.planner.buildAlternatives(t.Context(), b.load, []Journey{route}, func(context.Context, int, Journey) ([]Stop, error) { return stops, nil })
	}
	alts, err := build(ordered)
	if err != nil || len(alts) != 1 || len(alts[0].Stops) != 2 || !alts[0].Journey.unchangedWarning(0) {
		t.Fatal("outside first", err)
	}
	t.Run("budget recheck", func(t *testing.T) {
		budget, err := newTimeBudget(testLimit(t, "180"), testMultiplier(t, "1"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := budget.assess(t.Context(), alts); err != nil {
			t.Fatal(err)
		}
		for name, change := range map[string]func(*Alternative){
			"changed gate": func(a *Alternative) {
				a.Journey = selectionCopy(a.Journey)
				a.Journey.Legs[0].Marked[0].OSMID++
			},
			"another baseline": func(a *Alternative) { a.Base.ordinary = new(*a.Base.ordinary) },
			"reordered stops":  func(a *Alternative) { a.Stops = []Stop{last, first} },
		} {
			a := alts[0]
			change(&a)
			if got, err := budget.assess(t.Context(), []Alternative{a}); !errors.Is(err, ErrStopNotOnRoute) || len(got) != 0 {
				t.Errorf("%s: got %d assessments, error %v", name, len(got), err)
			}
		}
	})
	if alts, err := build([]Stop{last, first}); !errors.Is(err, ErrStopNotOnRoute) || len(alts) != 0 {
		t.Fatal("re-entered gate", err)
	}
	for name, change := range map[string]func(*Journey){
		"missing baseline":     func(j *Journey) { j.ordinary = nil },
		"another solve":        func(j *Journey) { copy := *j.ordinary; j.ordinary = &copy },
		"changed user":         func(j *Journey) { j.Locations[0] = shops },
		"other gate":           func(j *Journey) { j.Legs[0].Marked[0].OSMID++ },
		"extra passage":        func(j *Journey) { l := &j.Legs[0]; l.Marked = append(l.Marked, l.Marked[0]) },
		"same shape other way": func(j *Journey) { j.Legs[0].Edges[1].WayID++ },
		"reversal":             func(j *Journey) { e := j.Legs[0].Edges[1].Shape; e[0], e[1] = e[1], e[0] },
		"overrun": func(j *Journey) {
			l := &j.Legs[0]
			l.Shape = append(l.Shape, home)
			l.Edges = append(l.Edges, Edge{WayID: 2, Shape: []Point{shops, home}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			j := selectionCopy(route)
			change(&j)
			if err := checkOnRoute(j, ordered); !errors.Is(err, ErrStopNotOnRoute) {
				t.Fatal(err)
			}
		})
	}
	stale := b.load
	stale.ID++
	selection := b.roadOffers()
	selection.load = stale
	pos := offerParking()
	if got, err := selection.selectOffer(t.Context(), pos, last.network); got != OfferWithheld || !errors.Is(err, ErrExtractMismatch) {
		t.Fatal(got, err)
	}
	b.planner.markings = &reloadAtCheck{current: stale}
	if got, err := b.SelectStopOffer(t.Context(), 0, pos); got != OfferWithheld || !errors.Is(err, ErrExtractMismatch) {
		t.Fatal(got, err)
	}
}

func TestWarnedVisitPartition(t *testing.T) {
	x := Point{Latitude: 1}
	shape := []Point{home, x, shops, x, shops}
	edges := []Edge{{WayID: 1, Shape: shape[:3]}, {WayID: 2, Shape: shape[2:]}}
	p := visitPartition{edges: edges, shape: shape}
	for _, v := range []int{1, 1, 2, 3, 4} {
		if !p.through(v) {
			t.Fatal(v)
		}
	}
	if len(p.edges) != 0 || p.through(3) || p.through(5) {
		t.Fatal("failed to consume exactly once")
	}
}

func TestWarnedVisitAmbiguousProbe(t *testing.T) {
	b, _ := warnedOfferBase(t)
	l := &b.road.Route.Legs[0]
	tail := &l.Edges[len(l.Edges)-1]
	tail.Shape = append(tail.Shape, home, shops)
	l.Shape = append(l.Shape, home, shops)
	ordinary := selectionCopy(b.road.Route)
	ordinary.ordinary = nil
	b.road.Route.ordinary = &warnedDrive{load: b.load, route: ordinary}
	pos := offerParking()
	if got, err := b.SelectStopOffer(t.Context(), 0, pos); got != OfferWithheld || err != nil {
		t.Fatal(got, err)
	}
	for _, index := range []int{len(l.Shape) - 3, len(l.Shape) - 1} {
		s := b.roadOffers().atVisit(shops, index)
		if got, err := s.selectOffer(t.Context(), pos, &DrivingStop{At: shops, WayID: 2}); got != OfferEligible || err != nil {
			t.Fatal(index, got, err)
		}
	}
}
