package valhalla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var _ planner.PedestrianRouter = (*Client)(nil)

const costingPedestrian = "pedestrian"

type footManeuver struct {
	Mode uniqueField[string] `json:"travel_mode"`
	Kind uniqueField[string] `json:"travel_type"`
}

type footLeg struct {
	Shape     uniqueField[string]         `json:"shape"`
	Maneuvers uniqueField[[]footManeuver] `json:"maneuvers"`
}

type footTrip struct {
	Legs uniqueField[[]footLeg] `json:"legs"`
}

// PedestrianPath requests a single walk. Never reuse a driving trace, infer
// a reverse path or use the engine's time as the elevation-aware estimate.
func (c *Client) PedestrianPath(ctx context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	var empty planner.PedestrianPath
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	for _, p := range []planner.Point{from, to} {
		if !(p.Latitude >= -90 && p.Latitude <= 90 && p.Longitude >= -180 && p.Longitude <= 180) {
			return empty, errors.New("invalid walking location")
		}
	}
	raw, err := c.post(ctx, c.routeURL, routeRequest{
		Locations: []location{{Lat: from.Latitude, Lon: from.Longitude}, {Lat: to.Latitude, Lon: to.Longitude}},
		Costing:   costingPedestrian, DirectionsType: directionsManeuvers,
	})
	if err != nil {
		return empty, fmt.Errorf("requesting pedestrian path: %w", err)
	}
	var response struct {
		Trip uniqueField[footTrip] `json:"trip"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return empty, fmt.Errorf("decoding pedestrian path: %w", err)
	}
	legs := response.Trip.value.Legs.value
	if len(legs) != 1 || len(legs[0].Maneuvers.value) == 0 {
		return empty, errors.New("expected one walking leg with maneuvers")
	}
	leg := legs[0]
	for i, m := range leg.Maneuvers.value {
		if m.Mode.value != costingPedestrian || m.Kind.value != "foot" {
			return empty, fmt.Errorf("maneuver %d is not confirmed on foot", i)
		}
	}
	shape := leg.Shape.value
	points, err := decodeShape(shape)
	if err != nil {
		return empty, fmt.Errorf("decoding walking leg: %w", err)
	}
	if len(points) < 2 || points[0] == points[len(points)-1] {
		return empty, errors.New("walking leg has no distinct endpoints")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	edges, err := c.traceShape(ctx, shape, points, costingPedestrian)
	if err != nil {
		return empty, err
	}
	return planner.PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: edges}, nil
}
