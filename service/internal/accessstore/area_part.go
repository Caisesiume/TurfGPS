package accessstore

import "github.com/Caisesiume/TurfGPS/service/internal/planner"

// An interior cut joins only its two neighbouring portions. Only a source
// node can join independent ways, regardless of coordinate coincidence.
type areaVertex struct {
	node, way int64
	seg, cut  int
}

type areaPart struct {
	way              int64
	seg, part        int
	a, b             int64
	start, end       planner.Point
	lo, hi, metres   float64
	highway, marked  bool
	areas            []string
	touchLo, touchHi bool
}

type areaStep struct {
	p        areaPart
	from, to float64
}

type areaGraph struct {
	ways    map[int64][]areaPart
	unknown map[int64]bool
}

func (p areaPart) restricted() bool { return p.marked || len(p.areas) != 0 }

func (p areaPart) left() areaVertex {
	if p.lo == 0 {
		return areaVertex{node: p.a}
	}
	return areaVertex{way: p.way, seg: p.seg, cut: p.part - 1}
}

func (p areaPart) right() areaVertex {
	if p.hi == 1 {
		return areaVertex{node: p.b}
	}
	return areaVertex{way: p.way, seg: p.seg, cut: p.part}
}
