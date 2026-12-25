package planner

import (
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/peterstace/simplefeatures/geom"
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
	if polygon.Validate() != nil {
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
	return !geom.Intersects(polygon.Boundary().AsGeometry(), link) && geom.Intersects(polygon.AsGeometry(), link)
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
		rings = append(rings, xy)
	}
	return rings
}
