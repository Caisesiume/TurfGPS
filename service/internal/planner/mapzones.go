package planner

import (
	"errors"
	"slices"
	"strings"
)

// MapZone pairs a captured zone with the stop used to visit it.
type MapZone struct {
	ID    int32
	Name  string
	Point Point
	Stop  Point
	path  *checkedWalkPath
	facts zoneFacts
}

// Keep both checked directions private and immutable across stop copies.
// Called only after retracedSpans and the full terrain check succeeded.
type checkedWalkPath struct {
	site           GroundSite
	outbound, back []Point
	retraced       []WalkSpan
	outboundMetres float64
}

func (t WalkTrace) mapPath(site GroundSite) *checkedWalkPath {
	out, err := joinEdges(t.Outbound.Edges)
	if err != nil || out[0] != site.Stop.At || out[len(out)-1] != site.Target {
		return nil
	}
	back, err := joinEdges(t.Return.Edges)
	if err != nil || back[0] != site.Target || back[len(back)-1] != site.Stop.At {
		return nil
	}
	return &checkedWalkPath{site: site, outbound: out, back: back}
}

func (z MapZone) matchesPath() bool {
	p := z.path
	if p == nil || p.site.ZoneID != z.ID || p.site.Stop.At != z.Stop || p.site.Target != z.Point {
		return false
	}
	n := len(p.outbound)
	if n < 2 || len(p.back) != n || p.outbound[0] != z.Stop || p.outbound[n-1] != z.Point {
		return false
	}
	for i, point := range p.outbound {
		if !validPoint(point) || point != p.back[n-1-i] {
			return false
		}
	}
	return true
}

// OutboundMetres reports the priced car-to-zone distance for this checked
// visit. Shared visits each retain their own prefix of the retraced path.
func (z MapZone) OutboundMetres() (float64, bool) {
	if !z.matchesPath() || !positiveFinite(z.path.outboundMetres) {
		return 0, false
	}
	return z.path.outboundMetres, true
}

// Walk returns independent copies of the checked paths for this visit.
func (z MapZone) Walk() (outbound, back []Point) {
	p := z.path
	if !z.matchesPath() {
		return nil, nil
	}
	return slices.Clone(p.outbound), slices.Clone(p.back)
}

type promotedZones map[int32]MapZone

// Curation can reorder roads and replace a shared walk with one visit.
// Match the checked base, never the offer index or a zone on another road.
func promotedMapZones(base Journey, roads []Promotion) promotedZones {
	var zones promotedZones
	for _, road := range roads {
		if base.ordinary != road.Route.ordinary || !base.sameCheckedDrive(road.Route) {
			continue
		}
		if zones != nil {
			return nil
		}
		zones = make(promotedZones, len(road.Zones))
		for _, z := range road.Zones {
			if _, exists := zones[z.ID]; exists {
				zones[z.ID] = MapZone{}
				continue
			}
			zones[z.ID] = MapZone{facts: freezeZoneFacts(z), ID: z.ID, Name: z.Name, Point: Point{Latitude: z.Latitude, Longitude: z.Longitude}}
		}
	}
	return zones
}

func (zones promotedZones) forStop(s Stop) []MapZone {
	ids := s.ZoneIDs()
	out := make([]MapZone, len(ids))
	for i, id := range ids {
		z := zones[id]
		z.Stop = s.At
		// Reserve bounds are added after presentation. Bind only ordinary
		// visits here, before callers can edit the exported stop.
		if !s.Uncertainty.CoordinateBorderline && z.facts.id == id {
			f := &z.facts
			f.selected = true
			f.name, f.point, f.stop = z.Name, z.Point, z.Stop
			f.stopTime = s.Time
			if s.additional == nil && s.Time > 0 {
				f.marginal, f.timed = s.Time, true
			} else if s.additional != nil && len(s.additional.marginals) == len(ids) && s.additional.marginals[i] >= 0 {
				f.marginal, f.timed = s.additional.marginals[i], true
			}
		}
		out[i] = z
	}
	return out
}

// MapZones returns only surviving visits, in stop and walking order.
// Notice-only views need no map data, so validate it only on request.
func (a PresentedAlternative) MapZones() ([]MapZone, error) {
	out := make([]MapZone, 0, len(a.Stops))
	seen := make(map[int32]bool)
	for _, s := range a.Stops {
		ids := s.ZoneIDs()
		if len(ids) != len(s.mapZones) {
			return nil, errors.New("missing stop map data")
		}
		for i, id := range ids {
			z := s.mapZones[i]
			if id <= 0 || seen[id] || z.ID != id || strings.TrimSpace(z.Name) == "" || !validPoint(z.Point) || z.Stop != s.At || !validPoint(z.Stop) {
				return nil, errors.New("invalid or ambiguous map zone")
			}
			if s.access == AccessParkAndWalk || s.walk.RoundTrip > 0 {
				if !z.bindWalk(s.Stop, i, len(ids), a.review) {
					return nil, errors.New("missing or mismatched walking path")
				}
			}
			if s.ReserveUpperBound != 0 || s.Time != z.facts.stopTime {
				z.facts = zoneFacts{}
			}
			seen[id] = true
			out = append(out, z)
		}
	}
	return out, nil
}

func (z *MapZone) bindWalk(s Stop, i, count int, review *reviewIndex) bool {
	switch {
	case count == 1:
		z.path = s.path
	case len(s.additional.paths) == count:
		z.path = s.additional.paths[i]
	default:
		// Only the explicit between-zone validator builds chains without
		// prefix paths or marginals. Its independent walks can start at
		// different cars and must never be drawn as the shared trip.
		if review == nil || s.additional.paths != nil || s.additional.marginals != nil {
			return false
		}
		d := review.candidates[z.ID]
		member := d.candidate.estimate.stop
		if d.prefix != nil || (i == 0 && (s.path != member.path || s.At != member.At)) {
			return false
		}
		individual := *z
		individual.Stop, individual.path = member.At, member.path
		return individual.matchesPath()
	}
	return z.matchesPath()
}
