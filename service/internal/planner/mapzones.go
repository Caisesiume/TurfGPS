package planner

import (
	"errors"
	"strings"
)

// MapZone pairs a captured zone with the stop used to visit it.
type MapZone struct {
	ID    int32
	Name  string
	Point Point
	Stop  Point
}

type promotedZones map[int32]MapZone

// Curation can reorder roads and replace a shared walk with one visit.
// Match the checked base, never the offer index or a zone on another road.
func promotedMapZones(base Journey, roads []Promotion) promotedZones {
	var zones promotedZones
	for _, road := range roads {
		if !base.same(road.Route) {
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
			zones[z.ID] = MapZone{ID: z.ID, Name: z.Name, Point: Point{Latitude: z.Latitude, Longitude: z.Longitude}}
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
			seen[id] = true
			out = append(out, z)
		}
	}
	return out, nil
}
