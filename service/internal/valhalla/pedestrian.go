package valhalla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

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

// Only a structurally complete trace can supply evidence of a mismatch.
type traceMismatch struct {
	shape []planner.Point
	edges []planner.Edge
}

// Ignore only consecutive copies, just as sameWalk does. A stationary
// prefix supplies no directed identity to corroborate.
func (m *traceMismatch) missingLast(route []planner.Point) bool {
	last := len(route) - 1
	for last > 0 && route[last-1] == route[last] {
		last--
	}
	if last < 2 || !sameWalk(route[:last], m.shape) {
		return false
	}
	for _, p := range route[1:last] {
		if p != route[0] {
			return true
		}
	}
	return false
}

func (*traceMismatch) Error() string { return "the trace shape differs from the route" }

type walkVertex struct {
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
	SearchCutoff int     `json:"search_cutoff,omitempty"`
}

func walkTraceRequest(points []planner.Point) traceRequest {
	vertices := make([]walkVertex, len(points))
	for i, p := range points {
		vertices[i] = walkVertex{Lat: p.Latitude, Lon: p.Longitude}
	}
	// Only the destination is missing. Restrict its candidate search to
	// the smallest positive whole metre (Valhalla 3.9.1 src/worker.cc).
	// Changing the start search can lose a valid approach on the return.
	vertices[len(vertices)-1].SearchCutoff = 1
	return traceRequest{Shape: vertices, Costing: costingPedestrian, ShapeMatch: shapeMatchEdgeWalk,
		Filters: traceFilters{Attributes: traceAttributes, Action: "include"}}
}

func (c *Client) matchWalkEndpoints(ctx context.Context, points []planner.Point, prior []planner.Edge) ([]planner.Edge, error) {
	raw, err := c.post(ctx, c.traceURL, walkTraceRequest(points))
	if err != nil {
		return nil, err
	}
	edges, err := tracedEdges(raw, points)
	if err != nil {
		return nil, err
	}
	// Both shapes are now exact, so compare way IDs in traversal order,
	// including repeated visits, independent of edge boundaries.
	old, full := directedWays(prior), directedWays(edges)
	if len(full) != len(old)+1 || !slices.Equal(old, full[:len(old)]) {
		return nil, errors.New("walking traces disagree on a shared segment's way")
	}
	return edges, nil
}

func directedWays(edges []planner.Edge) []int64 {
	var ways []int64
	for _, edge := range edges {
		for i, to := range edge.Shape[1:] {
			if edge.Shape[i] != to {
				ways = append(ways, edge.WayID)
			}
		}
	}
	return ways
}
