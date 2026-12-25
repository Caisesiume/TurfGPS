package planner

import (
	"cmp"
	"errors"
	"slices"
)

// WalkingNeighbour describes a possible next zone, never a validated leg.
// Metres uses the same conservative spherical estimate as endDistance.
type WalkingNeighbour struct {
	ZoneID int32
	Metres float64
}

// WalkingNeighbours orders the other promoted zones for walking evaluation
// from this zone (FR-021). Preserve promotion order on ties, including distinct
// zones at one coordinate. Proximity never establishes access or walking cost.
func (p Promotion) WalkingNeighbours(from int32) ([]WalkingNeighbour, error) {
	points := make(map[int32]Point, len(p.Zones))
	for _, z := range p.Zones {
		at := Point{Latitude: z.Latitude, Longitude: z.Longitude}
		if _, duplicate := points[z.ID]; duplicate || !validPoint(at) {
			return nil, errors.New("ambiguous zone or invalid coordinates")
		}
		// Canonicalize physically identical points on the coordinate seams.
		if at.Latitude == 90 || at.Latitude == -90 {
			at.Longitude = 0
		} else if at.Longitude == -180 {
			at.Longitude = 180
		}
		points[z.ID] = at
	}
	start, ok := points[from]
	if !ok {
		return nil, errors.New("walking origin is not promoted")
	}
	neighbours := make([]WalkingNeighbour, 0, len(points)-1)
	for _, z := range p.Zones {
		if z.ID != from {
			neighbours = append(neighbours, WalkingNeighbour{ZoneID: z.ID, Metres: endDistance(start, points[z.ID])})
		}
	}
	slices.SortStableFunc(neighbours, func(a, b WalkingNeighbour) int { return cmp.Compare(a.Metres, b.Metres) })
	return neighbours, nil
}
