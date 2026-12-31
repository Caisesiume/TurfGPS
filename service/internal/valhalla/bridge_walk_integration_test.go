//go:build valhalla

package valhalla

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5/pgxpool"
)

type bridgeExtract struct {
	points map[int64]planner.Point
	ways   map[int64]osmpbf.Way
}

func (bridgeExtract) Header(osmpbf.Header) error     { return nil }
func (bridgeExtract) Relation(osmpbf.Relation) error { return nil }
func (b bridgeExtract) Node(n osmpbf.Node) error {
	b.points[n.ID] = planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	return nil
}
func (b bridgeExtract) Way(w osmpbf.Way) error {
	switch w.ID {
	case 1179958576, 44500665, 139212861:
		b.ways[w.ID] = w
	}
	return nil
}

func readBrunnsparksbron(t *testing.T) ([]planner.WalkSpan, string, map[int64]osmpbf.Way) {
	t.Helper()
	data, err := os.ReadFile("testdata/goteborg-inom-vallgraven.osm.pbf")
	if err != nil {
		t.Fatal(err)
	}
	b := bridgeExtract{make(map[int64]planner.Point), make(map[int64]osmpbf.Way)}
	if err := osmpbf.Read(bytes.NewReader(data), b); err != nil {
		t.Fatal(err)
	}
	var spans []planner.WalkSpan
	for _, want := range []struct {
		id      int64
		surface string
		nodes   []int64
	}{
		{1179958576, "paving_stones", []int64{10959273407, 10959273408, 10959273409, 565429970}},
		{44500665, "wood", []int64{565429970, 1552927795}},
		{139212861, "paving_stones", []int64{1552927795, 1916846205, 565429964}},
	} {
		w := b.ways[want.id]
		if w.Tags["highway"] != "footway" || w.Tags["surface"] != want.surface || !slices.Equal(w.Nodes, want.nodes) {
			t.Fatalf("unexpected bridge crossing way %d: %+v", want.id, w)
		}
		if w.ID == 44500665 && (w.Tags["bridge"] != "yes" || w.Tags["bridge:name"] != "Brunnsparksbron" || w.Tags["layer"] != "1") {
			t.Fatalf("lost mapped bridge: %+v", w)
		}
		for i, id := range w.Nodes {
			p, ok := b.points[id]
			if !ok {
				t.Fatalf("missing node %d", id)
			}
			if i > 0 {
				spans = append(spans, planner.WalkSpan{WayID: w.ID, From: b.points[w.Nodes[i-1]], To: p})
			}
		}
	}
	// Source snapshot documented in testdata/README.md. Changing it
	// requires checking the independently pinned inset controls again.
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if digest != "5de875e4739bde9a90528e7fb2f68a019a083a143e876358e7800fdd86c3fb97" {
		t.Fatalf("unexpected Brunnsparksbron extract %s", digest)
	}
	return spans, digest, b.ways
}

func bridgeVertices(spans []planner.WalkSpan) []planner.Point {
	vertices := []planner.Point{spans[0].From}
	for _, span := range spans {
		vertices = append(vertices, span.To)
	}
	return vertices
}

func TestBrunnsparksbronFixture(t *testing.T) {
	out, _, _ := readBrunnsparksbron(t)
	vertices := bridgeVertices(out)
	decoded, err := decodeShape(encodeShape(vertices))
	if err != nil || !slices.EqualFunc(decoded, vertices, bridgeVertex) {
		t.Fatalf("PBF %v polyline %v: %v", vertices, decoded, err)
	}
	t.Logf("PBF %v polyline %v", vertices, decoded)
	for i, s := range out {
		if s.From == s.To || (i > 0 && out[i-1].To != s.From) {
			t.Fatalf("broken crossing at %+v", s)
		}
	}
}

// Replay only one response to ensure TraceWalk requires a second route.
type oneWayBridge struct {
	path    planner.PedestrianPath
	missing error
}

func (r oneWayBridge) PedestrianPath(_ context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	if from == r.path.RequestedFrom && to == r.path.RequestedTo {
		return r.path, nil
	}
	if from == r.path.RequestedTo && to == r.path.RequestedFrom {
		return planner.PedestrianPath{}, r.missing
	}
	return planner.PedestrianPath{}, errors.New("unexpected bridge request")
}

