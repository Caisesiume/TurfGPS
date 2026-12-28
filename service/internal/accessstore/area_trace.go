package accessstore

import (
	"math"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Each distinct shape pair must consume exactly one original segment.
// Synthetic cuts subdivide that traversal, never add engine vertices.
func (g areaGraph) place(edge planner.Edge, first, last bool) ([]areaStep, error) {
	road := traceRoad(edge.WayID, g.ways[edge.WayID])
	shape := slices.Compact(slices.Clone(edge.Shape))
	if len(shape) < 2 || len(shape)-1 > len(road) {
		return nil, planner.ErrNoLeastRun
	}
	for _, pt := range shape {
		if !traceCoordinate(pt) {
			return nil, planner.ErrNoLeastRun
		}
	}
	start, ok := road.anchor(shape[0], first)
	end, valid := road.anchor(shape[len(shape)-1], last)
	if !ok || !valid {
		return nil, planner.ErrNoLeastRun
	}
	forward, n := road.find(shape, start, end)
	slices.Reverse(shape)
	backward, m := road.find(shape, end, start)
	if n+m != 1 {
		return nil, planner.ErrNoLeastRun
	}
	if n == 1 {
		return forward, nil
	}
	slices.Reverse(backward)
	for i := range backward {
		backward[i].from, backward[i].to = backward[i].to, backward[i].from
	}
	return backward, nil
}

// Two means ambiguous, including an unresolved advance on a duplicate.
func (road traceSegments) find(shape []planner.Point, start, end traceAnchor) ([]areaStep, int) {
	var result []areaStep
	for i := 0; i+len(shape)-1 <= len(road); i++ {
		j := i + len(shape) - 1
		steps := road[i:j].match(shape, start, end)
		if len(steps) == 0 {
			continue
		}
		if result != nil || road.ambiguous(i, shape, start, end) {
			return nil, 2
		}
		result = steps
	}
	if result == nil {
		return nil, 0
	}
	return result, 1
}

// Check both neighbours even at the ends of the matched subpath. A
// stationary duplicate may conceal another segment rounded to one point.
func (road traceSegments) ambiguous(i int, shape []planner.Point, start, end traceAnchor) bool {
	base := road[i][0].seg
	for k, pt := range shape {
		if k == 0 && start.seg != 0 || k == len(shape)-1 && end.seg != 0 {
			continue
		}
		j := i + k
		if j > 0 && road[j-1][0].seg == base+k-1 && traceNear(road[j-1][0].start, pt) {
			return true
		}
		if j < len(road) && road[j][0].seg == base+k && traceNear(road[j][0].end, pt) {
			return true
		}
	}
	return false
}

type traceSegments [][]areaPart

func traceCoordinate(p planner.Point) bool {
	return math.Abs(p.Longitude) <= 180 && math.Abs(p.Latitude) <= 90
}

// A sparse connector can supply a contiguous subpath only. Check both
// identities and coordinates where consecutive segments share a node.
func traceRoad(way int64, parts []areaPart) traceSegments {
	var road traceSegments
	seen := map[int64]bool{}
	var prev areaPart
	for len(parts) > 0 {
		p := parts[0]
		if way <= 0 || p.way != way || p.seg <= prev.seg || !traceSource(p, prev, seen) {
			return nil
		}
		n := 0
		for n < len(parts) && parts[n].seg == p.seg {
			n++
		}
		if !tracePartition(parts[:n]) {
			return nil
		}
		road = append(road, parts[:n])
		parts = parts[n:]
		prev = p
	}
	return road
}

func traceSource(p, prev areaPart, seen map[int64]bool) bool {
	if p.a <= 0 || p.b <= 0 || p.a == p.b || seen[p.b] || p.start == p.end || !traceCoordinate(p.start) || !traceCoordinate(p.end) {
		return false
	}
	if prev.seg > 0 && p.seg == prev.seg+1 {
		if prev.b != p.a || prev.end != p.start {
			return false
		}
	} else if seen[p.a] {
		return false
	}
	seen[p.a], seen[p.b] = true, true
	return true
}

func sameTraceSource(p, q areaPart) bool {
	return p.way == q.way && p.a == q.a && p.b == q.b && p.start == q.start && p.end == q.end && p.marked == q.marked && p.highway == q.highway
}

func tracePartition(parts []areaPart) bool {
	src := parts[0]
	lo := 0.0
	for i, p := range parts {
		if !sameTraceSource(p, src) {
			return false
		}
		if p.part != i+1 || p.lo != lo || !(p.hi > lo && p.hi <= 1) || !(p.metres > 0 && p.metres <= math.MaxFloat64) {
			return false
		}
		if i > 0 && parts[i-1].touchHi != p.touchLo {
			return false
		}
		lo = p.hi
	}
	return lo == 1
}

func traceNear(a, b planner.Point) bool {
	return math.Abs(a.Longitude-b.Longitude) <= config.NodeDisplacementDegrees && math.Abs(a.Latitude-b.Latitude) <= config.NodeDisplacementDegrees
}

// Clip against the full rounding box on both axes. The closest point
// alone cannot exclude another segment or the other side of a cut.
type traceAnchor struct {
	seg              int // zero for a real vertex
	fraction, lo, hi float64
}

func (a *traceAnchor) clip(x, delta float64) bool {
	const d = config.NodeDisplacementDegrees
	if delta == 0 {
		return math.Abs(x) <= d
	}
	l, h := (x-d)/delta, (x+d)/delta
	a.lo = max(a.lo, min(l, h))
	a.hi = min(a.hi, max(l, h))
	return a.lo <= a.hi
}

func traceProjection(p areaPart, pt planner.Point) (traceAnchor, bool) {
	x, y := pt.Longitude-p.start.Longitude, pt.Latitude-p.start.Latitude
	dx, dy := p.end.Longitude-p.start.Longitude, p.end.Latitude-p.start.Latitude
	a := traceAnchor{seg: p.seg, hi: 1}
	if !a.clip(x, dx) || !a.clip(y, dy) {
		return traceAnchor{}, false
	}
	a.fraction = (x*dx + y*dy) / (dx*dx + dy*dy)
	return a, true
}

// At an entered end require an exact unique node or one possible
// segment interior, as in runPoint.placement. A cut is never a snap.
func (road traceSegments) anchor(pt planner.Point, trim bool) (traceAnchor, bool) {
	if !trim {
		return traceAnchor{}, true
	}
	var node int64
	var snap traceAnchor
	for _, parts := range road {
		p := parts[0]
		a, ok := traceProjection(p, pt)
		if !ok {
			continue
		}
		switch pt {
		case p.start, p.end:
			id := p.a
			if pt == p.end {
				id = p.b
			}
			if snap.seg != 0 || node != 0 && node != id {
				return traceAnchor{}, false
			}
			node = id
		default:
			if node != 0 || snap.seg != 0 || !(a.lo > 0 && a.hi < 1 && a.fraction >= a.lo && a.fraction <= a.hi) {
				return traceAnchor{}, false
			}
			snap = a
		}
		if a.straddles(parts) {
			return traceAnchor{}, false
		}
	}
	return snap, node != 0 || snap.seg != 0
}

func (a traceAnchor) straddles(parts []areaPart) bool {
	for _, part := range parts {
		if part.hi < 1 && part.hi >= a.lo && part.hi <= a.hi {
			return true
		}
	}
	return false
}

func (road traceSegments) match(shape []planner.Point, start, end traceAnchor) []areaStep {
	if !road.vertices(shape, start.seg != 0, end.seg != 0) {
		return nil
	}
	if start.seg != 0 && start.seg != road[0][0].seg {
		return nil
	}
	if end.seg != 0 && end.seg != road[len(road)-1][0].seg {
		return nil
	}
	if len(road) == 1 && start.seg != 0 && end.seg != 0 && start.hi >= end.lo {
		return nil
	}
	var steps []areaStep
	for _, parts := range road {
		for _, p := range parts {
			from, to := p.lo, p.hi
			if p.seg == start.seg {
				from = max(from, start.fraction)
			}
			if p.seg == end.seg {
				to = min(to, end.fraction)
			}
			if from < to {
				steps = append(steps, areaStep{p: p, from: from, to: to})
			}
		}
	}
	return steps
}

func (road traceSegments) vertices(shape []planner.Point, first, last bool) bool {
	for i, parts := range road {
		p := parts[0]
		if p.seg-road[0][0].seg != i {
			return false
		}
		if i != 0 || !first {
			if !traceNear(p.start, shape[i]) {
				return false
			}
		}
		if i != len(road)-1 || !last {
			if !traceNear(p.end, shape[i+1]) {
				return false
			}
		}
	}
	return true
}
