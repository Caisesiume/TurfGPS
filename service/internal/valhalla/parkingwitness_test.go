package valhalla

import (
	"math"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestDirectedPath(t *testing.T) {
	a := planner.Point{Latitude: 57, Longitude: 11}
	b := planner.Point{Latitude: 57.000001, Longitude: 11.000002}
	c := planner.Point{Latitude: 57, Longitude: 11.000003}
	d := planner.Point{Latitude: 57, Longitude: 11.000004}
	way := func(id int64, ids ...int64) osmpbf.Way {
		return osmpbf.Way{ID: id, Nodes: ids, Tags: map[string]string{"oneway": "yes"}}
	}
	edge := func(id int64, points ...planner.Point) planner.Edge {
		return planner.Edge{WayID: id, Shape: points}
	}
	full := []Segment{{11, 0, 1, 2}, {11, 1, 2, 3}, {12, 0, 3, 4}}
	reverse := []Segment{{11, 1, 3, 2}, {11, 0, 2, 1}}
	type fixture struct {
		edges []planner.Edge
		ways  map[int64]osmpbf.Way
		nodes map[int64]planner.Point
	}
	for _, tc := range []struct {
		name   string
		change func(f *fixture)
		want   []Segment
	}{
		{"bend and way boundary", nil, full},
		{"split way", func(f *fixture) { f.edges = []planner.Edge{edge(11, a, b), edge(11, b, c), edge(12, c, d)} }, full},
		{"inner departure", func(f *fixture) { f.edges[0] = edge(11, b, c) }, full[1:]},
		{"outer duplicates", func(f *fixture) { f.edges = []planner.Edge{edge(11, a, a, b, c), edge(12, c, d, d)} }, full},
		{"source quantization", func(f *fixture) { f.nodes[2] = planner.Point{Latitude: 57.0000009, Longitude: 11.0000021} }, full},
		{"bidirectional forward bend", func(f *fixture) { f.ways[11].Tags["oneway"] = "no" }, full},
		{"bidirectional reverse bend", func(f *fixture) {
			f.ways[11].Tags["oneway"] = "no"
			f.edges = []planner.Edge{edge(11, c, b, a)}
		}, reverse},
		{"bidirectional split reverse", func(f *fixture) {
			f.ways[11].Tags["oneway"] = "no"
			f.edges = []planner.Edge{edge(11, c, b), edge(11, b, a)}
		}, reverse},
		{"reverse only bend", func(f *fixture) {
			f.ways[11].Tags["oneway"] = "-1"
			f.edges = []planner.Edge{edge(11, c, b, a)}
		}, reverse},
		{"bidirectional backtrack", func(f *fixture) {
			f.ways[11].Tags["oneway"] = "no"
			f.edges = []planner.Edge{edge(11, a, b, a)}
		}, nil},
		{"split backtrack", func(f *fixture) {
			f.ways[11].Tags["oneway"] = "no"
			f.edges = []planner.Edge{edge(11, c, b), edge(11, b, c)}
		}, nil},
		{"same source pair opposite directions", func(f *fixture) {
			f.ways[13] = way(13, 2, 3)
			f.ways[13].Tags["oneway"] = "-1"
		}, nil},
		{"same directed pair opposite source orders", func(f *fixture) {
			f.ways[13] = way(13, 3, 2)
			f.ways[13].Tags["oneway"] = "-1"
		}, nil},
		{"ambiguous reverse of bidirectional way", func(f *fixture) {
			f.ways[11].Tags["oneway"] = "no"
			f.ways[13] = way(13, 3, 2)
		}, nil},
		{"empty", func(f *fixture) { f.edges = nil }, nil},
		{"reverse", func(f *fixture) { f.edges = []planner.Edge{edge(11, c, b, a)} }, nil},
		{"mixed", func(f *fixture) { f.edges[0] = edge(11, a, b, a) }, nil},
		{"backtrack across ways", func(f *fixture) { f.ways[12] = way(12, 3, 2); f.edges[1] = edge(12, c, b) }, nil},
		{"skipped bend", func(f *fixture) { f.edges[0] = edge(11, a, c) }, nil},
		{"wrong way", func(f *fixture) { f.edges[0].WayID = 12 }, nil},
		{"gap", func(f *fixture) { f.edges[0] = edge(11, a, b) }, nil},
		{"missing way", func(f *fixture) { delete(f.ways, 12) }, nil},
		{"missing source outside stretch", func(f *fixture) { f.edges[0] = edge(11, b, c); delete(f.nodes, 1) }, nil},
		{"alias", func(f *fixture) { f.ways[11] = way(13, 1, 2, 3) }, nil},
		{"invalid way", func(f *fixture) { delete(f.ways, 11); f.ways[0] = way(0, 1, 2, 3); f.edges[0].WayID = 0 }, nil},
		{"invalid node", func(f *fixture) { delete(f.nodes, 1); f.nodes[-1] = a; f.ways[11] = way(11, -1, 2, 3) }, nil},
		{"repeated occurrence", func(f *fixture) { f.ways[11] = way(11, 1, 2, 3, 2, 3) }, nil},
		{"duplicate pair", func(f *fixture) { f.ways[13] = way(13, 2, 3) }, nil},
		{"coincident junction", func(f *fixture) { f.nodes[5] = c; f.ways[12] = way(12, 5, 4) }, nil},
		{"quantized collision", func(f *fixture) { f.nodes[5] = planner.Point{Latitude: 57.0000001, Longitude: 11} }, nil},
		{"bad coordinate", func(f *fixture) { f.nodes[1] = planner.Point{Latitude: math.NaN()} }, nil},
		{"unknown direction", func(f *fixture) { f.ways[12].Tags["oneway"] = "maybe" }, nil},
		{"forward on reverse only", func(f *fixture) { f.ways[12].Tags["oneway"] = "-1" }, nil},
		{"missing direction", func(f *fixture) { delete(f.ways[12].Tags, "oneway") }, nil},
		{"partial", func(f *fixture) { f.edges[0].Shape[0].Latitude += 0.0000001 }, nil},
		{"single vertex", func(f *fixture) { f.edges[1] = edge(12, c) }, nil},
		{"zero stretch", func(f *fixture) { f.edges[1] = edge(12, c, c) }, nil},
		{"interior duplicate", func(f *fixture) { f.edges[0] = edge(11, a, b, b, c) }, nil},
		{"boundary duplicate", func(f *fixture) { f.edges[1] = edge(12, c, c, d) }, nil},
		{"triple endpoint", func(f *fixture) { f.edges[1] = edge(12, c, d, d, d) }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture{[]planner.Edge{edge(11, a, b, c), edge(12, c, d)}, map[int64]osmpbf.Way{11: way(11, 1, 2, 3), 12: way(12, 3, 4)}, map[int64]planner.Point{1: a, 2: b, 3: c, 4: d}}
			if tc.change != nil {
				tc.change(&f)
			}
			got, err := DirectedPath(f.edges, f.ways, f.nodes)
			if (err != nil) != (tc.want == nil) || !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
