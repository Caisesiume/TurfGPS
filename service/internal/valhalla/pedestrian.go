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

// Describe only validated walking mismatches. When recovery fails, wrap
// its error alone so errors.As still finds the final failed trace.
func (m *traceMismatch) describe(route []planner.Point, err error) error {
	n, k := len(route), len(m.shape)
	first := 0
	for first < min(n, k) && route[first] == m.shape[first] {
		first++
	}
	kind := "other shape change"
	switch {
	case n == k && first == 0 && n > 1 && slices.Equal(route[1:], m.shape[1:]):
		kind = "first endpoint displaced"
	case n == k && first == n-1:
		kind = "last endpoint displaced"
	case first == k && k == n-1:
		kind = "missing terminal"
	case first == n && k == n+1 && n > 0 && m.shape[n] == route[n-1]:
		kind = "extra terminal duplicate"
	}
	return fmt.Errorf("%s (first difference %d, requested %d, returned %d): %w", kind, first, n, k, err)
}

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

// Split two spans before the end so the encoded prefix and tight suffix
// share only their join vertex.
func (c *Client) retraceWalk(ctx context.Context, shape string, points []planner.Point, divergent []planner.Edge) ([]planner.Edge, error) {
	join := len(points) - 3
	prefix := points[:join+1]
	// Keep the original polyline through the join (two deltas per vertex).
	end := 0
	for range 2 * len(prefix) {
		_, next, err := decodeValue(shape, end)
		if err != nil {
			return nil, err
		}
		end = next
	}
	req := traceRequest{EncodedPolyline: shape[:end], Costing: costingPedestrian, ShapeMatch: shapeMatchEdgeWalk,
		Filters: traceFilters{Attributes: traceAttributes, Action: "include"}}
	edges, err := c.exactWalkPart(ctx, req, prefix)
	var mismatch *traceMismatch
	if errors.As(err, &mismatch) && mismatch.missingLast(prefix) {
		if slices.ContainsFunc(mismatch.edges, stationaryEdge) {
			return nil, errors.New("walking prefix contains a stationary edge")
		}
		// Only a literal missing-last prefix can be completed. Never split again.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		edges, err = c.matchWalkEndpoints(ctx, prefix, mismatch.edges)
		if err != nil {
			return nil, fmt.Errorf("walking prefix final segment: %w", mismatch.describe(prefix, err))
		}
	} else if err != nil {
		return nil, fmt.Errorf("walking prefix: %w", err)
	}
	suffix := points[join:]
	final, err := c.exactWalkPart(ctx, walkTraceRequest(suffix), suffix)
	if err != nil {
		return nil, fmt.Errorf("walking suffix: %w", err)
	}
	edges = append(edges, final...)
	// Geometry agrees through the penultimate vertex. Compare only those
	// movements, independent of edge boundaries. The last routed pair moves
	// and is never shared. The divergent answer can only veto a recovery.
	fresh := movingWays(edges)
	shared := len(fresh) - 1
	original := movingWays(divergent)
	if len(original) < shared || !slices.Equal(original[:shared], fresh[:shared]) {
		return nil, errors.New("conflicting ways on shared walking segments")
	}
	return edges, nil
}

func movingWays(edges []planner.Edge) []int64 {
	var ids []int64
	for _, edge := range edges {
		for i, p := range edge.Shape[1:] {
			if p != edge.Shape[i] {
				ids = append(ids, edge.WayID)
			}
		}
	}
	return ids
}

func stationaryEdge(edge planner.Edge) bool {
	return !slices.ContainsFunc(edge.Shape, func(p planner.Point) bool { return p != edge.Shape[0] })
}

func (c *Client) exactWalkPart(ctx context.Context, req traceRequest, points []planner.Point) ([]planner.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := c.post(ctx, c.traceURL, req)
	if err != nil {
		return nil, err
	}
	edges, err := indexedEdges(raw, points, slices.Equal[[]planner.Point])
	if err != nil {
		var mismatch *traceMismatch
		if errors.As(err, &mismatch) {
			return nil, mismatch.describe(points, err)
		}
		return nil, err
	}
	// Includes zero-index spans expanded to two copies of a vertex.
	if slices.ContainsFunc(edges, stationaryEdge) {
		return nil, errors.New("walking trace contains a stationary edge")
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
		var mismatch *traceMismatch
		if errors.As(err, &mismatch) {
			err = mismatch.describe(pair, err)
		}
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
