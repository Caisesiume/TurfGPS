//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/Caisesiume/TurfGPS/service/internal/zonesync"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	wadFootway  = 1204688092
	wadJunction = 11165165724
)

type wadExtract struct{ basarExtract }

func (b wadExtract) Node(n osmpbf.Node) error {
	if n.ID == wadJunction && len(n.Tags) != 0 {
		return fmt.Errorf("junction tags changed: %v", n.Tags)
	}
	return b.bridgeExtract.Node(n)
}

func wadSite(t *testing.T) (planner.GroundSite, []planner.Point) {
	t.Helper()
	site := planner.GroundSite{ZoneID: 176645, Target: planner.Point{Latitude: 57.698572, Longitude: 11.950312},
		Stop: planner.StoppingPosition{DrivingWayID: 1204688091, At: planner.Point{Latitude: 57.6982765, Longitude: 11.9505199}}}
	// One matching record from each local zones-dump-<date>.json.
	for _, date := range []string{"2025-01-04", "2026-08-03"} {
		raw, err := os.ReadFile("testdata/wadlingsande-" + date + ".json")
		bridgeMust(t, err)
		rows, err := zonesync.ParseAllZones([]byte("[" + string(raw) + "]"))
		bridgeMust(t, err)
		if len(rows) != 1 || rows[0].ID != site.ZoneID || rows[0].Name != "WadlingsAnde" || rows[0].Latitude != site.Target.Latitude || rows[0].Longitude != site.Target.Longitude {
			t.Fatalf("%s target changed: %+v", date, rows)
		}
	}
	data, err := os.ReadFile("testdata/goteborg-inom-vallgraven.osm.pbf")
	bridgeMust(t, err)
	if digest := fmt.Sprintf("%x", sha256.Sum256(data)); digest != basarDigest {
		t.Fatalf("unexpected Göteborg extract %s", digest)
	}
	b := wadExtract{basarExtract{bridgeExtract{make(map[int64]planner.Point), make(map[int64]osmpbf.Way)}}}
	bridgeMust(t, osmpbf.Read(bytes.NewReader(data), b))
	road, foot := b.ways[site.Stop.DrivingWayID], b.ways[wadFootway]
	if !maps.Equal(road.Tags, map[string]string{"highway": "service", "surface": "asphalt"}) || !slices.Contains(road.Nodes, wadJunction) || b.points[wadJunction] != site.Stop.At {
		t.Fatalf("service junction %v %+v", b.points[wadJunction], road)
	}
	if !maps.Equal(foot.Tags, map[string]string{"highway": "footway", "surface": "paving_stones"}) || !slices.Equal(foot.Nodes, []int64{wadJunction, 11165165723, 11165165722, 11165165721, 11165165720, 11165165681, 11165165719, 11165165718}) {
		t.Fatalf("footway changed: %+v", foot)
	}
	var shape []planner.Point
	for _, id := range foot.Nodes {
		shape = append(shape, b.points[id])
	}
	vertex := metresFrom(site.Target, shape[5:6])
	segment := metresFrom(site.Target, shape[5:7])
	junction := metresFrom(site.Target, shape[:1])
	t.Logf("local projection: junction %.4f m, vertex %.4f m, segment %.4f m, PBF %v", junction, vertex, segment, shape)
	if math.Abs(vertex-1.26) > .005 || math.Abs(junction-35.14) > .005 || !(math.Abs(segment-0.265) < 0.001) || segment != metresFrom(site.Target, shape) {
		t.Fatal("unexpected mapped gaps")
	}
	for _, w := range b.ways {
		if w.Tags["highway"] != "footway" {
			continue
		}
		for _, id := range w.Nodes {
			if metresFrom(site.Target, []planner.Point{b.points[id]}) < vertex {
				t.Fatalf("closer footway vertex %d", id)
			}
		}
	}
	points := wadVertices()
	if !slices.EqualFunc(points, shape[:6], bridgeVertex) || points[0] == site.Stop.At || points[5] == site.Target {
		t.Fatalf("recorded route %v no longer matches mapped control %v with two endpoint gaps", points, shape)
	}
	return site, shape
}

// Valhalla 3.9.1, #618 job 164811174880. Only the expectation is
// reversed. Both directions request the original junction and dated zone.
func wadVertices() []planner.Point {
	return []planner.Point{
		{Latitude: 57.698277, Longitude: 11.950520},
		{Latitude: 57.698293, Longitude: 11.950627},
		{Latitude: 57.698473, Longitude: 11.950558},
		{Latitude: 57.698467, Longitude: 11.950498},
		{Latitude: 57.698588, Longitude: 11.950449},
		{Latitude: 57.698576, Longitude: 11.950332},
	}
}

func TestWadlingsAndeFixture(t *testing.T) {
	site, shape := wadSite(t)
	site.Load = planner.AccessLoad{ID: 1, SHA256: basarDigest}
	// End the offline control at the nearest mapped vertex, without interpolation.
	checkWadTerrain(t, site, shape[:6])
	checkWadTerrain(t, site, wadVertices())
}

