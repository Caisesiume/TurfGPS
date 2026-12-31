package planner

import (
	"context"
	"slices"
	"testing"
)

func privateVisitReport(t *testing.T) PresentedAlternative {
	t.Helper()
	b, _ := warnedOfferBase(t)
	j := &b.road.Route
	l := &j.Legs[0]
	x, y := Point{Latitude: 58, Longitude: 14}, Point{Latitude: 58, Longitude: 14.001}
	l.Shape = []Point{home, l.Shape[1], x, y, l.Shape[2], shops}
	l.Edges[1].Shape = l.Shape[1:5]
	table := &tableFake{marked: map[int64]bool{9: true}, barriers: barrierOn(1)}
	b.planner.markings = table
	hits, err := table.Crossings(t.Context(), l.Edges)
	if err != nil {
		t.Fatal(err)
	}
	l.Marked = stretches(answer{edges: l.Edges, crossings: hits})
	// A preceding clean leg makes the global route index different
	// from the vertex the presentation must reference.
	first := []Point{shops, home}
	j.Locations = []Point{shops, home, shops}
	j.Legs = []Leg{{Shape: first, Edges: []Edge{{WayID: 7, Shape: first}}}, *l}
	j.ordinary = &warnedDrive{load: b.load, route: selectionCopy(*j)}
	b.selecting = true
	b.road.stopping, b.road.direct = testRoadPolicy(t), testDirectTolerance(t)
	b.road.resolve = func(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
		return &DrivingStop{At: pos.At, WayID: 9}, nil
	}
	for i, at := range []Point{x, y} {
		z := &b.road.Zones[i]
		z.ID, z.Latitude, z.Longitude = int32(i+1), at.Latitude, at.Longitude
	}
	candidates, err := b.ClassifyAccess(t.Context(), fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad}))
	if err != nil {
		t.Fatal(err)
	}
	stops, err := b.admittedStops(candidates)
	if err != nil || len(stops) != 2 {
		t.Fatal(stops, err)
	}
	return PresentedAlternative{Base: selectionCopy(*j), Journey: selectionCopy(*j), Stops: []PresentedStop{{Stop: stops[0]}, {Stop: stops[1]}}}
}

func TestPrivateVisits(t *testing.T) {
	a := privateVisitReport(t)
	want := []PrivateVisit{{1, 2, 1}, {1, 3, 1}}
	if got, ok := a.PrivateVisits(); !ok || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestPrivateVisitsWithholdWholeReport(t *testing.T) {
	for name, change := range map[string]func(*PresentedAlternative){
		"empty":                func(a *PresentedAlternative) { a.Stops = nil },
		"geometry only":        func(a *PresentedAlternative) { a.Stops[1].verified = nil },
		"other ordinary solve": func(a *PresentedAlternative) { a.Base.ordinary = new(*a.Base.ordinary) },
		"changed warning":      func(a *PresentedAlternative) { a.Base.Legs[1].Marked[1].OSMID++ },
		"detour":               func(a *PresentedAlternative) { a.Journey.Legs[0].Edges[0].WayID++ },
		"wrong zone":           func(a *PresentedAlternative) { a.Stops[1].Zone++ },
		"wrong occurrence":     func(a *PresentedAlternative) { (*a.Stops[1].routeVertex)-- },
		"reordered":            func(a *PresentedAlternative) { slices.Reverse(a.Stops) },
		"copied correlation":   func(a *PresentedAlternative) { a.Stops[1].network = new(*a.Stops[1].network) },
		"shared node":          func(a *PresentedAlternative) { s := a.Stops[1].network; s.NodeID = 12; s.JoinedWays = []int64{9, 7} },
		"group":                func(a *PresentedAlternative) { a.Stops[1].additional = &walkCaptures{ids: []int32{3}} },
		"reserve":              func(a *PresentedAlternative) { a.Stops[1].ReserveUpperBound = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateVisitReport(t)
			change(&a)
			if got, ok := a.PrivateVisits(); ok || got != nil {
				t.Fatalf("reported %v, %v", got, ok)
			}
		})
	}
}

func TestPrivateVisitsRequireActualWay(t *testing.T) {
	for name, change := range map[string]func(*Leg){
		"area":                  func(l *Leg) { l.Marked[1].Kind = "area" },
		"barrier":               func(l *Leg) { l.Marked[1].Kind = "barrier" },
		"different way":         func(l *Leg) { l.Marked[1].OSMID++ },
		"includes another edge": func(l *Leg) { l.Marked[1].To++ },
		"second at boundary":    func(l *Leg) { l.Marked[1].To-- },
		"overlap at second": func(l *Leg) {
			l.Marked = append(l.Marked, Marked{Kind: "area", OSMType: "r", OSMID: 8, From: 3, To: 4})
		},
		"wrong actual road": func(l *Leg) { l.Edges[1].WayID++ },
		"missing edges":     func(l *Leg) { l.Edges = nil },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateVisitReport(t)
			// Even matching copies of the displayed and original mark cannot
			// substitute for a single checked driving way at the visit.
			for _, j := range []Journey{a.Base, a.Journey, a.Journey.ordinary.route} {
				change(&j.Legs[1])
			}
			if got, ok := a.PrivateVisits(); ok || got != nil {
				t.Fatalf("reported %v, %v", got, ok)
			}
		})
	}
}