// Valhalla 3.9.1, CI 52801448131 (#546). Raw traces miss the approaches.
func TestBrunnsparksbronRoundTrip(t *testing.T) {
	want, sha, _ := readBrunnsparksbron(t)
	ctx := t.Context()
	c, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, requiredEnv(t, testDatabaseEnv))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store, err := accessstore.New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	load, err := store.CurrentLoad(ctx)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := c.TileIdentity(requiredEnv(t, testTileRecordEnv)).ExtractSHA256(ctx)
	if err != nil || digest != sha || load.SHA256 != sha {
		t.Fatalf("bridge extract %s tiles %s load %+v: %v", sha, digest, load, err)
	}
	// Both full routes omit 565429964 at the north end, stopping or
	// starting at 1916846205. The inset requests that vertex directly.
	t.Run("full approaches", func(t *testing.T) {
		trip, spans := checkCrossing(t, c, store, load, want, want[:5])
		if !t.Failed() {
			checkBridgeProfile(t, load, trip, store, spans[:5])
		}
	})
	t.Run("six spans each way", func(t *testing.T) {
		// Request the synthetic stop at the polyline6 vertex itself.
		// Never change an endpoint on a response after routing.
		request := slices.Clone(want)
		request[0].From = planner.Point{Latitude: 57.706747, Longitude: 11.968826}
		trip, spans := checkCrossing(t, c, store, load, request, want[:5])
		if !t.Failed() {
			checkBridgeProfile(t, load, trip, store, spans[:5])
		}
	})
	t.Run("one span on each approach", func(t *testing.T) {
		inset := want[2:5]
		trip, spans := checkCrossing(t, c, store, load, inset, inset)
		if !t.Failed() {
			measureTracedInset(t, store, load, spans)
			checkBridgeProfile(t, load, trip, store, spans[:len(inset)])
		}
	})
	// Kungsgatan is independently exercised by TestPedestrianPathOnPinnedTiles.
	t.Run("missing return", func(t *testing.T) {
		out, err := c.PedestrianPath(t.Context(), westEnd, eastEnd)
		if err != nil {
			t.Fatal(err)
		}
		missing := errors.New("no return route")
		trip, err := planner.TraceWalk(t.Context(), oneWayBridge{out, missing}, store, load, westEnd, eastEnd)
		if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, missing) || !reflect.DeepEqual(trip, planner.WalkTrace{}) {
			t.Fatalf("missing return: got %+v, %v, want empty unchecked walk", trip, err)
		}
	})
}

