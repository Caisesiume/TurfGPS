package accessload

import (
	"fmt"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// SiteMember preserves the two raw vectors even when a member reopens.
// Way and Area identify the forms sent for publication before polygonization.
type SiteMember struct {
	SiteID                        int64
	Type                          byte
	ID                            int64
	Site, Own                     Values
	Perimeter, Parking, Way, Area bool
}

// Match public.access_marked on plain, forward and backward separately.
// The writer verifies the selected marking against SQL.
func siteMarked(v Values) bool {
	for start := 0; start < len(v); start += 4 {
		for _, value := range v[start : start+4] {
			if value == nil {
				continue
			}
			switch *value {
			case "yes", "permissive", "designated", "public", "allowed":
			default:
				return true
			}
			break
		}
	}
	return false
}

// Discover only direct references. A member relation may precede the site,
// and its ways must be known before the ways pass.
type sitesPass struct {
	order
	features map[skipped]*siteFeature
	keys     []skipped
}

type siteFeature struct {
	members             []SiteMember
	own                 Values
	found, perimeterWay bool
	way, area, parking  bool
}

func (p *sitesPass) Header(osmpbf.Header) error { return nil }
func (p *sitesPass) Node(osmpbf.Node) error     { return p.at(0, "node") }
func (p *sitesPass) Way(osmpbf.Way) error       { return p.at(1, "way") }

func (p *sitesPass) Relation(r osmpbf.Relation) error {
	if err := p.at(2, "relation"); err != nil {
		return err
	}
	// A conflicting type can hide a marked site in the decoded map.
	if r.ConflictingTags {
		return fmt.Errorf("relation %d has conflicting tags", r.ID)
	}
	if r.Tags["type"] != "site" {
		return nil
	}
	v, _ := valuesOf(r.Tags)
	if !siteMarked(v) {
		return nil
	}
	outline := slices.ContainsFunc(r.Members, func(m osmpbf.Member) bool { return m.Role == "perimeter" })
	seen := map[skipped]bool{}
	for _, m := range r.Members {
		// osmpbf validates the MemberType enum before calling handlers.
		key := skipped{"nwr"[m.Type], m.Ref}
		f := p.features[key]
		if f == nil {
			f = &siteFeature{}
			p.features[key] = f
			p.keys = append(p.keys, key)
		}
		if m.Type == osmpbf.MemberWay && m.Role == "perimeter" {
			f.perimeterWay = true
		}
		if !seen[key] {
			seen[key] = true
			f.members = append(f.members, SiteMember{SiteID: r.ID, Type: key.typ, ID: key.id, Site: v, Perimeter: outline})
		}
	}
	return nil
}

// A more permissive site can never cancel an independent restriction or
// another site's marking. Coalesce each pair separately, never across sites.
func (f *siteFeature) effective() Values {
	if siteMarked(f.own) {
		return f.own
	}
	for i := range f.members {
		m := &f.members[i]
		candidate := m.Site
		if !m.Perimeter {
			for j, v := range f.own {
				if v != nil {
					candidate[j] = v
				}
			}
		}
		if siteMarked(candidate) {
			return candidate
		}
	}
	return f.own
}

func (p *sitesPass) addArea(ex *Extract, a Area, skips *skipper) {
	k := skipped{a.Type, a.ID}
	if f := p.features[k]; f != nil {
		f.area = true
		a.siteIDs = skips.siteIDs[k]
	}
	ex.Areas = append(ex.Areas, a)
}

func (p *sitesPass) finish(ex *Extract, missing *skipper) error {
	for _, k := range p.keys {
		f := p.features[k]
		if !f.found {
			reason := map[byte]SkipReason{'n': SkipMissingNode, 'w': SkipMissingWay, 'r': SkipMissingRelation}[k.typ]
			if err := missing.skip(k.typ, k.id, "site", reason, k.id, fmt.Sprintf("the file does not hold member %d", k.id)); err != nil {
				return err
			}
			continue
		}
		// Non-area relations and ordinary nodes supply no site evidence.
		// A skipped area may still have a readable way or retained rings.
		parkingNode := k.typ == 'n' && f.parking
		if !f.way && !f.area && !parkingNode {
			continue
		}
		for _, m := range f.members {
			m.Own = f.own
			m.Way, m.Area, m.Parking = f.way, f.area, f.parking
			ex.SiteMembers = append(ex.SiteMembers, m)
		}
	}
	ex.SkippedSiteMembers = missing.counts
	return nil
}
