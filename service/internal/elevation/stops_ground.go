package elevation

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/peterstace/simplefeatures/geom"
)

// A node or way repeated across reviews must still describe the same
// object. Retain the original tags and ordered references for GroundWay.
type stopSurfaces struct {
	ways  map[int64]osmpbf.Way
	nodes map[int64]planner.Point
}

func newStopSurfaces() stopSurfaces {
	return stopSurfaces{ways: make(map[int64]osmpbf.Way), nodes: make(map[int64]planner.Point)}
}

func (s stopSurfaces) read(r *clearanceReader, site planner.GroundSite, review string) (planner.GroundEvidence, bool) {
	var empty planner.GroundEvidence
	facts := r.row()
	if len(facts) != 7 || facts[0] != "ground" || facts[1] != "clear" || facts[2] != "clear" ||
		facts[3] != "conflicts-clear" || facts[4] != "known-surface" || facts[5] != "complete-compatible" ||
		!surveyToken.MatchString(facts[6]) || facts[6] == review {
		return empty, false
	}
	f := r.row()
	if len(f) < 3 || f[0] != "way" {
		return empty, false
	}
	w := osmpbf.Way{ID: clearanceID(f[1], 64), Tags: make(map[string]string)}
	for _, tag := range f[2:] {
		k, v, ok := strings.Cut(tag, "=")
		if !ok || k == "" || v == "" || w.Tags[k] != "" || !utf8.ValidString(v) || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return empty, false
		}
		w.Tags[k] = v
	}
	if w.ID == 0 || w.Tags["area:highway"] != "service" {
		return empty, false
	}
	g := &planner.GroundGeometry{Load: site.Load, Nodes: make(map[int64]osmpbf.Node)}
	var xy []float64
	west, east := 180.0, -180.0
	for {
		f = r.row()
		if len(f) != 3 || len(w.Nodes) >= maxDirectionSteps {
			return empty, false
		}
		id := clearanceID(f[0], 64)
		p, ok := clearancePoint(f[1], f[2])
		if id == 0 || !ok || p.Latitude == 90 || p.Latitude == -90 {
			return empty, false
		}
		if prior, known := s.nodes[id]; known && prior != p {
			return empty, false
		}
		s.nodes[id] = p
		g.Nodes[id] = osmpbf.Node{ID: id, Latitude: p.Latitude, Longitude: p.Longitude}
		w.Nodes = append(w.Nodes, id)
		xy = append(xy, p.Longitude, p.Latitude)
		west, east = min(west, p.Longitude), max(east, p.Longitude)
		if len(w.Nodes) > 1 && id == w.Nodes[0] {
			break
		}
	}
	surface, ok := planner.GroundWay(site.Load, w)
	if !ok || east-west >= 180 || !insideStopWay(xy, site) {
		return empty, false
	}
	if prior, known := s.ways[w.ID]; known && (!maps.Equal(prior.Tags, w.Tags) || !slices.Equal(prior.Nodes, w.Nodes)) {
		return empty, false
	}
	s.ways[w.ID] = w
	g.Ways = map[int64]osmpbf.Way{w.ID: w}
	return planner.GroundEvidence{Site: site, Drivable: true, KnownSurface: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear,
		Surface: surface, Geometry: g, ConflictsClear: true, CompleteProfile: true, CompatibleTerrain: true}, true
}

// Reject malformed or unrelated outlines at import. The planner owns the
// final coverage check, including its precision guards.
func insideStopWay(xy []float64, site planner.GroundSite) bool {
	polygon := geom.NewPolygonXY(xy)
	if polygon.Validate() != nil {
		return false
	}
	a, b := site.Stop.At, site.Target
	link := geom.NewPointXY(a.Longitude, a.Latitude).AsGeometry()
	if a != b {
		link = geom.NewLineStringXY(a.Longitude, a.Latitude, b.Longitude, b.Latitude).AsGeometry()
	}
	return geom.Intersects(polygon.AsGeometry(), link) && !geom.Intersects(polygon.Boundary().AsGeometry(), link)
}

func copyStopGeometry(g *planner.GroundGeometry) *planner.GroundGeometry {
	out := &planner.GroundGeometry{Load: g.Load, Nodes: maps.Clone(g.Nodes), Ways: make(map[int64]osmpbf.Way)}
	for id, w := range g.Ways {
		w.Tags = maps.Clone(w.Tags)
		w.Nodes = slices.Clone(w.Nodes)
		out.Ways[id] = w
	}
	return out
}
