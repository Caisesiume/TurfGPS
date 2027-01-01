package valhalla

import (
	"errors"
	"fmt"
	"math"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Segment identifies Way.Nodes[Index:Index+2] in the original source.
// From and To follow travel order, which can run opposite to source order.
type Segment struct {
	Way      int64
	Index    int
	From, To int64
}

type nodePair struct{ from, to int64 }

// DirectedPath binds decoded car edge_walk shapes to a supplied offline
// extract. Vertices, source pairs and directed steps must each be unique.
// Only explicit oneway=yes, no and -1 describe geometry here. A match says
// nothing about access, turn restrictions or parking legality.
func DirectedPath(edges []planner.Edge, ways map[int64]osmpbf.Way, nodes map[int64]planner.Point) ([]Segment, error) {
	if len(edges) == 0 {
		return nil, errors.New("empty edge walk")
	}
	vertices, pairs, err := indexWitness(ways, nodes)
	if err != nil {
		return nil, err
	}

	var path []Segment
	seen := make(map[int64]bool)
	var last int64
	for i, e := range edges {
		shape := e.Shape
		// A snapped endpoint can appear twice. Never collapse an internal
		// vertex, an edge boundary, or an entire zero-length stretch.
		if i == 0 && len(shape) > 2 && shape[0] == shape[1] {
			shape = shape[1:]
		}
		if n := len(shape); i == len(edges)-1 && n > 2 && shape[n-1] == shape[n-2] {
			shape = shape[:n-1]
		}
		if len(shape) < 2 {
			return nil, fmt.Errorf("edge %d: incomplete shape", i)
		}
		from, ok := vertices[shape[0]]
		if !ok || (i > 0 && from != last) {
			return nil, fmt.Errorf("edge %d: unknown or disconnected start", i)
		}
		seen[from] = true
		for j, p := range shape[1:] {
			to := vertices[p]
			segment, ok := pairs[nodePair{from, to}]
			if !ok || segment.Way != e.WayID || seen[to] {
				return nil, fmt.Errorf("edge %d way %d: unmatched or repeated step at vertex %d", i, e.WayID, j+1)
			}
			path = append(path, segment)
			seen[to] = true
			from = to
		}
		last = from
	}
	return path, nil
}

func indexWitness(ways map[int64]osmpbf.Way, nodes map[int64]planner.Point) (map[planner.Point]int64, map[nodePair]Segment, error) {
	// Quantize only the source. Engine vertices must already be exact
	// decodeShape values, so an off-grid partial endpoint cannot round in.
	vertices := make(map[planner.Point]int64, len(nodes))
	for id, p := range nodes {
		if id <= 0 || !(math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180) {
			return nil, nil, fmt.Errorf("invalid source node %d", id)
		}
		p.Latitude = math.Round(p.Latitude*shapePrecision) / shapePrecision
		p.Longitude = math.Round(p.Longitude*shapePrecision) / shapePrecision
		if other, ok := vertices[p]; ok {
			return nil, nil, fmt.Errorf("nodes %d and %d coincide at polyline6 precision", other, id)
		}
		vertices[p] = id
	}
	// Two ways can share a source pair even when their travel directions differ.
	source := make(map[nodePair]bool)
	pairs := make(map[nodePair]Segment)
	for id, w := range ways {
		if id <= 0 || w.ID != id || len(w.Nodes) < 2 {
			return nil, nil, fmt.Errorf("invalid source way %d (ID %d)", id, w.ID)
		}
		direction := w.Tags["oneway"]
		if direction != "yes" && direction != "no" && direction != "-1" {
			return nil, nil, fmt.Errorf("way %d: unsupported oneway %q", id, direction)
		}
		used := make(map[int64]bool, len(w.Nodes))
		for i, n := range w.Nodes {
			if _, ok := nodes[n]; !ok || used[n] {
				return nil, nil, fmt.Errorf("way %d: missing or repeated node %d", id, n)
			}
			used[n] = true
			if i == 0 {
				continue
			}
			pair := nodePair{w.Nodes[i-1], n}
			if source[pair] {
				return nil, nil, fmt.Errorf("duplicate source pair %d to %d", pair.from, n)
			}
			source[pair] = true
			steps := []nodePair{pair}
			reverse := nodePair{n, pair.from}
			switch direction {
			case "-1":
				steps[0] = reverse
			case "no":
				steps = append(steps, reverse)
			}
			for _, step := range steps {
				if _, ok := pairs[step]; ok {
					return nil, nil, fmt.Errorf("duplicate directed step %d to %d", step.from, step.to)
				}
				pairs[step] = Segment{Way: id, Index: i - 1, From: step.from, To: step.to}
			}
		}
	}
	return vertices, pairs, nil
}