func checkCrossing(t *testing.T, c *Client, store *accessstore.Store, load planner.AccessLoad, request, mapped []planner.WalkSpan) (planner.WalkTrace, []planner.WalkSpan) {
	t.Helper()
	from, to := request[0].From, request[len(request)-1].To
	vertices := bridgeVertices(mapped)
	var ids []int64
	for _, span := range mapped {
		ids = append(ids, span.WayID)
	}
	var spans []planner.WalkSpan
	for i, name := range []string{"outbound", "return"} {
		t.Run(name, func(t *testing.T) {
			points, encoded := bridgeRoute(t, c, from, to)
			if encoded != encodeShape(vertices) {
				t.Fatalf("/route %v differs from mapped vertices %v", points, vertices)
			}
			for j, id := range ids {
				spans = append(spans, planner.WalkSpan{WayID: id, From: points[j], To: points[j+1]})
			}

			// All but the full return lose exactly the last approach.
			last := len(ids) - 1
			trace, ways := points[:last+1], ids[:last]
			if len(request) != len(mapped) && i == 1 {
				trace = append(slices.Clone(trace), planner.Point{Latitude: 57.706828, Longitude: 11.968781})
				ways = append(slices.Clone(ways), 1179958583)
			}
			checkBridgeTrace(t, c, encoded, trace, ways)

			// Exercise each production request independently, even if the
			// opposite direction would abort TraceWalk first.
			path, err := c.PedestrianPath(t.Context(), from, to)
			if len(request) != len(mapped) && i == 1 {
				// The inset return independently pins the encoded prefix:
				// it stops one span short. Check both tight requests here.
				join := len(points) - 3
				t.Run("prefix final pair", func(t *testing.T) {
					// Pinned job 52873675123 repeated the endpoint on the same way.
					want := []planner.Point{points[join-1], points[join], points[join]}
					id := ids[join-1]
					checkTightBridgeTrace(t, c, points[join-1:join+1], want, []int64{id, id})
				})
				t.Run("suffix", func(t *testing.T) {
					checkTightBridgeTrace(t, c, points[join:], points[join:], ids[join:])
				})
			}
			if err != nil || path.RequestedFrom != from || path.RequestedTo != to || !slices.Equal(joined(path.Edges), points) {
				t.Fatalf("walking route %+v, want %v: %v", path, points, err)
			}
			var got []int64
			for _, edge := range path.Edges {
				for range edge.Shape[1:] {
					got = append(got, edge.WayID)
				}
			}
			if !slices.Equal(got, ids) {
				t.Fatalf("directed ways %v, want %v", got, ids)
			}
		})
		from, to = to, from
		slices.Reverse(vertices)
		slices.Reverse(ids)
	}
	if t.Failed() {
		return planner.WalkTrace{}, nil
	}
	trip, err := planner.TraceWalk(t.Context(), c, store, load, from, to)
	if len(request) != len(mapped) {
		// Both routes still snap short of the requested north endpoint.
		if spans[len(mapped)-1].To == to || spans[len(mapped)].From != spans[len(mapped)-1].To {
			t.Fatalf("lost north snap gap at %v: %v", to, spans)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	var got []planner.WalkSpan
	way := 0
	for _, path := range []planner.PedestrianPath{trip.Outbound, trip.Return} {
		if path.RequestedFrom != from || path.RequestedTo != to {
			t.Fatalf("lost original request: %+v", path)
		}
		for _, edge := range path.Edges {
			if way >= len(trip.Ways) || trip.Ways[way].WayID != edge.WayID || !trip.Ways[way].Checked {
				t.Fatalf("missing published way for %+v: %+v", edge, trip.Ways)
			}
			way++
			for j, end := range edge.Shape[1:] {
				if start := edge.Shape[j]; start != end {
					got = append(got, planner.WalkSpan{WayID: edge.WayID, From: start, To: end})
				}
			}
		}
		from, to = to, from
	}
	if way != len(trip.Ways) || !slices.Equal(got, spans) {
		t.Fatalf("directed spans %v, want %v; ways %v", got, spans, trip.Ways)
	}
	t.Logf("TraceWalk directed spans %v; published ways %+v", got, trip.Ways)
	return trip, got
}

func bridgeVertex(a, b planner.Point) bool {
	return math.Abs(a.Latitude-b.Latitude) <= 1/shapePrecision && math.Abs(a.Longitude-b.Longitude) <= 1/shapePrecision
}

func bridgeRoute(t *testing.T, c *Client, from, to planner.Point) ([]planner.Point, string) {
	t.Helper()
	raw, err := c.post(t.Context(), c.routeURL, routeRequest{
		Locations: []location{{Lat: from.Latitude, Lon: from.Longitude}, {Lat: to.Latitude, Lon: to.Longitude}},
		Costing:   costingPedestrian, DirectionsType: directionsManeuvers,
	})
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Trip uniqueField[footTrip] `json:"trip"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	legs := response.Trip.value.Legs.value
	if len(legs) != 1 || len(legs[0].Maneuvers.value) == 0 {
		t.Fatalf("expected one leg with maneuvers: %s", raw)
	}
	for j, m := range legs[0].Maneuvers.value {
		if m.Mode.value != "pedestrian" || m.Kind.value != "foot" {
			t.Fatalf("maneuver %d: %s/%s", j, m.Mode.value, m.Kind.value)
		}
	}
	encoded := legs[0].Shape.value
	points, err := decodeShape(encoded)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("/route %v", points)
	return points, encoded
}

// Build the raw fixture request independently of walkTraceRequest.
func checkTightBridgeTrace(t *testing.T, c *Client, points, want []planner.Point, ids []int64) {
	t.Helper()
	shape := make([]map[string]any, len(points))
	for i, p := range points {
		shape[i] = map[string]any{"lat": p.Latitude, "lon": p.Longitude}
	}
	shape[0]["search_cutoff"] = 1
	shape[len(shape)-1]["search_cutoff"] = 1
	req := map[string]any{
		"shape": shape, "shape_match": "edge_walk", "costing": "pedestrian",
		"filters": traceFilters{Attributes: traceAttributes, Action: "include"},
	}
	raw, err := c.post(t.Context(), c.traceURL, req)
	if err != nil {
		t.Fatal(err)
	}
	checkBridgeAnswer(t, raw, want, ids)
}

func checkBridgeTrace(t *testing.T, c *Client, encoded string, want []planner.Point, ids []int64) {
	t.Helper()
	raw, err := c.post(t.Context(), c.traceURL, traceRequest{
		EncodedPolyline: encoded, Costing: costingPedestrian, ShapeMatch: shapeMatchEdgeWalk,
		Filters: traceFilters{Attributes: traceAttributes, Action: "include"},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkBridgeAnswer(t, raw, want, ids)
}

func checkBridgeAnswer(t *testing.T, raw []byte, want []planner.Point, ids []int64) {
	t.Helper()
	var trace traceResponse
	if err := json.Unmarshal(raw, &trace); err != nil || trace.Shape.value == nil {
		t.Fatalf("trace %s: %v", raw, err)
	}
	points, err := decodeShape(*trace.Shape.value)
	if err != nil || len(points) < 2 {
		t.Fatalf("trace shape %s: %v", raw, err)
	}
	if !slices.Equal(points, want) || len(trace.Edges.value) != len(ids) {
		t.Fatalf("trace %v (%s), want %v on %v", points, raw, want, ids)
	}
	for i, e := range trace.Edges.value {
		begin, end := e.BeginShapeIndex.value, e.EndShapeIndex.value
		if e.WayID.value != ids[i] || begin == nil || end == nil || *begin != i || *end != i+1 {
			t.Fatalf("trace edge %d: want way %d spanning %d..%d in %s", i, ids[i], i, i+1, raw)
		}
	}
	t.Logf("/trace_attributes %v on %v", points, ids)
}

func measureTracedInset(t *testing.T, store *accessstore.Store, load planner.AccessLoad, spans []planner.WalkSpan) {
	t.Helper()
	distances, err := store.WalkingDistances(t.Context(), load, spans)
	if err != nil || len(distances) != 6 {
		t.Fatalf("round-trip distances %v: %v", distances, err)
	}
	var total float64
	for _, d := range distances {
		if !(d > 0) || math.IsInf(d, 0) {
			t.Fatalf("invalid span distance %v", d)
		}
		total += d
	}
	t.Logf("Way-checked inset round trip (terrain unverified): %d directed spans, %.2f m", len(distances), total)
}
