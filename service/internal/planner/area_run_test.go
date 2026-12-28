package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
)

type areaRunFake struct {
	*tableFake
	proof func([]Edge, []Crossing) (AreaRunMeasure, error)
}

func (f areaRunFake) AreaRun(_ context.Context, edges []Edge, hits []Crossing) (AreaRunMeasure, error) {
	return f.proof(edges, hits)
}

func areaProof(indices ...int) AreaRunMeasure {
	return AreaRunMeasure{RunMeasure: RunMeasure{EntrySegment: 1, Marked: 5, Least: 5, LeastWays: []int64{8}}, Ways: []int64{8}, Admitted: indices}
}

func TestAreaRunSingleEdge(t *testing.T) {
	table := &tableFake{areas: map[int64]bool{8: true}}
	p := plannerOn(t, &scripted{}, table)
	p.markings = areaRunFake{table, func(edges []Edge, hits []Crossing) (AreaRunMeasure, error) {
		if edges[0].Shape[0] != home {
			return AreaRunMeasure{}, ErrNoLeastRun
		}
		return areaProof(0), nil
	}}
	a, err := p.read(t.Context(), 0, Route{Edges: lineOf(home, shops, []int64{8})}, home, shops, legEnds{fromEntered: true, toEntered: true})
	if err != nil || len(a.refused) != 0 || a.runs[0].segment != 1 || len(a.runs[1].ways) != 0 {
		t.Fatalf("single-edge prefix: %+v, %v", a, err)
	}
}

func TestAreaRunReverseOnlyAdmitsNamedHits(t *testing.T) {
	table := &tableFake{areas: map[int64]bool{8: true}, barriers: map[int64][]int64{8: {42, 43}, 7: {42}}}
	p := plannerOn(t, &scripted{}, table)
	p.markings = areaRunFake{table, func(edges []Edge, hits []Crossing) (AreaRunMeasure, error) {
		if len(edges) != 3 || edges[0].WayID != 8 || edges[0].Shape[0] != shops || edges[2].Shape[1] != home || hits[0].Edge != 0 || hits[0].Kind != "area" || hits[3].Edge != 1 {
			t.Fatalf("bad arrival order: %+v %+v", edges, hits)
		}
		m := areaProof(0, 2, 3)
		m.Exit = 42
		return m, nil
	}}
	a, err := p.read(t.Context(), 0, Route{Edges: lineOf(home, shops, []int64{6, 7, 8})}, home, shops, legEnds{toEntered: true})
	if err != nil || len(a.refused) != 1 || a.refused[0].OSMID != 43 || a.refused[0].Edge != 2 || len(a.places) != 1 || warnable(a) {
		t.Fatalf("reverse gate: %+v %v", a, err)
	}
}

func TestAreaRunRejectsInvalidProof(t *testing.T) {
	for name, change := range map[string]func(*AreaRunMeasure){
		"missing placement": func(m *AreaRunMeasure) { m.EntrySegment = 0 },
		"ambiguous":         func(m *AreaRunMeasure) { m.Entry = 9 },
		"negative exit":     func(m *AreaRunMeasure) { m.Exit = -1 },
		"longer":            func(m *AreaRunMeasure) { m.Marked = math.Nextafter(5, 6) },
		"bad least":         func(m *AreaRunMeasure) { m.Least = math.Inf(1) },
		"bad length":        func(m *AreaRunMeasure) { m.Marked = math.NaN() },
		"zero length":       func(m *AreaRunMeasure) { m.Marked = 0 },
		"other way":         func(m *AreaRunMeasure) { m.Ways = []int64{3} },
		"no hits":           func(m *AreaRunMeasure) { m.Admitted = nil },
		"negative":          func(m *AreaRunMeasure) { m.Admitted = []int{-1} },
		"out of range":      func(m *AreaRunMeasure) { m.Admitted = []int{0, 3} },
		"duplicate":         func(m *AreaRunMeasure) { m.Admitted = []int{0, 0} },
		"disconnected":      func(m *AreaRunMeasure) { m.Admitted = []int{0, 2} },
		"synthetic gate":    func(m *AreaRunMeasure) { m.Admitted = []int{0, 1} },
	} {
		t.Run(name, func(t *testing.T) {
			table := &tableFake{areas: map[int64]bool{8: true, 6: true}, barriers: map[int64][]int64{7: {42}}}
			p := plannerOn(t, &scripted{}, table)
			p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) { m := areaProof(0); change(&m); return m, nil }}
			a, err := p.read(t.Context(), 0, Route{Edges: lineOf(home, shops, []int64{8, 7, 6})}, home, shops, legEnds{fromEntered: true})
			if err != nil || len(a.refused) != 3 || warnable(a) {
				t.Fatalf("invalid proof: %+v %v", a, err)
			}
		})
	}
}