func checkWadTerrain(t *testing.T, site planner.GroundSite, points []planner.Point) {
	t.Helper()
	terrain, err := elevation.NewTerrain(site.Load, nil, nil)
	bridgeMust(t, err)
	approaches, err := terrain.MappedApproaches(t.Context(), site)
	bridgeMust(t, err)
	if len(approaches) != 0 {
		t.Fatalf("unexpected approaches %+v", approaches)
	}
	// Use the pinned PBF way solely to exercise geometry validation.
	// A rejected engine trace supplies no way or access evidence.
	var spans []planner.WalkSpan
	var samples []planner.WalkSample
	for i, end := range points[1:] {
		span := planner.WalkSpan{WayID: wadFootway, From: points[i], To: end}
		spans = append(spans, span)
		samples = append(samples, planner.WalkSample{Span: span})
	}
	reject := func(want string) {
		t.Helper()
		got, err := terrain.CheckWalkTerrain(t.Context(), site, spans)
		if err == nil || err.Error() != want || !reflect.DeepEqual(got, planner.WalkTerrain{}) {
			t.Fatalf("want %q, got %+v %v", want, got, err)
		}
		t.Logf("terrain %v -> %v: %v", site.Stop.At, site.Target, err)
	}
	if site.Stop.At != points[0] {
		reject("unidentified or disconnected walking stretch")
		site.Stop.At = points[0]
	}
	reject("walk does not reach target")
	// Geometry-only control. Change the query endpoints, never extend the path.
	site.Target = points[len(points)-1]
	got, err := terrain.CheckWalkTerrain(t.Context(), site, spans)
	bridgeMust(t, err)
	if !reflect.DeepEqual(got, planner.WalkTerrain{Site: site, Samples: samples}) {
		t.Fatalf("unexpected terrain evidence %+v", got)
	}
	t.Logf("terrain accepts actual vertices only, %d spans without grades or clearance", len(spans))
}

func TestWadlingsAndePairedWalk(t *testing.T) {
	site, _ := wadSite(t)
	ctx := t.Context()
	c, err := New(engineUnderTest(t), 30*time.Second)
	bridgeMust(t, err)
	pool, err := pgxpool.New(ctx, requiredEnv(t, testDatabaseEnv))
	bridgeMust(t, err)
	defer pool.Close()
	store, err := accessstore.New(pool, nil)
	bridgeMust(t, err)
	site.Load, err = store.CurrentLoad(ctx)
	bridgeMust(t, err)
	tiles := c.TileIdentity(requiredEnv(t, testTileRecordEnv))
	sha, err := tiles.ExtractSHA256(ctx)
	bridgeMust(t, err)
	if sha != basarDigest || site.Load.SHA256 != basarDigest {
		t.Fatalf("tiles %s publication %+v", sha, site.Load)
	}

	// A shared node is a request location only. No established speed, parking
	// feature or reviewed stopping evidence is supplied.
	p, err := planner.New(c, heldCopy{}, store, tiles, planner.EndsWithin(testEndTolerance))
	bridgeMust(t, err)
	offer, err := p.SelectStopOffer(ctx, site.Target, site.Stop)
	bridgeMust(t, err)
	if offer != planner.OfferWithheld || offer.Accept() == nil {
		t.Errorf("unverified junction offered: %v", offer)
	}

	var outbound *traceMismatch
	t.Run("outbound", func(t *testing.T) {
		outbound = wadDirection(t, c, pool, site, false)
	})
	t.Run("return", func(t *testing.T) {
		wadDirection(t, c, pool, site, true)
	})
	trip, err := planner.TraceWalk(ctx, c, store, site.Load, site.Stop.At, site.Target)
	var mismatch *traceMismatch
	if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, ErrWaysUnnamed) || !errors.As(err, &mismatch) ||
		!reflect.DeepEqual(mismatch, outbound) || !reflect.DeepEqual(trip, planner.WalkTrace{}) {
		t.Fatalf("want outbound trace refusal without partial facts, got %+v: %v", trip, err)
	}
}

