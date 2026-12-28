package accessstore

import (
	"container/heap"
	"context"
	"math"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Dense indices let us reuse run.go's frontier without conflating source
// nodes with cuts, even where two roads have identical coordinates.
type areaJunction struct {
	arcs          []arc
	exit, unknown bool
	distance      float64
}

func (g areaGraph) least(ctx context.Context, start areaStep, back, ahead float64) (float64, error) {
	if !validAreaSeeds(start, back, ahead) {
		return 0, planner.ErrNoLeastRun
	}

	ids := make(map[areaVertex]int64)
	var nodes areaNetwork
	index := func(v areaVertex) int64 {
		if id, ok := ids[v]; ok {
			return id
		}
		id := int64(len(nodes))
		ids[v] = id
		nodes = append(nodes, areaJunction{unknown: v.node != 0 && g.unknown[v.node], distance: math.Inf(1)})
		return id
	}

	// Replace the starting portion by the two outward seeds. Returning
	// through the start cannot improve either distance.
	q := &frontier{}
	for _, parts := range g.ways {
		for _, p := range parts {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			a, b := index(p.left()), index(p.right())
			if !linkAreaPart(nodes, q, a, b, p, start.p, back, ahead) {
				return 0, planner.ErrNoLeastRun
			}
		}
	}
	return nearestAreaExit(ctx, nodes, q)
}

func linkAreaPart(nodes areaNetwork, q *frontier, a, b int64, p, start areaPart, back, ahead float64) bool {
	if !positiveAreaLength(p.metres) {
		return false
	}
	switch {
	case p.way == start.way && p.seg == start.seg && p.part == start.part:
		if q.Len() != 0 || !sameLeastPart(p, start) {
			return false
		}
		nodes.offer(q, a, back)
		nodes.offer(q, b, ahead)
	case p.restricted():
		nodes[a].arcs = append(nodes[a].arcs, arc{to: b, m: p.metres})
		nodes[b].arcs = append(nodes[b].arcs, arc{to: a, m: p.metres})
	case p.highway:
		nodes[a].exit, nodes[b].exit = true, true
	}
	return true
}

func positiveAreaLength(m float64) bool { return m > 0 && m <= math.MaxFloat64 }
func sameLeastPart(p, s areaPart) bool {
	return p.restricted() && p.left() == s.left() && p.right() == s.right() &&
		p.lo == s.lo && p.hi == s.hi && p.metres == s.metres
}

func validAreaSeeds(s areaStep, back, ahead float64) bool {
	p := s.p
	if !p.restricted() || !(p.lo <= s.from && s.from <= p.hi && p.lo <= s.to && s.to <= p.hi && s.from != s.to) {
		return false
	}
	switch s.from {
	case p.lo:
		return back == 0 && ahead == p.metres
	case p.hi:
		return ahead == 0 && back == p.metres
	default:
		return positiveAreaLength(back) && positiveAreaLength(ahead)
	}
}

type areaNetwork []areaJunction

func (nodes areaNetwork) offer(q *frontier, id int64, m float64) {
	j := &nodes[id]
	if m < j.distance {
		j.distance = m
		heap.Push(q, reached{node: id, m: m})
	}
}

func nearestAreaExit(ctx context.Context, nodes areaNetwork, q *frontier) (float64, error) {
	// Keep the first settled exit, but check the entire restricted component
	// for incomplete incidences. Clear continuations are never traversed.
	best := math.Inf(1)
	for q.Len() > 0 {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		cur := heap.Pop(q).(reached)
		j := &nodes[cur.node]
		if cur.m != j.distance {
			continue
		}
		if j.unknown {
			return 0, planner.ErrNoLeastRun
		}
		if j.exit {
			best = min(best, cur.m)
		}
		for _, a := range j.arcs {
			if nodes[a.to].distance <= cur.m {
				continue
			}
			m := cur.m + a.m
			if math.IsInf(m, 1) {
				return 0, planner.ErrNoLeastRun
			}
			nodes.offer(q, a.to, m)
		}
	}
	if math.IsInf(best, 1) {
		return 0, planner.ErrNoLeastRun
	}
	return best, nil
}
