package accessstore

import (
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestPrefixAtSharedBoundary(t *testing.T) {
	g := traceFixture()
	p, q := g.ways[7][0], g.ways[7][2]
	p.hi = 1
	q.touchLo = true
	g.ways[7] = []areaPart{p, q}
	edges := []planner.Edge{traceEdge(.4, 1), traceEdge(1, 2)}
	a := planner.Crossing{Kind: "area", OSMType: "w", OSMID: 1}
	b := a
	b.Edge = 1
	r, err := g.followRun(edges, []planner.Crossing{a, b})
	if err != nil || r.exit.node != 2 || !slices.Equal(r.admitted, []int{0, 1}) {
		t.Fatalf("duplicate boundary hit %v: %v", r.admitted, err)
	}
	for _, other := range []planner.Crossing{{Edge: 1, Kind: "area", OSMID: 1, OSMType: "r"}, {Edge: 1, Kind: "barrier", OSMID: 2, OSMType: "n"}} {
		r, err = g.followRun(edges, []planner.Crossing{a, other})
		if err == nil && slices.Contains(r.admitted, 1) {
			t.Fatalf("unrelated crossing admitted %+v", other)
		}
	}
}

func TestPrefixGeographicExit(t *testing.T) {
	hit := planner.Crossing{Kind: "area", OSMType: "w", OSMID: 1}
	for _, reverse := range []bool{false, true} {
		g := traceFixture()
		e := traceEdge(.2, 1, 2)
		if reverse {
			for i := range g.ways[7] {
				p := &g.ways[7][i]
				p.start.Longitude, p.end.Longitude = 2-p.start.Longitude, 2-p.end.Longitude
			}
			e = traceEdge(1.8, 1, 0)
		}
		r, err := g.followRun([]planner.Edge{e}, []planner.Crossing{hit})
		if err != nil {
			t.Fatal(err)
		}
		m, err := r.measure(t.Context(), g, 20, 30)
		if err != nil || m.Exit != 0 || m.EntrySegment != 1 || m.Marked != 30 || m.Least != 30 {
			t.Fatalf("cut %+v: %v", m, err)
		}
		g.unknown = map[int64]bool{1: true}
		if _, err = r.measure(t.Context(), g, 20, 30); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatal("unknown incidence did not withhold")
		}
		g.unknown = nil
		g.ways[9] = []areaPart{{way: 9, seg: 1, part: 1, a: 1, b: 4, hi: 1, highway: true, metres: 1}}
		if _, err = r.measure(t.Context(), g, 20, 30); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatal("shorter alternative ignored")
		}
	}
}

func TestPrefixRefusesUnexplainedCrossings(t *testing.T) {
	hit := planner.Crossing{Kind: "area", OSMType: "w", OSMID: 1}
	edges := []planner.Edge{traceEdge(.2, 1, 2)}
	for _, hits := range [][]planner.Crossing{nil, {{Kind: "area", OSMType: "r", OSMID: 1}}, {hit, {Kind: "barrier", OSMID: 2}}, {hit, hit}} {
		if _, err := traceFixture().followRun(edges, hits); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatalf("admitted %v", hits)
		}
	}
	g := traceFixture()
	g.ways[7][2].areas = []string{"w1"}
	if _, err := g.followRun(edges, []planner.Crossing{hit}); !errors.Is(err, planner.ErrNoLeastRun) {
		t.Fatal("admitted reentry")
	}
}
