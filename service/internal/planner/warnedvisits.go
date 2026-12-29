package planner

import "slices"

// The ordinary search is independent of every promoted road. Keep its
// occurrences together, even when two pairs have identical coordinates.
type warnedDrive struct {
	load  AccessLoad
	route Journey
}

// Only classification can bind a priced stop to this checked occurrence.
type warnedVisit struct {
	drive   *warnedDrive
	visit   offerVisit
	zone    int32
	network *DrivingStop
}

func (j Journey) unchangedWarning(i int) bool {
	if j.ordinary == nil || j.ordinary.load.ID <= 0 || j.ordinary.load.SHA256 == "" ||
		len(j.Locations) != len(j.Legs)+1 || !j.sameVisits(j.ordinary.route) || len(j.Legs) != len(j.ordinary.route.Legs) {
		return false
	}
	l, original := j.Legs[i], j.ordinary.route.Legs[i]
	return original.Warned && l.Warned && len(original.Marked) > 0 && slices.Equal(l.Marked, original.Marked) &&
		l.areaFrom == original.areaFrom && l.areaTo == original.areaTo && l.same(original)
}

// The forward walk cuts the original edge sequence at each visit. A cut
// inside an edge leaves its suffix for the next interval. Shared stops
// consume nothing. Never split the actual leg or re-count display marks.
type visitPartition struct {
	edges          []Edge
	shape          []Point
	vertex, within int
}

func (p *visitPartition) through(to int) bool {
	if to < p.vertex || to >= len(p.shape) {
		return false
	}
	for p.vertex < to {
		if len(p.edges) == 0 {
			return false
		}
		edge := p.edges[0].Shape
		n := min(to-p.vertex, len(edge)-1-p.within)
		if n <= 0 || !slices.Equal(edge[p.within:p.within+n+1], p.shape[p.vertex:p.vertex+n+1]) {
			return false
		}
		p.vertex += n
		p.within += n
		if p.within == len(edge)-1 {
			p.edges = p.edges[1:]
			p.within = 0
		}
	}
	return true
}
