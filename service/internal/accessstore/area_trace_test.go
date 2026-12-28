package accessstore

import (
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func traceFixture() areaGraph {
	p := areaPart{way: 7, seg: 1, part: 1, a: 1, b: 2, end: planner.Point{Longitude: 1}, hi: .5, metres: 50, highway: true, areas: []string{"w1"}, touchHi: true}
	q := p
	q.part, q.lo, q.hi, q.areas, q.touchLo, q.touchHi = 2, .5, 1, nil, true, false
	r := areaPart{way: 7, seg: 2, part: 1, a: 2, b: 3, start: p.end, end: planner.Point{Longitude: 2}, hi: 1, metres: 100, highway: true}
	return areaGraph{ways: map[int64][]areaPart{7: {p, q, r}}}
}

func traceEdge(xs ...float64) planner.Edge {
	e := planner.Edge{WayID: 7}
	for _, x := range xs {
		e.Shape = append(e.Shape, planner.Point{Longitude: x})
	}
	return e
}

func TestAreaTrace(t *testing.T) {
	d := config.NodeDisplacementDegrees / 2
	for _, tc := range []struct {
		name        string
		edge        planner.Edge
		first, last bool
		want        [][4]float64
	}{
		{"both trims", traceEdge(.25, .75), true, true, [][4]float64{{1, 1, .25, .5}, {1, 2, .5, .75}}},
		{"reverse", traceEdge(1.75, 1, .25), true, true, [][4]float64{{2, 1, .75, 0}, {1, 2, 1, .5}, {1, 1, .5, .25}}},
		{"vertices", traceEdge(d, 1, 1, 2-d), false, false, [][4]float64{{1, 1, 0, .5}, {1, 2, .5, 1}, {2, 1, 0, 1}}},
		{"exact", traceEdge(1, 0), true, true, [][4]float64{{1, 2, 1, .5}, {1, 1, .5, 0}}},
		{"start", traceEdge(.25, 1), true, false, [][4]float64{{1, 1, .25, .5}, {1, 2, .5, 1}}},
		{"end", traceEdge(1, .75), false, true, [][4]float64{{1, 2, 1, .75}}},
		{"uncertain cut", traceEdge(.5-d, 1), true, false, nil},
		{"on cut", traceEdge(1, .5), false, true, nil},
		{"uncertain order", traceEdge(.25, .25+d), true, true, nil},
		{"two possible segments", traceEdge(1+d, 2), true, false, nil},
		{"unexpected trim", traceEdge(0, .25), false, false, nil},
		{"skipped", traceEdge(.25, 1.75), true, true, nil},
		{"turn back", traceEdge(0, 1, .25), true, true, nil},
		{"repeated crossing", traceEdge(0, 1, 0, 1), false, false, nil},
		{"no distance", traceEdge(1, 1), false, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := traceFixture().place(tc.edge, tc.first, tc.last)
			if tc.want == nil {
				if !errors.Is(err, planner.ErrNoLeastRun) || len(got) != 0 {
					t.Fatalf("got %v, %v", got, err)
				}
				return
			}
			if err != nil || len(got) != len(tc.want) {
				t.Fatalf("got %v, %v", got, err)
			}
			for i, s := range got {
				if v := [4]float64{float64(s.p.seg), float64(s.p.part), s.from, s.to}; v != tc.want[i] {
					t.Errorf("step %d got %v want %v", i, v, tc.want[i])
				}
			}
		})
	}
}

func TestAreaTraceInvalidSource(t *testing.T) {
	for name, change := range map[string]func([]areaPart){
		"gap":             func(p []areaPart) { p[1].lo = .6 },
		"overlap":         func(p []areaPart) { p[1].lo = .4 },
		"missing cut":     func(p []areaPart) { p[1].part++ },
		"reordered":       func(p []areaPart) { p[0], p[1] = p[1], p[0] },
		"missing segment": func(p []areaPart) { p[2].seg++ },
		"wrong node":      func(p []areaPart) { p[2].a = 4 },
		"loop":            func(p []areaPart) { p[2].b = 1 },
		"changed source":  func(p []areaPart) { p[1].end.Longitude += .1 },
	} {
		t.Run(name, func(t *testing.T) {
			g := traceFixture()
			change(g.ways[7])
			if _, err := g.place(traceEdge(0, 1, 2), false, false); !errors.Is(err, planner.ErrNoLeastRun) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestAreaTraceRoundedNeighbour(t *testing.T) {
	g := traceFixture()
	g.ways[7][2].end.Longitude = 1 + config.NodeDisplacementDegrees/2
	for _, edge := range []planner.Edge{traceEdge(0, 1, 1), traceEdge(1, 1, 0)} {
		if _, err := g.place(edge, false, false); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatalf("ambiguous stationary snap got %v", err)
		}
	}
}
