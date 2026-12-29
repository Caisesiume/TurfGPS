package accessstore

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestWarnedTraceParts(t *testing.T) {
	g := traceFixture()
	drives := [][]planner.Edge{
		{traceEdge(1.75, 1), traceEdge(1, .25)},
		{traceEdge(1.75, 1, .75)},
		{traceEdge(.75, .25)},
	}
	got, err := warnedTraces(g, map[int64]bool{2: true}, drives)
	if err != nil {
		t.Fatal(err)
	}
	first := planner.SourceSpan{WayID: 7, Segment: 1, A: 2, B: 3, From: .75, To: 0, GateA: true}
	second := planner.SourceSpan{WayID: 7, Segment: 0, A: 1, B: 2, From: 1, To: .5, GateB: true}
	third := second
	third.From, third.To = .5, .25
	arrival, departure := second, second
	arrival.To, departure.From = .75, .75
	want := [][]planner.SourceSpan{{first, second, third}, {first, arrival}, {departure, third}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestWarnedTraceWithheld(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(areaGraph)
		edges  []planner.Edge
	}{
		{"missing", func(g areaGraph) { delete(g.ways, 7) }, nil},
		{"unknown beyond drive", func(g areaGraph) { g.unknown[3] = true }, nil},
		{"non highway beyond drive", func(g areaGraph) { g.ways[7][2].highway = false }, nil},
		{"gap beyond drive", func(g areaGraph) { g.ways[7][2].seg = 3 }, nil},
		{"missing prefix", func(g areaGraph) { g.ways[7] = g.ways[7][2:] }, []planner.Edge{traceEdge(1, 2)}},
		{"cut ambiguity", nil, []planner.Edge{traceEdge(0, .5)}},
		{"internal trim", nil, []planner.Edge{traceEdge(0, .75), traceEdge(.75, 1)}},
		{"disconnected", nil, []planner.Edge{traceEdge(0, 1), traceEdge(2, 1)}},
		{"coincident distinct nodes", func(g areaGraph) {
			p := g.ways[7][2]
			p.way, p.seg, p.a = 8, 1, 4
			g.ways[8] = []areaPart{p}
		}, []planner.Edge{traceEdge(0, 1), {WayID: 8, Shape: traceEdge(1, 2).Shape}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := traceFixture()
			g.unknown = make(map[int64]bool)
			if tc.change != nil {
				tc.change(g)
			}
			edges := tc.edges
			if edges == nil {
				edges = []planner.Edge{traceEdge(0, 1)}
			}
			got, err := warnedTraces(g, nil, [][]planner.Edge{edges, edges, edges})
			if got != nil || !errors.Is(err, planner.ErrNoLeastRun) {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}
