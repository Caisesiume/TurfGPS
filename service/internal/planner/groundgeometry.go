package planner

import (
	"math"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/peterstace/simplefeatures/geom"
	"github.com/peterstace/simplefeatures/rtree"
)

// GroundGeometry holds the selected feature and its complete referenced
// linework from one publication. Keep the original tags, roles and IDs.
// Missing data withholds the link. A store failure belongs in CheckGround's
// error result.
type GroundGeometry struct {
	Load      AccessLoad
	Relations map[int64]osmpbf.Relation
	Ways      map[int64]osmpbf.Way
	Nodes     map[int64]osmpbf.Node
}

// Require strict interior coverage. A segment can leave a concave surface
// or cross a hole even with both endpoints inside. No snapping, repair or
// inferring continuity from a shared boundary.
func (g *GroundGeometry) covers(s GroundSurface, site GroundSite) bool {
	if g == nil || g.Load != s.load || g.Load != site.Load {
		return false
	}
	rings := g.rings(s)
	if len(rings) == 0 {
		return false
	}
	polygon := geom.NewPolygonXY(rings...)
	if polygon.Validate() != nil || !separateHoles(rings, polygon.ExteriorRing().AsGeometry()) {
		return false
	}
	a, b := site.Stop.At, site.Target
	if !validPoint(a) || !validPoint(b) {
		return false
	}
	link := geom.NewPointXY(a.Longitude, a.Latitude).AsGeometry()
	if a != b {
		link = geom.NewLineStringXY(a.Longitude, a.Latitude, b.Longitude, b.Latitude).AsGeometry()
	}
	return separated(polygon.Boundary().AsGeometry(), link) && geom.Intersects(polygon.AsGeometry(), link)
}

// Exact intersection alone can miss decimal contact after conversion to
// binary coordinates. Withhold separations within one floating-point step
// at the full longitude span. This guard can only remove coverage.
func coordinateStep() float64 { return math.Nextafter(360, math.Inf(1)) - 360 }

func separated(a, b geom.Geometry) bool {
	d, ok := geom.Distance(a, b)
	return ok && d > coordinateStep()
}

// Polygon validation checks crossings. Also withhold a vertex touching
// a non-incident edge within coordinate precision, including a decimal
// contact rounded to a tiny gap. Index edges once per closed ring.
func clearRing(xy []float64) bool {
	n := len(xy)/2 - 1
	items := make([]rtree.BulkItem, n)
	step := coordinateStep()
	for i := range n {
		x, y, u, v := xy[2*i], xy[2*i+1], xy[2*i+2], xy[2*i+3]
		if math.Hypot(x-u, y-v) <= step {
			return false
		}
		items[i] = rtree.BulkItem{RecordID: i, Box: rtree.Box{
			MinX: min(x, u), MinY: min(y, v), MaxX: max(x, u), MaxY: max(y, v),
		}}
	}
	tree := rtree.BulkLoad(items)
	for i := range n {
		x, y := xy[2*i], xy[2*i+1]
		near := rtree.Box{MinX: x - step, MinY: y - step, MaxX: x + step, MaxY: y + step}
		clear := true
		err := tree.RangeSearch(near, func(j int) error {
			if i == j || i == (j+1)%n {
				return nil
			}
			edge := geom.NewLineStringXY(xy[2*j : 2*j+4]...).AsGeometry()
			if !separated(geom.NewPointXY(x, y).AsGeometry(), edge) {
				clear = false
				return rtree.Stop
			}
			return nil
		})
		if err != nil || !clear {
			return false
		}
	}
	return true
}

// Validate hole interiors independently. Some invalid nested rings
// touching at a vertex otherwise pass validation depending on which
// vertex is first. Filled holes must be disjoint in every order.
func separateHoles(rings [][]float64, exterior geom.Geometry) bool {
	var holes []geom.Geometry
	for _, ring := range rings[1:] {
		hole := geom.NewPolygonXY(ring).AsGeometry()
		if !separated(exterior, hole) {
			return false
		}
		for _, other := range holes {
			if !separated(hole, other) {
				return false
			}
		}
		holes = append(holes, hole)
	}
	return true
}

// The first ring must be the outer. Only accept a single exterior and
// complete member ways. Never drop a fragment or silently fill a hole.
func (g *GroundGeometry) rings(s GroundSurface) [][]float64 {
	var ids []int64
	switch s.osmType {
	case "w":
		if actual, ok := GroundWay(g.Load, g.Ways[s.id]); !ok || actual != s {
			return nil
		}
		ids = []int64{s.id}
	case "r":
		r := g.Relations[s.id]
		if actual, ok := GroundRelation(g.Load, r); !ok || actual != s {
			return nil
		}
		ids = make([]int64, 1, len(r.Members))
		for _, m := range r.Members {
			if m.Role == "outer" {
				if ids[0] != 0 {
					return nil
				}
				ids[0] = m.Ref
			} else {
				ids = append(ids, m.Ref)
			}
		}
	default:
		return nil
	}
	rings := make([][]float64, 0, len(ids))
	west, east := 180.0, -180.0
	for _, id := range ids {
		w := g.Ways[id]
		// Tagged member ways can assert an independent, conflicting
		// feature. Withhold until their semantics are resolved.
		if w.ID != id || !simpleRing(w.Nodes) || (s.osmType == "r" && len(w.Tags) != 0) {
			return nil
		}
		xy := make([]float64, 0, len(w.Nodes)*2)
		for _, ref := range w.Nodes {
			n, ok := g.Nodes[ref]
			if !ok || n.ID != ref || !validPoint(Point{Latitude: n.Latitude, Longitude: n.Longitude}) ||
				n.Latitude == 90 || n.Latitude == -90 {
				return nil
			}
			west, east = min(west, n.Longitude), max(east, n.Longitude)
			// These local WGS84 outlines use straight lon/lat segments. Do
			// not treat a dateline crossing as a polygon across the globe.
			if east-west >= 180 {
				return nil
			}
			xy = append(xy, n.Longitude, n.Latitude)
		}
		if !clearRing(xy) {
			return nil
		}
		rings = append(rings, xy)
	}
	return rings
}
