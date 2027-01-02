// Package valhalla is the Valhalla adapter behind the routing half of the
// `RoutingProvider` port (`Architecture.md § Ports and adapters`, `§ D3`),
// which `internal/planner` declares and this package implements. The
// composition root registers it; nothing but the root imports it.
//
// PedestrianPath uses a separate port and result for unverified walking
// geometry. EVERY DRIVING ROUTE IS ONE A CAR CAN DRIVE — `FR-006`, as the port's
// contract states it. Two things hold that, and neither alone would:
//
//   - The request names the `auto` costing and sets no costing option. One
//     option would undo the requirement on its own: `ignore_access` sends a car
//     down a pedestrian street, which is the red run the integration test in
//     this package was proved against.
//   - The answer is checked rather than trusted. Every maneuver of the leg must
//     report the travel mode `drive` and the travel type `car`; a leg that
//     reports any other is refused, so a leg the engine itself says was not
//     driven is never offered as a driving leg.
//
// EVERY LEG COMES WITH THE WAYS IT RUNS ALONG, so the planner can check it
// against the access markings (#255, ADR-0008, `Architecture.md § The route
// check`, step 2). The route answer names no way, so the leg's shape is sent
// back to the engine's map-matching service, `trace_attributes`, with
// `shape_match=edge_walk` — the documented match for "the shape from a prior
// Valhalla route" — asking only for each edge's `way_id`, `begin_shape_index`
// and `end_shape_index`, and the matched shape. The leg returned is the matched
// shape cut into those edges, so the geometry the planner checks is the
// geometry it hands on. Two checks keep that leg whole, and nothing is guessed:
//
//   - The walk is all or nothing. At 3.9.1 an `edge_walk` succeeds only by
//     following the shape from an edge its first point lies on to an edge its
//     last point lies on (`src/thor/route_matcher.cc`, RouteMatcher::FormPath,
//     lines 327–568). A walk that falls short is thrown
//     (`src/thor/trace_route_action.cc`, thor_worker_t::route_match, line 167)
//     and answered as error 443 (`src/thor/trace_attributes_action.cc`, the
//     `edge_walk` case, lines 46–56), which post returns as an error and Route
//     refuses.
//   - The answer is checked rather than trusted. tracedEdges refuses a leg
//     whose answer has no shape, or one that does not decode; that holds no
//     edges; that has an edge naming no way or carrying no stretch of the
//     shape; or whose edges do not join end to start and cover the matched
//     shape from its first point to its last.
//
// An edge_walk does not report matched_points (3.9.1,
// src/thor/trace_attributes_action.cc, line 49). It does return the
// encoded shape it walked. Require the exact same sequence of driven
// segments before using the route's time and car maneuvers with these edges.
//
// THE ENGINE DOES NOT KEEP A CAR OFF PRIVATE AND ACCESS-RESTRICTED WAYS, and
// is not trusted to. At 3.9.1, as the safety review of #246 read
// `lua/graph.lua` and `src/mjolnir/pbfgraphparser.cc`, the `auto` costing
// admits a way tagged `access=private`, `destination`, `customers`,
// `delivery`, `permit` or `residents` as destination-only at a penalty, passes
// a private gate or bollard at a penalty, and treats `access=restricted`, and
// any value its tables do not list, as open (ADR-0008, § Context). The planner
// checks every leg it is given and refuses one crossing a marking in transit;
// this adapter names the ways, and keeps off what it is told to.
//
// WHAT THE PLANNER ASKS IT TO AVOID IS SENT AS `exclude_locations`, and as
// nothing else (#248, `Architecture.md § Avoiding, not only refusing`). Each
// place goes as a location the engine maps to "the closest road or roads" and
// routes around (route API reference, § Other request options), which for a
// point on a marked way is that way and for a barrier's position the roads
// through it. `exclude_polygons` and every costing option stay unsent: the
// first is limited to a hundred vertices across a request at 3.9.1's
// defaults, and the second alters what the car costing may use. An answer to
// an avoiding request is checked like any other, so an engine that ignored the
// exclusions would give a refused leg, never a crossing one.
//
// WHAT THE ENGINE KEEPS A ROUTE OFF FOR THOSE PLACES IS READ BACK FROM IT,
// through `/locate`, before its no-route answer is believed (#271; S1 of PR
// #297's safety verdict). At 3.9.1 a place goes through the same search as a
// route's locations (`src/loki/worker.cc`, parse_costing, lines 180–181), and
// every edge it is correlated to is excluded (lines 185–195). That search maps
// a point whose distance to an end of the nearest edge is within the node snap
// tolerance — 5 m by default (route API reference, § Locations, line 45) — to
// the node at that end, and passes back every edge entering and leaving it
// (`src/loki/search.cc`, finalize, lines 914–930, and correlate_node, from
// line 321): the public road through a junction a few metres from a gate, or
// at the end of a short edge of a marked way, is kept off with the marking.
// Excluded asks `/locate` for the same places with the same costing; its
// request takes "the inputs for the two APIs [as] identical" (locate API
// reference, `docs/docs/api/locate.md`, line 21), searches them the same way
// (`src/loki/locate_action.cc`, lines 12–16 and 43), and answers "one JSON
// object per input location in the order specified" (line 34) whose `edges`
// are the same correlated edges, each with its `way_id`
// (`src/tyr/locate_serializer.cc`, lines 251 and 271).
//
// EVERY LEG COMES WITH THE ENGINE'S ESTIMATE OF ITS DRIVING TIME (#7): the
// leg's `summary.time`. A leg's summary carries the trip summary's items
// "applied to the single leg of the trip" (§ Trip legs and maneuvers), and
// `time` is the "Estimated elapsed time" (§ Outputs of a route). The reference
// gives the summary no unit; it is seconds, from the message the serializer
// writes it from — `proto/descriptors/common.proto`, message Summary, line
// 418, written at `src/tyr/route_serializer_valhalla.cc`, line 654. A leg
// whose answer holds no summary time, or one that is negative, not finite, or
// more than a duration holds, is refused: an absent estimate is never read as
// zero, which would price the leg as free.
//
// THE TILES' IDENTITY IS READ FROM THE SAME ENGINE (#249). Client.TileIdentity
// is the planner's `RoutingData`: the engine's verbose `/status` and the tile
// record beside its tiles, read as `DEPLOYMENT.md § The tile build` ("How the
// service reads it") defines, in `tileidentity.go`. Being a method of the
// Client, it can ask no engine but the one every leg is routed through.
//
// THE FIELDS ARE VALHALLA'S DOCUMENTED ONES, at the version CI runs (3.9.1),
// and none is assumed. Each is in the route API reference,
// https://github.com/valhalla/valhalla/blob/3.9.1/docs/docs/api/route/api-reference.md:
// `locations` with `lat` and `lon` (§ Locations), `exclude_locations` (§ Other
// request options), `costing` and the `auto`
// model (§ Costing models), `directions_type` (§ Directions options), a leg's
// `shape` and its maneuvers' `travel_mode` and `travel_type` (§ Trip legs and
// maneuvers), its `summary` and the summary's `time` (§ Outputs of a route),
// and the error body's `error_code` and `error` (§ HTTP status
// codes and conditions, § Internal error codes and conditions). The trace's
// are in the map-matching reference at the same version,
// https://github.com/valhalla/valhalla/blob/3.9.1/docs/docs/api/map-matching.md:
// `encoded_polyline`, `shape_match` and `filters` (§ Shape-matching
// parameters, § Attribute filters), the `edges` with `way_id`,
// `begin_shape_index` and `end_shape_index` (§ Edge items), and the trip
// `shape` (§ Outputs of `trace_attributes`). The source files cited above are
// at the same tag, https://github.com/valhalla/valhalla/tree/3.9.1. The
// shape's encoding is docs/docs/api/decoding.md at the same version.
//
// NOTHING HERE LOGS, and no error quotes a location. A route's origin is
// frequently the user's home (`Architecture.md § Personal data`), and the
// request surface answers a routing failure with a fixed message rather than
// the error, for the same reason.
package valhalla

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// The values this adapter asks for and holds a route to. They are Valhalla's
// names, documented where the package doc cites.
const (
	// costingCar is the costing model for travel by car.
	costingCar = "auto"

	// directionsManeuvers asks for maneuvers without narrative instructions:
	// the maneuvers are what carry each part of the route's travel mode, and
	// the instructions are text nothing here reads.
	directionsManeuvers = "maneuvers"

	travelModeDrive = "drive"
	travelTypeCar   = "car"
)

