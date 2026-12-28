package accessstore

import (
	"context"
	"math"
	"strconv"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// A run can end inside an engine edge. Reconcile all the observations
// there against the ordered source portions, including the clear suffix.
type areaPrefix struct {
	interiorExit bool
	start        areaStep
	steps        []areaStep
	ways         []int64
	admitted     []int
	exit         areaVertex
}

func (s areaStep) vertex(at float64) areaVertex {
	if at == s.p.lo {
		return s.p.left()
	}
	if at == s.p.hi {
		return s.p.right()
	}
	return areaVertex{}
}

func (g areaGraph) followRun(edges []planner.Edge, hits []planner.Crossing) (areaPrefix, error) {
	var r areaPrefix
	byEdge := make(map[int][]int)
	for j, h := range hits {
		byEdge[h.Edge] = append(byEdge[h.Edge], j)
	}
	for i, e := range edges {
		steps, err := g.place(e, i == 0, i == len(edges)-1)
		if err != nil {
			return areaPrefix{}, err
		}
		if len(steps) == 0 {
			return areaPrefix{}, planner.ErrNoLeastRun
		}
		if i == 0 {
			r.start = steps[0]
		}
		prefix, ok := r.take(steps)
		if !ok {
			return areaPrefix{}, planner.ErrNoLeastRun
		}
		if prefix > 0 {
			if !r.reconcile(steps[:prefix], hits, byEdge[i]) {
				return areaPrefix{}, planner.ErrNoLeastRun
			}
			r.ways = append(r.ways, e.WayID)
		} else if i > 0 {
			// ST_Intersects includes the boundary on both edges. Only an
			// identical observation at the exit can be charged twice.
			for _, j := range byEdge[i] {
				h := hits[j]
				gate := h.Kind == "barrier" && h.OSMID == r.exit.node
				area := h.Kind == "area" && (steps[0].from == 0 && steps[0].p.touchLo || steps[0].from == 1 && steps[0].p.touchHi)
				if r.exit.node > 0 && (gate || area) && duplicateExit(hits, byEdge[i-1], h) {
					r.admitted = append(r.admitted, j)
				}
			}
		}
		if prefix < len(steps) {
			r.interiorExit = prefix > 0
			return r, nil
		}
	}
	return areaPrefix{}, planner.ErrNoLeastRun
}

func duplicateExit(hits []planner.Crossing, indices []int, h planner.Crossing) bool {
	for _, j := range indices {
		if hits[j].Kind == h.Kind && hits[j].OSMID == h.OSMID && hits[j].OSMType == h.OSMType {
			return true
		}
	}
	return false
}

// Walk only by proven adjacency, and stop at the first positive clear
// interval. A second hit in the same edge cannot be split out of the
// engine's crossing record. Withhold the entire observation in that case.
func (r *areaPrefix) take(steps []areaStep) (int, bool) {
	for i, s := range steps {
		if len(r.steps) > 0 && (r.exit == (areaVertex{}) || r.exit != s.vertex(s.from)) {
			return 0, false
		}
		if !s.p.restricted() {
			if len(r.steps) == 0 || !s.p.highway {
				return 0, false
			}
			for _, v := range steps[i:] {
				if v.p.restricted() || !v.p.highway || v.to == v.p.hi && v.p.touchHi || v.to == v.p.lo && v.p.touchLo {
					return 0, false
				}
			}
			return i, true
		}
		// An actual exit cannot be a mid-portion trim.
		r.exit = s.vertex(s.to)
		if r.exit == (areaVertex{}) {
			return 0, false
		}
		r.steps = append(r.steps, s)
	}
	return len(steps), true
}

// The shape check and the clipped source data must name the same features.
// Missing and extraneous area observations both leave the extent unproven.
func (r *areaPrefix) reconcile(steps []areaStep, hits []planner.Crossing, indices []int) bool {
	areas := map[string]bool{}
	nodes := map[int64]bool{}
	for _, s := range steps {
		for _, area := range s.p.areas {
			areas[area] = true
		}
		nodes[s.vertex(s.from).node] = true
		nodes[s.vertex(s.to).node] = true
	}
	marked := steps[0].p.marked
	for _, j := range indices {
		h := hits[j]
		switch h.Kind {
		case "way":
			if !marked || h.OSMID != steps[0].p.way {
				return false
			}
			marked = false
		case "area":
			id := h.OSMType + strconv.FormatInt(h.OSMID, 10)
			if !areas[id] {
				return false
			}
			delete(areas, id)
		case "barrier":
			if h.OSMID <= 0 || !nodes[h.OSMID] {
				return false
			}
		default:
			return false
		}
		r.admitted = append(r.admitted, j)
	}
	return len(areas) == 0 && !marked
}

func (r areaPrefix) measure(ctx context.Context, g areaGraph, back, ahead float64) (planner.AreaRunMeasure, error) {
	least, err := g.least(ctx, r.start, back, ahead)
	if err != nil {
		return planner.AreaRunMeasure{}, err
	}
	m := planner.RunMeasure{Least: least, Exit: r.exit.node, Entry: r.start.vertex(r.start.from).node}
	if m.Entry == 0 {
		m.EntrySegment = r.start.p.seg
	}
	m.Marked = ahead
	if r.start.to < r.start.from {
		m.Marked = back
	}
	for _, s := range r.steps[1:] {
		m.Marked += s.p.metres
	}
	if !(m.Marked > 0 && m.Marked <= m.Least && m.Least <= math.MaxFloat64) {
		return planner.AreaRunMeasure{}, planner.ErrNoLeastRun
	}
	return planner.AreaRunMeasure{RunMeasure: m, Ways: r.ways, Admitted: r.admitted}, nil
}