func TestAreaRunTransitRetry(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, retry  []int64
		marked, areas map[int64]bool
		proof         bool
	}{
		{"outside", []int64{9, 2}, []int64{3, 2}, nil, map[int64]bool{9: true}, false},
		{"after driveway", []int64{8, 9, 2}, []int64{8, 3, 2}, map[int64]bool{8: true}, map[int64]bool{9: true}, false},
		{"after prefix", []int64{8, 9, 2}, []int64{8, 3, 2}, map[int64]bool{9: true}, map[int64]bool{8: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := &tableFake{marked: tc.marked, areas: tc.areas, run: admitted(1, 8)}
			routing := &stepped{table: table, steps: [][]int64{tc.first, tc.retry}}
			p := plannerOn(t, routing, table, AvoidUpTo(2))
			calls := 0
			p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) {
				calls++
				if tc.proof {
					return areaProof(0), nil
				}
				return AreaRunMeasure{}, ErrNoLeastRun
			}}
			leg, err := p.PlanLeg(t.Context(), LegEnd{At: home, EnteredByUser: true}, LegEnd{At: shops, EnteredByUser: true})
			if err != nil || leg.Warned || len(routing.asked) != 2 || calls == 0 || tc.proof && calls != 2 {
				t.Fatalf("retry: %v asked %v calls %d", err, routing.asked, calls)
			}
		})
	}
}

func TestAreaRunNoMixedWarning(t *testing.T) {
	table := &tableFake{areas: map[int64]bool{8: true}, marked: map[int64]bool{9: true}}
	routing := &stepped{table: table, steps: [][]int64{{8, 9, 2}, nil}}
	p := plannerOn(t, routing, table, AvoidUpTo(2))
	p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) { return areaProof(0), nil }}
	_, err := p.PlanLeg(t.Context(), LegEnd{At: home, EnteredByUser: true}, LegEnd{At: shops, EnteredByUser: true})
	if !errors.Is(err, ErrCrossesMarking) || len(routing.asked) != 2 {
		t.Fatalf("mixed warning: %v %v", err, routing.asked)
	}
	a, err := p.read(t.Context(), 0, Route{Edges: lineOf(home, shops, []int64{8, 9, 2})}, home, shops, legEnds{fromEntered: true, toEntered: true})
	if err != nil || len(a.refused) != 1 || warnable(a) {
		t.Fatalf("warning seed: %+v %v", a, err)
	}
	via := provider{ask: func([]Point) (answer, error) { return a, nil }}
	if _, err = p.keepingOff(t.Context(), via, avoidance{}, []feature{featureOf(a.refused[0])}); !errors.Is(err, errUnproven) {
		t.Fatalf("warning replacement: %v", err)
	}
}

func TestAreaRunEnds(t *testing.T) {
	table := &tableFake{areas: map[int64]bool{8: true}}
	p := plannerOn(t, &scripted{}, table)
	calls := 0
	p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) { calls++; return areaProof(0), nil }}
	route := Route{Edges: lineOf(home, shops, []int64{8})}
	a, err := p.read(t.Context(), 0, route, home, shops, legEnds{})
	if err != nil || len(a.refused) != 1 || calls != 0 {
		t.Fatalf("system stop: %+v %v", a, err)
	}
	_, err = p.read(t.Context(), 0, route, northBy(1)(home), shops, legEnds{fromEntered: true, fromUserStop: true})
	if !errors.Is(err, ErrAccessUnchecked) || calls != 0 {
		t.Fatalf("unchecked gap: %v, calls %d", err, calls)
	}
	both := legEnds{fromEntered: true, toEntered: true}
	if _, err = p.read(t.Context(), 0, route, home, shops, both); !errors.Is(err, errUnproven) {
		t.Fatalf("same area claimed twice: %v", err)
	}
	table.marked = map[int64]bool{8: true}
	a, err = p.read(t.Context(), 0, route, home, shops, both)
	if err != nil || !slices.Equal(a.crossings, a.refused) || len(a.refused) != 2 {
		t.Fatalf("fully marked: %+v %v", a, err)
	}
}

func TestAreaRunMixedPrefix(t *testing.T) {
	table := &tableFake{marked: map[int64]bool{8: true}, areas: map[int64]bool{7: true, 8: true}}
	p := plannerOn(t, &scripted{}, table)
	p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) {
		m := areaProof(0, 1, 2)
		m.Ways = []int64{8, 7}
		m.Entry, m.EntrySegment = 10, 0
		return m, nil
	}}
	a, err := p.read(t.Context(), 0, Route{Edges: lineOf(home, shops, []int64{8, 7})}, home, shops, legEnds{fromEntered: true})
	if err != nil || len(a.refused) != 0 || a.runs[0].entry != 10 || !slices.Equal(a.runs[0].ways, []int64{8, 7}) {
		t.Fatalf("mixed prefix: %+v %v", a, err)
	}
}

