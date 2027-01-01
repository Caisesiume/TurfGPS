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

func mixedVisitRoad(b DetourBase, warned int) {
	b.road.resolve = fixtureDrive
	j := &b.road.Route
	way := j.Legs[0].Edges[0].WayID
	mid, direct, end := northBy(3000)(shops), northBy(4000)(shops), northBy(5000)(shops)
	// The same driving way visits direct twice. Only discovery binds the first occurrence.
	first, second := []Point{home, shops, mid}, []Point{mid, direct, end, direct, home}
	j.Locations = []Point{home, mid, home}
	j.Legs = []Leg{{Shape: first, Edges: []Edge{{WayID: way, Shape: first}}}, {Shape: second, Edges: []Edge{{WayID: way + 1, Shape: second}}}}
	l := &j.Legs[warned]
	l.Warned = true
	l.Marked = []Marked{{Kind: "way", OSMType: "w", OSMID: l.Edges[0].WayID, From: 0, To: len(l.Shape) - 1}}
	j.ordinary = &warnedDrive{load: b.load, route: selectionCopy(*j)}
	b.road.halfWidths = []float64{b.road.halfWidths[0], 0}
	z := b.road.Zones[0]
	z.ID, z.Latitude, z.Longitude = int32(len(b.road.Zones)+1), direct.Latitude, direct.Longitude
	b.road.Zones = append(b.road.Zones, z)
}

func mixedVisitReport(t *testing.T, warned int) PresentedAlternative {
	t.Helper()
	b, checks := prefixFixture(t, "")
	mixedVisitRoad(b, warned)
	j := &b.road.Route
	ds, err := CheckedPrefixRecommendations(checks, testTimings, nil, false)(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	stops, err := b.admittedStops(ds)
	if err != nil || len(stops) != 2 || !slices.Equal(stops[0].ZoneIDs(), []int32{1, 2}) || stops[1].Zone != 3 {
		t.Fatal(stops, err)
	}
	pool, _ := evaluatedReviewPool(b, ds)
	a := Alternative{Base: selectionCopy(*j), Journey: selectionCopy(*j), Stops: stops}
	shown, err := (RecommendationView{}).present(a, nil)
	if err != nil {
		t.Fatal(err)
	}
	shown.review = indexReview(a, []reviewPool{pool})
	return shown
}

func TestPrivateVisitsMixed(t *testing.T) {
	for warned := range 2 {
		a := mixedVisitReport(t, warned)
		want := []PrivateVisit{{0, 1, -1}, {1, 1, -1}}
		want[warned].Mark = 0
		if got, ok := a.PrivateVisits(); !ok || !slices.Equal(got, want) {
			t.Errorf("warned leg %d: got %v, %v", warned, got, ok)
		}
	}
}

func TestPrivateVisitsMixedWithhold(t *testing.T) {
	for name, change := range map[string]func(*PresentedAlternative){
		"lost classification":      func(a *PresentedAlternative) { a.review = nil },
		"ambiguous classification": func(a *PresentedAlternative) { delete(a.review.candidates, 3) },
		"different publication":    func(a *PresentedAlternative) { a.review.base.load.ID++ },
		"other solve":              func(a *PresentedAlternative) { a.review.base.road.Route.ordinary = new(*a.Journey.ordinary) },
		"missing clean occurrence": func(a *PresentedAlternative) { a.Stops[1].routeVertex = nil },
		"copied clean network":     func(a *PresentedAlternative) { a.Stops[1].network = new(*a.Stops[1].network) },
		"missing clean network":    func(a *PresentedAlternative) { a.Stops[1].network = nil },
		"missing group":            func(a *PresentedAlternative) { a.Stops[0].additional = nil },
		"missing member proof":     func(a *PresentedAlternative) { d := a.review.candidates[2]; d.prefix = nil; a.review.candidates[2] = d },
		"unknown group":            func(a *PresentedAlternative) { a.review.prefixes = nil },
		"wrong member":             func(a *PresentedAlternative) { a.Stops[0].additional.ids[0] = 4 },
		"duplicate":                func(a *PresentedAlternative) { a.Stops[0].additional.ids[0] = 3 },
		"copied path":              func(a *PresentedAlternative) { p := a.Stops[0].additional.paths; p[1] = new(*p[1]) },
		"missing return":           func(a *PresentedAlternative) { a.Stops[0].additional.paths[1].back = nil },
		"wrong walk load":          func(a *PresentedAlternative) { a.Stops[0].additional.paths[1].site.Load.ID++ },
		"missing member warning": func(a *PresentedAlternative) {
			d := a.review.candidates[2]
			d.candidate.estimate.stop.verified = nil
			a.review.candidates[2] = d
		},
		"wrong member occurrence": func(a *PresentedAlternative) { a.review.candidates[2].candidate.estimate.stop.verified.visit.vertex++ },
		"overlapping marks": func(a *PresentedAlternative) {
			for _, j := range []Journey{a.Base, a.Journey, a.Journey.ordinary.route, a.review.base.road.Route} {
				l := &j.Legs[0]
				l.Marked = append(l.Marked, l.Marked[0])
			}
		},
		"broken clean partition": func(a *PresentedAlternative) {
			for _, j := range []Journey{a.Base, a.Journey, a.Journey.ordinary.route, a.review.base.road.Route} {
				l := &j.Legs[1]
				l.Edges[0].Shape = slices.Clone(l.Shape)
				l.Edges[0].Shape[2] = home
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := mixedVisitReport(t, 0)
			change(&a)
			if got, ok := a.PrivateVisits(); ok || got != nil {
				t.Fatalf("reported %v, %v", got, ok)
			}
		})
	}
}

func TestPrivateVisitsCleanGroupNeedsEveryOccurrence(t *testing.T) {
	a := mixedVisitReport(t, 1)
	member := a.review.candidates[2].candidate.estimate.stop
	(*member.routeVertex)++
	if got, ok := a.PrivateVisits(); ok || got != nil {
		t.Fatalf("reported %v, %v", got, ok)
	}
}

func TestPrivateVisitsRepeatedCleanPoint(t *testing.T) {
	a := mixedVisitReport(t, 0)
	s := &a.Stops[1].Stop
	*s.routeVertex += 2
	// The car and geometry still match at the second occurrence.
	if !s.network.onRoute(a.Journey, 1, 3) {
		t.Fatal("missing repeated visit")
	}
	if got, ok := a.PrivateVisits(); ok || got != nil {
		t.Fatalf("reported %v, %v", got, ok)
	}
}
