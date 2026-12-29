package accessload

import (
	"math"
	"slices"

	"github.com/peterstace/simplefeatures/geom"
	"github.com/peterstace/simplefeatures/rtree"
)

// Join only at OSM node IDs, in either direction. A branch, missing role
// or incomplete ring makes the entire outline unavailable. Never repair
// the linework or use the filled access exclusion for positive evidence.
func (p *nodesPass) parkingOutline(parts [][]int64, roles []string) string {
	if len(parts) == 0 || len(parts) != len(roles) {
		return ""
	}
	ends := map[int64][]int{}
	for i, part := range parts {
		if len(part) < 2 || (roles[i] != "outer" && roles[i] != "inner") {
			return ""
		}
		for _, id := range []int64{part[0], part[len(part)-1]} {
			ends[id] = append(ends[id], i)
		}
	}
	for _, pair := range ends {
		if len(pair) != 2 {
			return ""
		}
	}

	used := make([]bool, len(parts))
	var rings []parkingRing
	for i, part := range parts {
		if used[i] {
			continue
		}
		start := part[0]
		at := start
		var ring []int64
		for j := i; ; {
			if used[j] || roles[j] != roles[i] {
				return ""
			}
			used[j] = true
			nodes := parts[j]
			if nodes[0] != at {
				// Never reverse the original access linework.
				nodes = slices.Clone(nodes)
				slices.Reverse(nodes)
			}
			ring = append(ring, nodes[:len(nodes)-1]...)
			at = nodes[len(nodes)-1]
			if at == start {
				break
			}
			pair := ends[at]
			j = pair[0]
			if used[j] {
				j = pair[1]
			}
		}
		poly, ok := p.parkingPolygon(ring)
		if !ok {
			return ""
		}
		rings = append(rings, parkingRing{poly, roles[i]})
	}
	return parkingMultiPolygon(rings)
}

// Validate before using planar containment. Longitude wrap or a pole
// would make the geographic interpretation ambiguous.
func (p *nodesPass) parkingPolygon(ring []int64) (geom.Polygon, bool) {
	if len(ring) < 3 {
		return geom.Polygon{}, false
	}
	xy := make([]float64, 0, 2*(len(ring)+1))
	prev := p.coords[ring[len(ring)-1]]
	for _, id := range ring {
		c, ok := p.coords[id]
		if !ok || !(math.Abs(c[0]) <= 180 && math.Abs(c[1]) < 90) || c == prev || math.Abs(c[0]-prev[0]) >= 180 {
			return geom.Polygon{}, false
		}
		xy = append(xy, c[0], c[1])
		prev = c
	}
	xy = append(xy, xy[0], xy[1])
	poly := geom.NewPolygonXY(xy)
	return poly, poly.Validate() == nil && poly.Area() > 0
}

type parkingRing struct {
	poly geom.Polygon
	role string
}

// Only rings with intersecting envelopes can touch, cross or nest.
// BulkLoad may reorder items, so use the original ring IDs for both sides.
func checkParkingPairs(rings []parkingRing, check func(i, j int) bool) bool {
	if len(rings) < 2 {
		return true
	}
	items := make([]rtree.BulkItem, len(rings))
	for i, r := range rings {
		box, ok := r.poly.Envelope().AsBox()
		if !ok {
			return false
		}
		items[i] = rtree.BulkItem{Box: box, RecordID: i}
	}
	tree := rtree.BulkLoad(items)
	for _, item := range items {
		i := item.RecordID
		valid := true
		err := tree.RangeSearch(item.Box, func(j int) error {
			if i < j && !check(i, j) {
				valid = false
				return rtree.Stop
			}
			return nil
		})
		if err != nil || !valid {
			return false
		}
	}
	return true
}

// Disjoint boundaries make a single vertex sufficient to determine nesting.
// Roles must alternate, including islands inside holes.
func parkingMultiPolygon(rings []parkingRing) string {
	lines := make([][]geom.LineString, len(rings))
	parents := make([]int, len(rings))
	for i, r := range rings {
		parents[i] = -1
		if r.role == "outer" {
			lines[i] = []geom.LineString{r.poly.ExteriorRing()}
		}
	}
	considerParent := func(i, j int) {
		parent := parents[i]
		vertex := rings[i].poly.ExteriorRing().StartPoint()
		if geom.Intersects(rings[j].poly.AsGeometry(), vertex.AsGeometry()) &&
			(parent < 0 || rings[j].poly.Area() < rings[parent].poly.Area()) {
			parents[i] = j
		}
	}
	if !checkParkingPairs(rings, func(i, j int) bool {
		if geom.Intersects(rings[i].poly.ExteriorRing().AsGeometry(), rings[j].poly.ExteriorRing().AsGeometry()) {
			return false
		}
		considerParent(i, j)
		considerParent(j, i)
		return true
	}) {
		return ""
	}
	for i, r := range rings {
		parent := parents[i]
		edge := r.poly.ExteriorRing()
		if parent >= 0 && rings[parent].role == r.role {
			return ""
		}
		if r.role == "inner" {
			if parent < 0 {
				return ""
			}
			lines[parent] = append(lines[parent], edge)
		}
	}
	var polygons []geom.Polygon
	for _, part := range lines {
		if len(part) > 0 {
			polygons = append(polygons, geom.NewPolygon(part))
		}
	}
	mp := geom.NewMultiPolygon(polygons)
	if mp.IsEmpty() || mp.Validate() != nil {
		return ""
	}
	return mp.ForceCCW().AsText()
}