func TestAreaRunSameEdgeTransit(t *testing.T) {
	table := &tableFake{}
	p := plannerOn(t, &scripted{}, table)
	p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) { return areaProof(0), nil }}
	a := answer{edges: lineOf(home, shops, []int64{8}), crossings: []Crossing{{Kind: "area", OSMType: "r", OSMID: 10}, {Kind: "area", OSMType: "w", OSMID: 11}}}
	err := p.checkRuns(t.Context(), &a, legEnds{fromEntered: true})
	if err != nil || !slices.Equal(a.refused, a.crossings[1:]) || warnable(a) {
		t.Fatalf("same-edge transit: %+v %v", a, err)
	}
}

func TestAreaRunError(t *testing.T) {
	table := &tableFake{areas: map[int64]bool{8: true}}
	p := plannerOn(t, &scripted{}, table)
	failure := errors.New("measurement failed")
	p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) { return areaProof(0), failure }}
	_, err := p.read(t.Context(), 0, Route{Edges: lineOf(home, shops, []int64{8})}, home, shops, legEnds{fromEntered: true})
	if !errors.Is(err, ErrAccessUnchecked) || !errors.Is(err, failure) {
		t.Fatalf("measurement error: %v", err)
	}
}

func TestAreaRunOpposingClaimsOnOneEdge(t *testing.T) {
	table := &tableFake{}
	p := plannerOn(t, &scripted{}, table)
	// Arrival sees the observations reversed. Each proof claims a
	// different area, with no way to establish their relative positions.
	p.markings = areaRunFake{table, func([]Edge, []Crossing) (AreaRunMeasure, error) { return areaProof(0), nil }}
	a := answer{edges: lineOf(home, shops, []int64{8}), crossings: []Crossing{{Kind: "area", OSMType: "r", OSMID: 10}, {Kind: "area", OSMType: "w", OSMID: 11}}}
	err := p.checkRuns(t.Context(), &a, legEnds{fromEntered: true, toEntered: true})
	if !errors.Is(err, errUnproven) {
		t.Fatalf("opposing claims: %+v %v", a, err)
	}
}

func TestAreaRunBoundaryDuplicates(t *testing.T) {
	edges := lineOf(home, shops, []int64{8, 7, 6, 5})
	hits := []Crossing{
		{Edge: 0, Kind: "area", OSMType: "r", OSMID: 10},
		{Edge: 1, Kind: "area", OSMType: "r", OSMID: 10},
		{Edge: 1, Kind: "area", OSMType: "w", OSMID: 11},
		{Edge: 1, Kind: "barrier", OSMType: "n", OSMID: 42},
		{Edge: 2, Kind: "area", OSMType: "r", OSMID: 10},
		{Edge: 2, Kind: "area", OSMType: "w", OSMID: 11},
		{Edge: 2, Kind: "barrier", OSMType: "n", OSMID: 42},
	}
	for _, tc := range []struct {
		name   string
		change func(*AreaRunMeasure, []Crossing)
		want   bool
	}{
		{"two areas and gate", nil, true},
		{"areas without gate", func(m *AreaRunMeasure, _ []Crossing) { m.Admitted = []int{4, 5, 0, 1, 2} }, true},
		{"synthetic cut", func(m *AreaRunMeasure, _ []Crossing) { m.Exit = 0; m.Admitted = []int{0, 1, 2, 4, 5} }, false},
		{"different type", func(_ *AreaRunMeasure, h []Crossing) { h[4].OSMType = "w" }, false},
		{"different ID", func(_ *AreaRunMeasure, h []Crossing) { h[4].OSMID = 12 }, false},
		{"only earlier match", func(m *AreaRunMeasure, _ []Crossing) { m.Admitted = []int{0, 2, 4, 5} }, false},
		{"later edge", func(_ *AreaRunMeasure, h []Crossing) { h[4].Edge = 3 }, false},
		{"missing gate", func(m *AreaRunMeasure, _ []Crossing) { m.Admitted = []int{0, 1, 2, 4, 5, 6} }, false},
		{"other gate", func(_ *AreaRunMeasure, h []Crossing) { h[6].OSMID = 43 }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := areaProof(4, 5, 6, 0, 1, 2, 3)
			m.Ways = []int64{8, 7}
			m.Exit = 42
			h := slices.Clone(hits)
			if tc.change != nil {
				tc.change(&m, h)
			}
			if got := m.valid(edges, h, 0); got != tc.want {
				t.Fatalf("valid = %v, want %v", got, tc.want)
			}
		})
	}
}
