package planner

import "github.com/Caisesiume/TurfGPS/service/internal/osmpbf"

// GroundSurface is a candidate from one map publication. Only the two
// selectors below construct it. Neither selection nor a closed outline
// establishes connectivity, stopping permission or access.
type GroundSurface struct {
	load    AccessLoad
	osmType string
	id      int64
	parking bool
}

// NeedsDetail lets the provider request separate local mapping for a
// car park after checking the actual geometry, including interior rings.
func (s GroundSurface) NeedsDetail() bool { return s.parking }

// GroundWay selects a closed way with at least three distinct nodes.
// The provider still has to verify valid geometry and full coverage.
func GroundWay(load AccessLoad, w osmpbf.Way) (GroundSurface, bool) {
	s, ok := selectGround(load, "w", w.ID, w.Tags)
	if !ok || len(w.Nodes) < 4 || w.Nodes[0] != w.Nodes[len(w.Nodes)-1] {
		return GroundSurface{}, false
	}
	seen := make(map[int64]bool)
	for _, id := range w.Nodes[:len(w.Nodes)-1] {
		if id <= 0 || seen[id] {
			return GroundSurface{}, false
		}
		seen[id] = true
	}
	return s, true
}

// GroundRelation requires explicit multipolygon roles. Member assembly,
// missing pieces, holes and conflicts must be checked before CoversLink.
func GroundRelation(load AccessLoad, r osmpbf.Relation) (GroundSurface, bool) {
	s, ok := selectGround(load, "r", r.ID, r.Tags)
	if !ok || r.ConflictingTags || r.Tags["type"] != "multipolygon" {
		return GroundSurface{}, false
	}
	seen := make(map[int64]bool)
	outer := false
	for _, m := range r.Members {
		if m.Type != osmpbf.MemberWay || m.Ref <= 0 || seen[m.Ref] || (m.Role != "outer" && m.Role != "inner") {
			return GroundSurface{}, false
		}
		seen[m.Ref] = true
		outer = outer || m.Role == "outer"
	}
	if !outer {
		return GroundSurface{}, false
	}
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
	if s.load != e.Site.Load || s.id <= 0 || (s.osmType != "w" && s.osmType != "r") || !e.CoversLink || !e.ConflictsClear {
		return false
	}
	if !s.parking {
		return true
	}
	d := e.ParkingDetail
	return d != nil && d.Site == e.Site && d.Surface == s && d.IndependentMapping && d.Continuous
}
