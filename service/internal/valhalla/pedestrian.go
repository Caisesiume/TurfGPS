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

// Require the literal routed prefix, including any repeated vertices.
// Neither a stationary prefix nor a stationary last pair proves travel.
func (m *traceMismatch) missingLast(route []planner.Point) bool {
	last := len(route) - 1
	if last < 2 || route[last-1] == route[last] || !slices.Equal(route[:last], m.shape) {
		return false
	}
	// tracedEdges expands a zero-index span into two identical points.
	// Refuse any such extra vertex in the prefix we would publish.
	segments := 0
	for _, edge := range m.edges {
		segments += len(edge.Shape) - 1
	}
	return segments == last-1 && slices.ContainsFunc(m.shape, func(p planner.Point) bool { return p != route[0] })
}

func (*traceMismatch) Error() string { return "the trace shape differs from the route" }

type walkVertex struct {
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
	SearchCutoff int     `json:"search_cutoff,omitempty"`
}

// Valhalla 3.9.1 parses search_cutoff in whole metres (src/worker.cc).
// Constrain correlation at the routed endpoints, never the requested sites.
func walkTraceRequest(points []planner.Point) traceRequest {
	vertices := make([]walkVertex, len(points))
	for i, p := range points {
		vertices[i] = walkVertex{Lat: p.Latitude, Lon: p.Longitude}
	}
	vertices[0].SearchCutoff = 1
	vertices[len(vertices)-1].SearchCutoff = 1
	return traceRequest{Shape: vertices, Costing: costingPedestrian, ShapeMatch: shapeMatchEdgeWalk,
		Filters: traceFilters{Attributes: traceAttributes, Action: "include"}}
}

// Discard the divergent trace in full. The two independent edge walks
// share only the penultimate route vertex, never a directed span.
func (c *Client) retraceWalk(ctx context.Context, points []planner.Point) ([]planner.Edge, error) {
	join := len(points) - 2
	prefix, err := c.exactWalkPart(ctx, points[:join+1])
	if err != nil {
		return nil, fmt.Errorf("walking prefix: %w", err)
	}
	final, err := c.exactWalkPart(ctx, points[join:])
	if err != nil {
		return nil, fmt.Errorf("final walking segment: %w", err)
	}
	return append(prefix, final...), nil
}

func (c *Client) exactWalkPart(ctx context.Context, points []planner.Point) ([]planner.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := c.post(ctx, c.traceURL, walkTraceRequest(points))
	if err != nil {
		return nil, err
	}
	edges, err := indexedEdges(raw, points, slices.Equal[[]planner.Point])
	if err != nil {
		return nil, err
	}
	// A zero-index span expands to a duplicate vertex in the published path.
	spans := 0
	for _, edge := range edges {
		spans += len(edge.Shape) - 1
	}
	if spans != len(points)-1 {
		return nil, errors.New("walking trace added stationary edges")
	}
	return edges, nil
}

// The first trace already identified every edge through the penultimate
// vertex. A second request ending there can snap to a different incident
// footway. Ask only for the remaining directed segment, without recursion.
func (c *Client) matchWalkEndpoints(ctx context.Context, points []planner.Point, prior []planner.Edge) ([]planner.Edge, error) {
	pair := points[len(points)-2:]
	raw, err := c.post(ctx, c.traceURL, walkTraceRequest(pair))
	if err != nil {
		return nil, fmt.Errorf("requesting final walking segment: %w", err)
	}
	terminal, err := tracedEdges(raw, pair)
	if err != nil {
		return nil, fmt.Errorf("checking final walking segment: %w", err)
	}
	// tracedEdges verified full indexed coverage and sameWalk with two
	// distinct points. Only stationary copies can remain. Even those
	// must name the same way before collapsing them to the routed pair.
	id := terminal[0].WayID
	for _, edge := range terminal[1:] {
		if edge.WayID != id {
			return nil, errors.New("final walking segment names multiple ways")
		}
	}
	return append(prior, planner.Edge{WayID: id, Shape: slices.Clone(pair)}), nil
}
