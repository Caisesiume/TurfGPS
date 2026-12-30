package accessload

import (
	"maps"
	"math"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

type parkingArea struct {
	kind byte
	id   int64
	wkt  string
}

// Strip only known structural tags. Keep the node restriction semantics,
// including directional access and unknown keys, without changing raw tags.
func supportedParkingTags(tags map[string]string, relation bool) bool {
	if area, ok := tags["area"]; ok && area != "yes" {
		return false
	}
	if amenity, ok := tags["amenity"]; ok && amenity != "parking" {
		return false
	}
	if relation || tags["area"] == "yes" {
		tags = maps.Clone(tags)
		delete(tags, "area")
		if relation {
			delete(tags, "type")
		}
	}
	return !parkingRestricted(tags)
}

// Keep only candidate IDs and their linework across the digest-checked passes.
// An outline must never add to access member references or junctions.
type parkingReader struct {
	standalone map[int64]bool
	relations  map[int64][]osmpbf.Member
	lines      map[int64][]int64
}

func newParkingReader() *parkingReader {
	return &parkingReader{standalone: make(map[int64]bool), relations: make(map[int64][]osmpbf.Member), lines: make(map[int64][]int64)}
}

type parkingRelations struct {
	*relationsPass
	parking *parkingReader
}

func (p *parkingRelations) Way(w osmpbf.Way) error {
	if w.ID > 0 && w.Tags["amenity"] == "parking" && len(w.Nodes) >= 4 && w.Nodes[0] == w.Nodes[len(w.Nodes)-1] && supportedParkingTags(w.Tags, false) {
		p.parking.standalone[w.ID] = true
	}
	return p.relationsPass.Way(w)
}

// Even an unsupported or incomplete parent may cut holes in a member's outline.
func parkingOutlineParent(r osmpbf.Relation) bool {
	return areaRelationTypes[r.Tags["type"]] || r.Tags["amenity"] == "parking"
}

func (p *parkingRelations) Relation(r osmpbf.Relation) error {
	if err := p.relationsPass.Relation(r); err != nil {
		return err
	}
	kind := r.Tags["type"]
	if parkingOutlineParent(r) {
		for _, m := range r.Members {
			if m.Type == osmpbf.MemberWay {
				delete(p.parking.standalone, m.Ref)
			}
		}
	}
	if r.ID <= 0 || kind != "multipolygon" || r.Tags["amenity"] != "parking" || !supportedParkingTags(r.Tags, true) || len(r.Members) == 0 {
		return nil
	}
	for _, m := range r.Members {
		if m.Type != osmpbf.MemberWay || m.Ref <= 0 || (m.Role != "outer" && m.Role != "inner") {
			return nil
		}
	}
	p.parking.relations[r.ID] = nil
	for _, m := range r.Members {
		p.parking.lines[m.Ref] = nil
	}
	return nil
}

type parkingWays struct {
	*waysPass
	parking *parkingReader
}

func (p *parkingWays) Way(w osmpbf.Way) error {
	if err := p.waysPass.Way(w); err != nil {
		return err
	}
	line, member := p.parking.lines[w.ID]
	if !member && !p.parking.standalone[w.ID] {
		return nil
	}
	if line != nil || len(w.Nodes) < 2 || !supportedParkingTags(w.Tags, false) || slices.ContainsFunc(w.Nodes, func(n int64) bool { return n <= 0 }) {
		// An empty, non-nil line also disqualifies duplicate IDs.
		p.parking.lines[w.ID] = []int64{}
	} else {
		p.parking.lines[w.ID] = slices.Clone(w.Nodes)
	}
	return nil
}

func (p *parkingWays) Relation(r osmpbf.Relation) error {
	// Revisit every occurrence, even if only one had supported tags.
	if members, candidate := p.parking.relations[r.ID]; candidate {
		if members != nil || len(r.Members) == 0 {
			delete(p.parking.relations, r.ID)
		} else {
			p.parking.relations[r.ID] = slices.Clone(r.Members)
		}
	}
	// All candidates are now known, including those named before their definition.
	// Exclude direct site members without interpreting or propagating site tags.
	site := r.Tags["type"] == "site"
	if site || parkingOutlineParent(r) {
		for _, m := range r.Members {
			if site && m.Type == osmpbf.MemberWay {
				delete(p.parking.lines, m.Ref)
			}
			if m.Type == osmpbf.MemberRelation {
				delete(p.parking.relations, m.Ref)
			}
		}
	}
	return p.waysPass.Relation(r)
}

type parkingPoints struct {
	*nodesPass
	coords map[int64][2]float64
}

func (p *parkingReader) points(access *nodesPass) *parkingPoints {
	coords := make(map[int64][2]float64)
	for _, line := range p.lines {
		for _, id := range line {
			coords[id] = [2]float64{math.NaN(), 0}
		}
	}
	return &parkingPoints{access, coords}
}

func (p *parkingPoints) Node(n osmpbf.Node) error {
	if c, wanted := p.coords[n.ID]; wanted {
		// Missing and duplicate coordinates must fail parkingPolygon validation.
		if math.IsNaN(c[0]) {
			p.coords[n.ID] = [2]float64{n.Longitude, n.Latitude}
		} else {
			p.coords[n.ID] = [2]float64{math.Inf(1), 0}
		}
	}
	return p.nodesPass.Node(n)
}

func (p *parkingReader) outlines(coords map[int64][2]float64) []parkingArea {
	geometry := nodesPass{coords: coords}
	var out []parkingArea
	for _, id := range slices.Sorted(maps.Keys(p.standalone)) {
		if wkt := geometry.parkingOutline([][]int64{p.lines[id]}, []string{"outer"}); wkt != "" {
			out = append(out, parkingArea{'w', id, wkt})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.relations)) {
		members := p.relations[id]
		parts := make([][]int64, len(members))
		roles := make([]string, len(members))
		for i, m := range members {
			parts[i], roles[i] = p.lines[m.Ref], m.Role
		}
		if wkt := geometry.parkingOutline(parts, roles); wkt != "" {
			out = append(out, parkingArea{'r', id, wkt})
		}
	}
	return out
}