// maxResponseBytes caps what one route response may put in memory. It is a
// guard against a runaway body and not a prediction of a route's size, which
// nothing has measured at the scale of `Architecture.md § D5`: the 1.8 km leg
// of this package's integration test answers in about 4 kB, and a leg too long
// for this cap is refused by an error rather than by the process running out
// of memory.
const maxResponseBytes = 16 << 20

// Client routes car legs through one Valhalla instance.
type Client struct {
	discovery bool
	routeURL  string
	traceURL  string
	statusURL string
	locateURL string
	timeout   time.Duration
	http      *http.Client
}

var (
	_ planner.RoutingProvider   = (*Client)(nil)
	_ planner.RouteOptions      = (*Client)(nil)
	_ planner.DiscoveryProvider = (*Client)(nil)
	_ planner.Exclusions        = (*Client)(nil)
)

// New returns a Client for the Valhalla instance at baseURL, whose route API
// is the `route` path under it, whose map-matching API is the
// `trace_attributes` path, whose status is the `status` path and whose search
// for the roads at a point is the `locate` path, and which allows each call
// timeout to answer.
//
// baseURL is taken as `config.LoadValhalla` holds it; New refuses only what it
// cannot join a path onto.
func New(baseURL string, timeout time.Duration) (*Client, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("a route timeout of %v is not positive", timeout)
	}

	routeURL, err := url.JoinPath(baseURL, "route")
	if err != nil {
		return nil, fmt.Errorf("the routing engine's URL cannot carry the route path: %w", err)
	}

	traceURL, err := url.JoinPath(baseURL, "trace_attributes")
	if err != nil {
		return nil, fmt.Errorf("the routing engine's URL cannot carry the trace path: %w", err)
	}

	statusURL, err := url.JoinPath(baseURL, "status")
	if err != nil {
		return nil, fmt.Errorf("the routing engine's URL cannot carry the status path: %w", err)
	}

	locateURL, err := url.JoinPath(baseURL, "locate")
	if err != nil {
		return nil, fmt.Errorf("the routing engine's URL cannot carry the locate path: %w", err)
	}

	return &Client{
		routeURL:  routeURL,
		traceURL:  traceURL,
		statusURL: statusURL,
		locateURL: locateURL,
		timeout:   timeout,
		http: &http.Client{
			// A redirect is refused rather than followed. The engine is the
			// deployment's own; one that redirects is misconfigured, and
			// following it would send the user's locations wherever it says.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// ErrNotDriven is the error Route wraps when the engine answers with a leg it
// does not report as driven by car.
var ErrNotDriven = errors.New("the routing engine did not route the leg for a car")

// noPathCode is the error code Valhalla answers a route with where its search
// finds no path between the locations: "No path could be found for input",
// 442 in `docs/docs/api/route/api-reference.md` at 3.9.1, the engine CI builds
// (§ Internal error codes and conditions, line 733; answered with HTTP 400,
// line 633). It is the one code Route reports
// as planner.ErrNoRoute (#271): every other code — a location with no road
// near it (171), too many places to avoid (157), a limit, an input the engine
// refuses — says nothing of whether a route keeping off the places exists.
const noPathCode = 442

// ErrWaysUnnamed is the error Route wraps when the engine could not name the
// ways a leg runs along, so the leg cannot be checked against the access
// markings and is not served.
var ErrWaysUnnamed = errors.New("the routing engine did not name the ways the leg runs along")

type location struct {
	NodeSnapTolerance *int    `json:"node_snap_tolerance,omitempty"`
	Lat               float64 `json:"lat"`
	Lon               float64 `json:"lon"`
}

type routeRequest struct {
	Alternates       int        `json:"alternates,omitempty"`
	Locations        []location `json:"locations"`
	ExcludeLocations []location `json:"exclude_locations,omitempty"`
	Costing          string     `json:"costing"`
	DirectionsType   string     `json:"directions_type"`
}

type routeResponse struct {
	Alternates []routeResponse `json:"alternates"`
	Trip       *struct {
		Legs []struct {
			Shape   *string `json:"shape"`
			Summary *struct {
				Time *float64 `json:"time"`
			} `json:"summary"`
			Maneuvers []struct {
				TravelMode string `json:"travel_mode"`
				TravelType string `json:"travel_type"`
			} `json:"maneuvers"`
		} `json:"legs"`
	} `json:"trip"`
}

// The map-matching request: the route's own encoded shape, walked edge by
// edge, with the four attributes the check reads and no others.
const shapeMatchEdgeWalk = "edge_walk"

var traceAttributes = []string{"edge.way_id", "edge.begin_shape_index", "edge.end_shape_index", "shape"}

type traceFilters struct {
	Attributes []string `json:"attributes"`
	Action     string   `json:"action"`
}

type traceRequest struct {
	EncodedPolyline string       `json:"encoded_polyline,omitempty"`
	Shape           []walkVertex `json:"shape,omitempty"`
	Costing         string       `json:"costing"`
	ShapeMatch      string       `json:"shape_match"`
	Filters         traceFilters `json:"filters"`
}

type traceEdgeRecord struct {
	WayID           uniqueField[int64] `json:"way_id"`
	BeginShapeIndex uniqueField[*int]  `json:"begin_shape_index"`
	EndShapeIndex   uniqueField[*int]  `json:"end_shape_index"`
}

type traceResponse struct {
	Shape uniqueField[*string]           `json:"shape"`
	Edges uniqueField[[]traceEdgeRecord] `json:"edges"`
}

type errorResponse struct {
	ErrorCode int    `json:"error_code"`
	Error     string `json:"error"`
}

// Route returns the route a car drives from one location to the other, as
// Valhalla's `auto` costing finds it keeping off the roads at each place avoid
// names, cut into the OpenStreetMap ways it runs along.
//
// The route's ends are where the engine placed the locations on its graph —
// for a car, on the nearest road a car may use — and so are generally near
// the locations rather than at them. A failure is an error: the engine
// unreachable or slower than the timeout, an answer it marks as an error, or
// one this adapter cannot hold to the documented shape, including a leg not
// reported as driven by car, which wraps ErrNotDriven, a leg whose ways the
// engine could not name, which wraps ErrWaysUnnamed, and a leg with no usable
// estimate of its time. The route's duration is the leg's `summary.time`.
//
// An answer that no path keeps off the places — the engine's error 442 to the
// route request, and to no other — wraps planner.ErrNoRoute, the one failure
// a warned leg is produced on (#271). The trace request's errors never do: a
// route the engine found and cannot then name the ways of is no statement
// about the roads.
func (c *Client) Route(ctx context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	routes, err := c.routes(ctx, from, to, avoid, 0)
	if err != nil {
		return planner.Route{}, err
	}
	return routes[0], nil
}

// Discovery disables intersection snapping for the probe point alone.
// In 3.9.1 exclude_locations accepts the location's node_snap_tolerance
// (route reference lines 45, 366). Zero still snaps an exact node match
// (src/loki/search.cc:914-919). Use identical inputs for locate and route,
// leaving the ordinary client and any additional access exclusions intact.
func (c *Client) Discovery() planner.RoutingProvider {
	probe := *c
	probe.discovery = true
	return &probe
}

func (c *Client) excludedLocations(avoid []planner.Point) []location {
	locations := make([]location, len(avoid))
	for i, p := range avoid {
		locations[i] = location{Lat: p.Latitude, Lon: p.Longitude}
	}
	if c.discovery && len(locations) > 0 {
		locations[0].NodeSnapTolerance = new(int)
	}
	return locations
}

// Routes asks for the least extra route that could meet FR-058. Valhalla
// 3.9.1 accepts alternates only for two locations and can return fewer
// (route API reference, line 319). Each alternate wraps its own trip
// (src/tyr/route_serializer_valhalla.cc, lines 684–719).
func (c *Client) Routes(ctx context.Context, from, to planner.Point) ([]planner.Route, error) {
	return c.routes(ctx, from, to, nil, 1)
}

func (c *Client) routes(ctx context.Context, from, to planner.Point, avoid []planner.Point, alternates int) ([]planner.Route, error) {
	raw, err := c.post(ctx, c.routeURL, routeRequest{
		Locations:        []location{{Lat: from.Latitude, Lon: from.Longitude}, {Lat: to.Latitude, Lon: to.Longitude}},
		ExcludeLocations: c.excludedLocations(avoid),
		Costing:          costingCar,
		DirectionsType:   directionsManeuvers,
		Alternates:       alternates,
	})

	var engine *engineFailure

	switch {
	case errors.As(err, &engine) && engine.code == noPathCode:
		return nil, fmt.Errorf("%w: %w", planner.ErrNoRoute, err)
	case err != nil:
		return nil, err
	}

	var response routeResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("the routing engine's answer is not a route: %w", err)
	}

	trips := []routeResponse{response}
	if alternates > 0 {
		trips = append(trips, response.Alternates...)
	}
	routes := make([]planner.Route, 0, len(trips))
	for _, trip := range trips {
		route, err := c.traceTrip(ctx, trip)
		if err != nil {
			return nil, err
		}
		routes = append(routes, route)
	}
	return routes, nil
}

func (c *Client) traceTrip(ctx context.Context, trip routeResponse) (planner.Route, error) {
	shape, duration, err := driven(trip)
	if err != nil {
		return planner.Route{}, err
	}

	points, err := decodeShape(shape)
	if err != nil {
		return planner.Route{}, fmt.Errorf("the routing engine's leg shape: %w", err)
	}
	if len(points) == 0 {
		return planner.Route{}, errors.New("the routing engine's leg shape has no vertices")
	}

	edges, err := c.traceShape(ctx, shape, points, costingCar)
	if err != nil {
		return planner.Route{}, err
	}
	return planner.Route{Edges: edges, Duration: duration}, nil
}

func (c *Client) traceShape(ctx context.Context, shape string, points []planner.Point, costing string) ([]planner.Edge, error) {
	raw, err := c.post(ctx, c.traceURL, traceRequest{
		EncodedPolyline: shape,
		Costing:         costing,
		ShapeMatch:      shapeMatchEdgeWalk,
		Filters:         traceFilters{Attributes: traceAttributes, Action: "include"},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWaysUnnamed, err)
	}

	edges, err := tracedEdges(raw, points)
	var mismatch *traceMismatch
	if costing == costingPedestrian && errors.As(err, &mismatch) && ctx.Err() == nil {
		last := len(points) - 1
		switch {
		case mismatch.missingLast(points):
			edges, err = c.matchWalkEndpoints(ctx, points, mismatch.edges)
		case last >= 3 && points[last-1] != points[last] &&
			len(mismatch.shape) == len(points) && slices.Equal(mismatch.shape[:last], points[:last]) &&
			slices.ContainsFunc(points[:last], func(p planner.Point) bool { return p != points[0] }):
			edges, err = c.retraceWalk(ctx, shape, points, mismatch.edges)
		}
	}
	if err != nil {
		if mismatch != nil {
			err = mismatch.describe(points, err)
		}
		return nil, fmt.Errorf("%w: %w", ErrWaysUnnamed, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return edges, nil
}

// locateRequest asks for the roads the engine maps each location to, by the
// costing a route is asked for with, so the search is the one exclude_locations
// goes through. verbose stays unsent: its default, false, still names each
// edge's way (locate API reference, line 34).
type locateRequest struct {
	Locations []location `json:"locations"`
	Costing   string     `json:"costing"`
}

type locateResult struct {
	Edges []struct {
		WayID *int64 `json:"way_id"`
	} `json:"edges"`
}

// Excluded returns, for each place in avoid and in its order, the ways of the
// edges the engine correlates it to, which are the edges Route keeps a route
// off for it (planner.Exclusions). An answer that holds a result for another
// number of places, a place with no edges — which the engine answers as
// `"edges": null` where it found no road (`locate_serializer.cc`, line 348) —
// or an edge naming no way, is an error: the engine has not said what it
// keeps off.
func (c *Client) Excluded(ctx context.Context, avoid []planner.Point) ([][]int64, error) {
	if len(avoid) == 0 {
		return nil, nil
	}

	raw, err := c.post(ctx, c.locateURL, locateRequest{Locations: c.excludedLocations(avoid), Costing: costingCar})
	if err != nil {
		return nil, err
	}

	var results []locateResult
	if err := json.Unmarshal(raw, &results); err != nil {
		return nil, fmt.Errorf("the routing engine's answer is not a locate result: %w", err)
	}

	if len(results) != len(avoid) {
		return nil, fmt.Errorf("the routing engine located %d places, and was asked for %d", len(results), len(avoid))
	}

	out := make([][]int64, len(results))

	for i, r := range results {
		if len(r.Edges) == 0 {
			return nil, fmt.Errorf("the routing engine maps place %d to no road", i)
		}

		for _, e := range r.Edges {
			if e.WayID == nil {
				return nil, fmt.Errorf("the routing engine maps place %d to an edge naming no way", i)
			}

			out[i] = append(out[i], *e.WayID)
		}
	}

	return out, nil
}

// post sends one request to the engine under the call timeout and returns the
// answer's body, or an error for an answer other than 200.
func (c *Client) post(ctx context.Context, target string, request any) ([]byte, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encoding the request: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("asking the routing engine: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the routing engine's answer: %w", err)
	}

	if len(raw) > maxResponseBytes {
		return nil, fmt.Errorf("the routing engine's answer exceeds %d bytes", maxResponseBytes)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, engineError(resp.StatusCode, raw)
	}

	return raw, nil
}

// engineFailure is an answer other than 200, with the code the engine's error
// body carries, or zero where it carries none.
type engineFailure struct {
	status int
	code   int
	msg    string
}

func (e *engineFailure) Error() string {
	if e.code == 0 {
		return fmt.Sprintf("the routing engine answered %d", e.status)
	}

	return fmt.Sprintf("the routing engine answered %d, error %d: %s", e.status, e.code, e.msg)
}

// engineError describes an answer other than 200 by the code and message the
// engine's error body carries, where it carries them.
func engineError(status int, raw []byte) error {
	var e errorResponse
	if err := json.Unmarshal(raw, &e); err != nil || e.ErrorCode == 0 {
		return &engineFailure{status: status}
	}

	return &engineFailure{status: status, code: e.ErrorCode, msg: e.Error}
}

// driven returns the encoded shape of the one leg a two-location route answer
// holds, and its estimated time, once every maneuver of it is reported as
// driven by car and the time is one a duration holds.
func driven(r routeResponse) (string, time.Duration, error) {
	if r.Trip == nil {
		return "", 0, errors.New("the routing engine's answer holds no trip")
	}

	// Two break locations make one leg (§ Trip legs and maneuvers).
	if n := len(r.Trip.Legs); n != 1 {
		return "", 0, fmt.Errorf("the routing engine's answer holds %d legs for two locations, want 1", n)
	}

	leg := r.Trip.Legs[0]

	if len(leg.Maneuvers) == 0 {
		return "", 0, fmt.Errorf("%w: the leg carries no maneuvers, so nothing says how it is travelled", ErrNotDriven)
	}

	for i, m := range leg.Maneuvers {
		if m.TravelMode != travelModeDrive || m.TravelType != travelTypeCar {
			return "", 0, fmt.Errorf("%w: maneuver %d is travelled as %q/%q, want %q/%q",
				ErrNotDriven, i, m.TravelMode, m.TravelType, travelModeDrive, travelTypeCar)
		}
	}

	if leg.Shape == nil {
		return "", 0, errors.New("the routing engine's leg carries no shape")
	}

	if leg.Summary == nil || leg.Summary.Time == nil {
		return "", 0, errors.New("the routing engine's leg carries no estimate of its time")
	}

	duration, err := seconds(*leg.Summary.Time)
	if err != nil {
		return "", 0, fmt.Errorf("the routing engine's leg time: %w", err)
	}

	return *leg.Shape, duration, nil
}

// seconds holds a time in seconds, as the engine writes a summary's, as a
// duration. It refuses one that is negative or not a number, and one past what
// a duration holds, infinity among them, rather than let the conversion wrap.
func seconds(s float64) (time.Duration, error) {
	if math.IsNaN(s) || s < 0 {
		return 0, fmt.Errorf("%v seconds is not a time", s)
	}

	if s >= float64(math.MaxInt64)/float64(time.Second) {
		return 0, fmt.Errorf("%v seconds is more than a duration holds", s)
	}

	return time.Duration(s * float64(time.Second)), nil
}

// sameWalk compares every vertex in order, ignoring only consecutive
// copies of the very same point. On Frönäs sjöväg, Valhalla 3.9.1
// repeats the first point in the route and the last in the trace.
// Leave the trace untouched: its edge indices include those copies.
func sameWalk(route, trace []planner.Point) bool {
	for len(route) > 0 && len(trace) > 0 {
		point := route[0]
		if trace[0] != point {
			return false
		}
		for len(route) > 0 && route[0] == point {
			route = route[1:]
		}
		for len(trace) > 0 && trace[0] == point {
			trace = trace[1:]
		}
	}
	return len(route) == 0 && len(trace) == 0
}

// tracedEdges cuts the matched shape of a trace answer into its edges.
//
// Even a complete walk can leave the route, including on the last
// approach. Coverage of the trace alone cannot establish agreement.
func tracedEdges(raw []byte, routeShape []planner.Point) ([]planner.Edge, error) {
	return indexedEdges(raw, routeShape, sameWalk)
}

func indexedEdges(raw []byte, routeShape []planner.Point, matches func([]planner.Point, []planner.Point) bool) ([]planner.Edge, error) {
	var r traceResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("the trace answer is not one: %w", err)
	}

	if r.Shape.value == nil {
		return nil, errors.New("the trace answer carries no shape")
	}

	shape, err := decodeShape(*r.Shape.value)
	if err != nil {
		return nil, fmt.Errorf("the trace answer's shape: %w", err)
	}

	if len(shape) < 2 {
		return nil, fmt.Errorf("the trace answer's shape has %d points", len(shape))
	}

	if len(r.Edges.value) == 0 {
		return nil, errors.New("the trace answer holds no edges")
	}

	edges := make([]planner.Edge, 0, len(r.Edges.value))
	next := 0

	for i, e := range r.Edges.value {
		if e.WayID.value <= 0 {
			return nil, fmt.Errorf("edge %d names no way", i)
		}

		if e.BeginShapeIndex.value == nil || e.EndShapeIndex.value == nil {
			return nil, fmt.Errorf("edge %d carries no stretch of the shape", i)
		}

		begin, end := *e.BeginShapeIndex.value, *e.EndShapeIndex.value

		if begin != next || end < begin || end >= len(shape) {
			return nil, fmt.Errorf("edge %d spans points %d to %d of %d, want it to start at %d", i, begin, end, len(shape), next)
		}

		stretch := shape[begin : end+1]
		if len(stretch) == 1 {
			stretch = []planner.Point{stretch[0], stretch[0]}
		}

		edges = append(edges, planner.Edge{WayID: e.WayID.value, Shape: append([]planner.Point(nil), stretch...)})
		next = end
	}

	if next != len(shape)-1 {
		return nil, fmt.Errorf("the edges end at point %d of %d, want the shape covered to its last", next, len(shape))
	}

	if len(routeShape) < 2 || !matches(routeShape, shape) {
		return nil, &traceMismatch{shape, edges}
	}
	return edges, nil
}
