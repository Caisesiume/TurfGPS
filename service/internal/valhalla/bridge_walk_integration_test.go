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

func readBrunnsparksbron(t *testing.T) ([]planner.WalkSpan, string) {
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
	return spans, fmt.Sprintf("%x", sha256.Sum256(data))
}

func retracesBridge(out, back []planner.WalkSpan) bool {
	if len(out) == 0 || len(out) != len(back) {
		return false
	}
	for i, s := range out {
		r := back[len(back)-1-i]
		if r.WayID != s.WayID || r.From != s.To || r.To != s.From {
			return false
		}
	}
	return true
}

func TestBrunnsparksbronFixture(t *testing.T) {
	out, _ := readBrunnsparksbron(t)
	vertices := []planner.Point{out[0].From}
	for _, span := range out {
		vertices = append(vertices, span.To)
	}
	decoded, err := decodeShape(encodeShape(vertices))
	if err != nil || !slices.EqualFunc(decoded, vertices, bridgeVertex) {
		t.Fatalf("PBF %v polyline %v: %v", vertices, decoded, err)
	}
	t.Logf("PBF %v polyline %v", vertices, decoded)
	var back []planner.WalkSpan
	for i := len(out) - 1; i >= 0; i-- {
		s := out[i]
		if s.From == s.To || (i > 0 && out[i-1].To != s.From) {
			t.Fatalf("broken crossing at %+v", s)
		}
		back = append(back, planner.WalkSpan{WayID: s.WayID, From: s.To, To: s.From})
	}
	if !retracesBridge(out, back) {
		t.Fatal("rejected exact reverse")
	}
	back[0].WayID = 1179958576
	if retracesBridge(out, back) {
		t.Fatal("accepted different return approach on identical geometry")
	}
}

// Replay only the outbound response to ensure TraceWalk requires a second route.
type outboundOnlyBridge struct {
	path    planner.PedestrianPath
	missing error
}

func (r outboundOnlyBridge) PedestrianPath(_ context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	if from == r.path.RequestedFrom && to == r.path.RequestedTo {
		return r.path, nil
	}
	if from == r.path.RequestedTo && to == r.path.RequestedFrom {
		return planner.PedestrianPath{}, r.missing
	}
	return planner.PedestrianPath{}, errors.New("unexpected bridge request")
}

// #533 checks mapped connectivity and directed visits only. Surface tags
// supply neither a terrain profile nor clearance or stop eligibility.
func TestBrunnsparksbronRoundTrip(t *testing.T) {
	want, sha := readBrunnsparksbron(t)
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
	t.Run("full approaches", func(t *testing.T) {
		routes, traces := bridgeRoutes(t, c, want)
		if sameWalk(routes[0], traces[0]) && sameWalk(routes[1], traces[1]) {
			t.Error("neither directed trace reproduces the full crossing mismatch")
		}
		trip, err := planner.TraceWalk(t.Context(), c, store, load, want[0].From, want[len(want)-1].To)
		expected := fmt.Sprintf("%v: walking route: %v: the trace shape differs from the route", planner.ErrAccessUnchecked, ErrWaysUnnamed)
		if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, ErrWaysUnnamed) || err.Error() != expected || !reflect.DeepEqual(trip, planner.WalkTrace{}) {
			t.Fatalf("want empty walk and %q, got %+v, %v", expected, trip, err)
		}
	})
	// 10959273409 -> 565429970 -> 1552927795 -> 1916846205.
	t.Run("one span on each approach", func(t *testing.T) {
		inset := want[2:5]
		routes, traces := bridgeRoutes(t, c, inset)
		for i := range routes {
			if !sameWalk(routes[i], traces[i]) {
				t.Errorf("leg %d: raw %v trace %v", i, routes[i], traces[i])
			}
		}
		trip, err := planner.TraceWalk(t.Context(), c, store, load, inset[0].From, inset[len(inset)-1].To)
		if err != nil {
			t.Fatal(err)
		}
		for i, path := range []planner.PedestrianPath{trip.Outbound, trip.Return} {
			if !sameWalk(routes[i], joined(path.Edges)) {
				t.Fatalf("leg %d: raw %v checked %+v", i, routes[i], path)
			}
		}
		checkBridgeTrip(t, store, load, inset, trip)
	})
	// Kungsgatan is independently exercised by TestPedestrianPathOnPinnedTiles.
	t.Run("missing return", func(t *testing.T) {
		out, err := c.PedestrianPath(t.Context(), westEnd, eastEnd)
		if err != nil {
			t.Fatal(err)
		}
		missing := errors.New("no return route")
		trip, err := planner.TraceWalk(t.Context(), outboundOnlyBridge{out, missing}, store, load, westEnd, eastEnd)
		if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, missing) || !reflect.DeepEqual(trip, planner.WalkTrace{}) {
			t.Fatalf("missing return: got %+v, %v, want empty unchecked walk", trip, err)
		}
	})
}

