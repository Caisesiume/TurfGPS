package planner

import (
	"context"
	"errors"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// WithRouteServiceStops replaces Identify and WalkingPosition with discovery
// on the checked route. All independent validators and pricing still apply.
func (checks AccessChecks) WithRouteServiceStops() AccessChecks {
	checks.routeServices = true
	checks.Identify, checks.WalkingPosition = nil, nil
	return checks
}

// Prefer the first direct-range vertex, otherwise the first walking candidate.
// Distance only bounds the search and chooses the validation regime. Never
// substitute another stop if the selected position fails validation.
func (p Promotion) serviceStop(ctx context.Context, z corridor.Zone, checks AccessChecks) (*StoppingPosition, int, error) {
	target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
	if !validPoint(target) || len(p.halfWidths) != len(p.Route.Legs) {
		return nil, 0, errors.New("invalid service stop search corridor")
	}
	var walking *StoppingPosition
	var walkIndex, offset int
	for i, leg := range p.Route.Legs {
		start := 0
		for _, edge := range leg.Edges {
			for j, at := range edge.Shape {
				if err := ctx.Err(); err != nil {
					return nil, 0, err
				}
				if !(endDistance(at, target) <= p.halfWidths[i]) {
					continue
				}
				direct := p.direct.within(at, target)
				if walking != nil && !direct {
					continue
				}
				road, err := checks.road(ctx, StoppingPosition{DrivingWayID: edge.WayID})
				if err != nil {
					return nil, 0, err
				}
				if err := ctx.Err(); err != nil {
					return nil, 0, err
				}
				if road.service != NoRestrictionRecorded || !p.stopping.admits(road) {
					continue
				}
				// Check both sides, including runs of duplicate vertices at leg ends.
				vertex := start + j
				stop := DrivingStop{At: at, WayID: edge.WayID}
				if !stop.onRoute(p.Route, i, vertex) {
					continue
				}
				pos := &StoppingPosition{At: at, Feature: StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: edge.WayID, Restriction: road.service}}
				if direct {
					return pos, offset + vertex, ctx.Err()
				}
				walking, walkIndex = pos, offset+vertex
			}
			start += len(edge.Shape) - 1
		}
		offset += len(leg.Shape)
	}
	return walking, walkIndex, ctx.Err()
}