func wadDirection(t *testing.T, c *Client, pool *pgxpool.Pool, site planner.GroundSite, back bool) *traceMismatch {
	t.Helper()
	from, to := site.Stop.At, site.Target
	want := wadVertices()
	if back {
		from, to = to, from
		slices.Reverse(want)
	}
	rec := &wadRecorder{next: http.DefaultTransport}
	original := c.http.Transport
	c.http.Transport = rec
	defer func() { c.http.Transport = original }()
	path, err := c.PedestrianPath(t.Context(), from, to)
	t.Logf("request %v -> %v: %v", from, to, err)
	if len(rec.calls) < 2 {
		t.Fatalf("missing route or trace: %v", err)
	}
	points := rec.calls[0].route(t, from, to)
	if !slices.Equal(points, want) {
		t.Fatalf("/route %v, want %v", points, want)
	}
	at := points[len(points)-1]
	if back {
		at = points[0]
	}
	var gap float64
	bridgeMust(t, pool.QueryRow(t.Context(), `SELECT ST_Distance(ST_MakePoint($1,$2)::geography,ST_MakePoint($3,$4)::geography)`,
		at.Longitude, at.Latitude, site.Target.Longitude, site.Target.Latitude).Scan(&gap))
	t.Logf("/route %v, target gap %.8f m", points, gap)
	if gap != 1.27306908 {
		t.Errorf("want 1.27306908 m, got %.12f", gap)
	}

	raw := rec.calls[1].mismatch(t, points)
	if back {
		// The full return trace changes only the last vertex. Production
		// retries its four-vertex prefix, whose own shape must also disagree.
		if len(rec.calls) != 3 || len(raw.shape) != 6 || !slices.Equal(raw.shape[:5], points[:5]) {
			t.Fatalf("unexpected return recovery: %d calls, trace %v", len(rec.calls), raw.shape)
		}
		t.Log("checking return walking prefix")
		raw = rec.calls[2].mismatch(t, points[:4])
	} else {
		if len(rec.calls) != 2 {
			t.Fatalf("unexpected outbound recovery: %d calls", len(rec.calls))
		}
		checkWadTerrain(t, site, points)
	}
	var mismatch *traceMismatch
	if !errors.Is(err, ErrWaysUnnamed) || !errors.As(err, &mismatch) || !reflect.DeepEqual(mismatch, raw) || !reflect.DeepEqual(path, planner.PedestrianPath{}) {
		t.Fatalf("want rejection of recorded trace without path, got %+v: %v", path, err)
	}
	return mismatch
}

// Inspect the exact requests made by PedestrianPath, including recovery.
// Replay the untouched response body to the production decoder.
type wadRecorder struct {
	next  http.RoundTripper
	calls []wadCall
}

type wadCall struct {
	path              string
	request, response []byte
}

func (r *wadRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.GetBody == nil {
		return nil, errors.New("cannot record request body")
	}
	body, err := req.GetBody()
	if err != nil {
		return nil, err
	}
	request, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil {
		return nil, err
	}
	resp, err := r.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	response, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(response))
	r.calls = append(r.calls, wadCall{req.URL.Path, request, response})
	return resp, nil
}

func (call wadCall) route(t *testing.T, from, to planner.Point) []planner.Point {
	t.Helper()
	var req routeRequest
	bridgeMust(t, json.Unmarshal(call.request, &req))
	locations := []location{{Lat: from.Latitude, Lon: from.Longitude}, {Lat: to.Latitude, Lon: to.Longitude}}
	if call.path != "/route" || req.Costing != costingPedestrian || !slices.Equal(req.Locations, locations) {
		t.Fatalf("unexpected request %s %s", call.path, call.request)
	}
	var answer routeResponse
	bridgeMust(t, json.Unmarshal(call.response, &answer))
	if answer.Trip == nil || len(answer.Trip.Legs) != 1 || answer.Trip.Legs[0].Shape == nil {
		t.Fatal("missing pedestrian leg")
	}
	points, err := decodeShape(*answer.Trip.Legs[0].Shape)
	bridgeMust(t, err)
	return points
}

func (call wadCall) mismatch(t *testing.T, want []planner.Point) *traceMismatch {
	t.Helper()
	var req traceRequest
	bridgeMust(t, json.Unmarshal(call.request, &req))
	if call.path != "/trace_attributes" || req.Costing != costingPedestrian || req.ShapeMatch != shapeMatchEdgeWalk || req.EncodedPolyline != encodeShape(want) {
		t.Fatalf("unexpected trace request %s %s", call.path, call.request)
	}
	var trace traceResponse
	bridgeMust(t, json.Unmarshal(call.response, &trace))
	if trace.Shape.value == nil {
		t.Fatal("missing raw trace shape")
	}
	shape, err := decodeShape(*trace.Shape.value)
	bridgeMust(t, err)
	first := 0
	for first < len(shape) && first < len(want) && shape[first] == want[first] {
		first++
	}
	t.Logf("/trace_attributes requested %v, returned %v, first differing index %d", want, shape, first)
	for _, edge := range trace.Edges.value {
		begin, end := edge.BeginShapeIndex.value, edge.EndShapeIndex.value
		if begin == nil || end == nil {
			t.Fatal("missing edge indices")
		}
		t.Logf("way %d indices %d..%d", edge.WayID.value, *begin, *end)
	}
	if first == len(shape) && first == len(want) {
		t.Fatal("raw trace unexpectedly matches route")
	}
	_, err = indexedEdges(call.response, want, slices.Equal[[]planner.Point])
	var mismatch *traceMismatch
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected indexed shape mismatch: %v", err)
	}
	return mismatch
}
