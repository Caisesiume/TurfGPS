package planner

import (
	"context"
	"errors"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// WithRouteServiceStops replaces Identify and WalkingPosition with discovery
// on the checked route and Direct with a publication-bound ground check.
// Excluded, walking validation and pricing still apply.
func (checks AccessChecks) WithRouteServiceStops(ground CheckGround) AccessChecks {
	checks.routeServices = true
	checks.ground = ground
	checks.Direct = nil
	checks.Identify, checks.WalkingPosition = nil, nil
	return checks
}

// A parking node occupies its exact point even when it cannot be offered.
// Never reinterpret that point as generic service-road permission.
func (road StoppingRoad) routeFeature(at Point) (StopFeature, bool) {
	var feature StopFeature
	for _, node := range road.parkingNodes {
		if node.At != at {
			continue
		}
		if feature.Kind == MappedParking || node.ID <= 0 || !node.SiteChecked || node.NamedByMarkedSite || node.Restriction != NoRestrictionRecorded {
			return StopFeature{}, false
		}
		feature = StopFeature{Kind: MappedParking, OSMType: "n", OSMID: node.ID, Restriction: node.Restriction, SiteChecked: true}
	}
	if feature.Kind == MappedParking {
		return feature, true
	}
	return StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: road.WayID, Restriction: road.service}, road.service == NoRestrictionRecorded
}

// A later visit may use a different way at exactly the same coordinate.
// Index all vertices before choosing even the first direct stop.
func (p Promotion) waysAtVertices() map[Point][]int64 {
	ways := make(map[Point][]int64)
	for _, leg := range p.Route.Legs {
		for _, edge := range leg.Edges {
			for _, at := range edge.Shape {
				ids := ways[at]
				if len(ids) == 0 || ids[len(ids)-1] != edge.WayID {
					ways[at] = append(ids, edge.WayID)
				}
			}
		}
	}
	return ways
}

func (checks AccessChecks) parkingOnOtherVisit(ctx context.Context, at Point, way int64) (bool, error) {
	for _, id := range checks.routeWays[at] {
		if id == way {
			continue
		}
		other, err := checks.road(ctx, StoppingPosition{DrivingWayID: id})
		if err != nil {
			return false, err
		}
		if id <= 0 || other.WayID != id {
			return false, ErrAccessUnchecked
		}
		for _, node := range other.parkingNodes {
			if node.At == at {
				return true, nil
			}
		}
	}
	return false, ctx.Err()
}

// Prefer the first direct-range vertex, otherwise the first walking candidate.
// Distance only bounds the search and chooses the validation regime. Never
// substitute another stop if the selected position fails validation.
func (p Promotion) serviceStop(ctx context.Context, z corridor.Zone, checks AccessChecks) (*StoppingPosition, int, error) {
	target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
	if !validPoint(target) || len(p.halfWidths) != len(p.Route.Legs) {
		return nil, 0, errors.New("invalid service stop search corridor")
	}
	if checks.road == nil {
		return nil, 0, ErrAccessUnchecked
	}
	if checks.routeWays == nil {
		checks.routeWays = p.waysAtVertices()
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
				feature, ok := road.routeFeature(at)
				if !ok || road.WayID != edge.WayID || !p.stopping.admits(road) {
					continue
				}
				// Check both sides, including runs of duplicate vertices at leg ends.
				vertex := start + j
				stop := DrivingStop{At: at, WayID: edge.WayID}
				if !stop.onRoute(p.Route, i, vertex) {
					continue
				}
				if feature.Kind == MappedServiceRoad {
					occupied, err := checks.parkingOnOtherVisit(ctx, at, edge.WayID)
					if err != nil {
						return nil, 0, err
					}
					if occupied {
						continue
					}
				}
				pos := &StoppingPosition{DrivingWayID: edge.WayID, At: at, Feature: feature}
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