func bridgeVertex(a, b planner.Point) bool {
	return math.Abs(a.Latitude-b.Latitude) <= 1/shapePrecision && math.Abs(a.Longitude-b.Longitude) <= 1/shapePrecision
}

func bridgeRoutes(t *testing.T, c *Client, spans []planner.WalkSpan) (routes, traces [2][]planner.Point) {
	t.Helper()
	vertices := []planner.Point{spans[0].From}
	for _, span := range spans {
		vertices = append(vertices, span.To)
	}

	for i, name := range []string{"outbound", "return"} {
		t.Run(name, func(t *testing.T) {
			from, to := vertices[0], vertices[len(vertices)-1]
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
			routes[i] = points
			t.Logf("PBF %v /route %v", vertices, points)
			traces[i] = bridgeTraceShape(t, c, encoded)
			if !slices.EqualFunc(points, vertices, bridgeVertex) {
				t.Errorf("route %v differs from PBF %v", points, vertices)
			}
		})
		slices.Reverse(vertices)
	}
	back := slices.Clone(routes[1])
	slices.Reverse(back)
	if !slices.Equal(routes[0], back) {
		t.Errorf("raw legs do not retrace exactly: %v", routes)
	}
	return routes, traces
}

// Compare the raw responses independently of TraceWalk's own requests.
func bridgeTraceShape(t *testing.T, c *Client, encoded string) []planner.Point {
	t.Helper()
	raw, err := c.post(t.Context(), c.traceURL, traceRequest{
		EncodedPolyline: encoded, Costing: costingPedestrian, ShapeMatch: shapeMatchEdgeWalk,
		Filters: traceFilters{Attributes: traceAttributes, Action: "include"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var trace traceResponse
	if err := json.Unmarshal(raw, &trace); err != nil || trace.Shape.value == nil {
		t.Fatalf("trace %s: %v", raw, err)
	}
	points, err := decodeShape(*trace.Shape.value)
	if err != nil || len(points) < 2 {
		t.Fatalf("trace shape %s: %v", raw, err)
	}
	t.Logf("trace %v response %s", points, raw)
	return points
}

func checkBridgeTrip(t *testing.T, store *accessstore.Store, load planner.AccessLoad, want []planner.WalkSpan, trip planner.WalkTrace) {
	t.Helper()
	ctx := t.Context()
	var legs [2][]planner.WalkSpan
	visit := 0
	for i, path := range []planner.PedestrianPath{trip.Outbound, trip.Return} {
		for _, e := range path.Edges {
			surface := "paving_stones"
			if e.WayID == 44500665 {
				surface = "wood"
			}
			expected := planner.PedestrianWay{WayID: e.WayID, Checked: true, PlainSurfaceTag: surface}
			if visit >= len(trip.Ways) || trip.Ways[visit] != expected {
				t.Fatalf("visit %d want %+v in %+v", visit, expected, trip.Ways)
			}
			visit++
			for j := 1; j < len(e.Shape); j++ {
				legs[i] = append(legs[i], planner.WalkSpan{WayID: e.WayID, From: e.Shape[j-1], To: e.Shape[j]})
			}
		}
	}
	out, back := legs[0], legs[1]
	if visit != len(trip.Ways) || len(out) != len(want) || !retracesBridge(out, back) {
		t.Fatalf("expected complete retracing of %v, got %v and %v with %v", want, out, back, trip.Ways)
	}
	// Only PBF-to-polyline comparisons allow encoding precision. TraceWalk
	// checks exact joins and the two directed traces must match exactly.
	for i, s := range out {
		w := want[i]
		if s.WayID != w.WayID || !bridgeVertex(s.From, w.From) || !bridgeVertex(s.To, w.To) {
			t.Fatalf("span %d got %+v want %+v", i, s, w)
		}
	}
	distances, err := store.WalkingDistances(ctx, load, slices.Concat(out, back))
	if err != nil || len(distances) != 2*len(want) {
		t.Fatalf("round-trip distances %v: %v", distances, err)
	}
	var total float64
	for _, d := range distances {
		if !(d > 0) || math.IsInf(d, 0) {
			t.Fatalf("invalid span distance %v", d)
		}
		total += d
	}
	t.Logf("Brunnsparksbron round trip: %d directed spans, %.2f m", len(distances), total)
}
