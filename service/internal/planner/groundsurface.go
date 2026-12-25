package planner

import (
	"encoding/binary"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// GroundSurface is a candidate from one map publication. Only the two
// selectors below construct it. Neither selection nor a closed outline
// establishes connectivity, stopping permission or access.
type GroundSurface struct {
	load    AccessLoad
	osmType string
	id      int64
	parking bool
	// Immutable ordered references. Comparing a surface must catch a
	// provider dropping a vertex or an entire inner ring at the same ID.
	refs string
}

// NeedsDetail lets the provider request separate local mapping for a
// car park after checking the actual geometry, including interior rings.
func (s GroundSurface) NeedsDetail() bool { return s.parking }

// GroundWay selects a closed way with at least three distinct nodes.
// The planner checks the supplied geometry separately for full coverage.
func GroundWay(load AccessLoad, w osmpbf.Way) (GroundSurface, bool) {
	s, ok := selectGround(load, "w", w.ID, w.Tags)
	if !ok || !simpleRing(w.Nodes) {
		return GroundSurface{}, false
	}
	var refs []byte
	for _, ref := range w.Nodes {
		refs = binary.AppendVarint(refs, ref)
	}
	s.refs = string(refs)
	return s, true
}

func simpleRing(nodes []int64) bool {
	if len(nodes) < 4 || nodes[0] != nodes[len(nodes)-1] {
		return false
	}
	seen := make(map[int64]bool)
	for _, id := range nodes[:len(nodes)-1] {
		if id <= 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// GroundRelation requires explicit multipolygon roles. Member assembly,
// missing pieces, holes and conflicts are checked separately.
func GroundRelation(load AccessLoad, r osmpbf.Relation) (GroundSurface, bool) {
	s, ok := selectGround(load, "r", r.ID, r.Tags)
	if !ok || r.ConflictingTags || r.Tags["type"] != "multipolygon" {
		return GroundSurface{}, false
	}
	seen := make(map[int64]bool)
	outer := false
	var refs []byte
	for _, m := range r.Members {
		if m.Type != osmpbf.MemberWay || m.Ref <= 0 || seen[m.Ref] || (m.Role != "outer" && m.Role != "inner") {
			return GroundSurface{}, false
		}
		seen[m.Ref] = true
		// All IDs are positive. Encode inner rings with a negative sign.
		if m.Role == "outer" {
			outer = true
			refs = binary.AppendVarint(refs, m.Ref)
		} else {
			refs = binary.AppendVarint(refs, -m.Ref)
		}
	}
	if !outer {
		return GroundSurface{}, false
	}
	s.refs = string(refs)
	return s, true
}

func selectGround(load AccessLoad, kind string, id int64, tags map[string]string) (GroundSurface, bool) {
	if load.ID <= 0 || load.SHA256 == "" || id <= 0 || !untaggedLevel(tags) {
		return GroundSurface{}, false
	}
	road := tags["area:highway"] == "service"
	parking := tags["amenity"] == "parking" && tags["parking"] == "surface"
	if road == parking {
		return GroundSurface{}, false
	}
	// The candidate drops the raw tags. Do not lose contradictions such
	// as not:amenity=parking, lifecycle prefixes or extra feature types.
	// Accept only understood combinations and non-classifying metadata.
	for key, value := range tags {
		switch key {
		case "area":
			if value != "yes" {
				return GroundSurface{}, false
			}
		case "area:highway":
			if !road {
				return GroundSurface{}, false
			}
		case "amenity", "parking":
			if !parking {
				return GroundSurface{}, false
			}
		case "highway":
			if !road || value != "service" {
				return GroundSurface{}, false
			}
		case "type":
			if kind != "r" || value != "multipolygon" {
				return GroundSurface{}, false
			}
		case "name", "ref", "operator", "source", "wikidata", "capacity", "lit", "fee":
			continue
		case "access":
			// Still subject to the independent access checks.
			if value != "yes" {
				return GroundSurface{}, false
			}
		case "surface":
			// Recognised material metadata never proves continuity.
			switch value {
			case "asphalt", "concrete", "paved", "paving_stones", "sett", "cobblestone", "compacted", "fine_gravel", "gravel", "unpaved":
			default:
				return GroundSurface{}, false
			}
		default:
			return GroundSurface{}, false
		}
	}
	return GroundSurface{load: load, osmType: kind, id: id, parking: parking}, true
}

// ParkingDetail is a separate finding from finer local mapping. It must
// establish uninterrupted ground for the entire link inside this exact
// parking feature. Reusing the perimeter or checking only endpoints cannot
// supply either finding.
type ParkingDetail struct {
	Site               GroundSite
	Surface            GroundSurface
	IndependentMapping bool
	Continuous         bool
}

func (e GroundEvidence) continuousSurface() bool {
	s := e.Surface
	if !e.ConflictsClear || !e.Geometry.covers(s, e.Site) {
		return false
	}
	if !s.parking {
		return true
	}
	d := e.ParkingDetail
	return d != nil && d.Site == e.Site && d.Surface == s && d.IndependentMapping && d.Continuous
}
