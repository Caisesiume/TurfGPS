//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"math"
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
	return site, shape
}

func TestWadlingsAndeFixture(t *testing.T) {
	site, shape := wadSite(t)
	site.Load = planner.AccessLoad{ID: 1, SHA256: basarDigest}
	// End the offline control at the nearest mapped vertex, without interpolation.
	checkWadTerrain(t, site, shape[:6])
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
	site, mapped := wadSite(t)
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

	from, to := site.Stop.At, site.Target
	var paths [2]planner.PedestrianPath
	var ways []planner.PedestrianWay
	for i, name := range []string{"outbound", "return"} {
		t.Run(name, func(t *testing.T) {
			path, evidence := wadDirection(t, c, pool, store, site, mapped, from, to)
			paths[i] = path
			ways = append(ways, evidence...)
		})
		from, to = to, from
	}
	trip, err := planner.TraceWalk(ctx, c, store, site.Load, site.Stop.At, site.Target)
	bridgeMust(t, err)
	if !reflect.DeepEqual(trip, planner.WalkTrace{Outbound: paths[0], Return: paths[1], Ways: ways}) {
		t.Fatalf("round trip changed: %+v", trip)
	}
	if t.Failed() {
		return
	}
	out, back := joined(trip.Outbound.Edges), joined(trip.Return.Edges)
	slices.Reverse(back)
	if !slices.Equal(out, back) {
		t.Errorf("return does not retrace outbound: %v vs %v", out, back)
	}
	checkWadTerrain(t, site, out)
}

func wadDirection(t *testing.T, c *Client, pool *pgxpool.Pool, store *accessstore.Store, site planner.GroundSite, mapped []planner.Point, from, to planner.Point) (planner.PedestrianPath, []planner.PedestrianWay) {
	t.Helper()
	points, _ := bridgeRoute(t, c, from, to)
	if len(points) < 2 {
		t.Fatal("short pedestrian route")
	}
	start, at := points[0], points[len(points)-1]
	if from == site.Target {
		start, at = at, start
	}
	var gap float64
	err := pool.QueryRow(t.Context(), `SELECT ST_Distance(ST_MakePoint($1,$2)::geography,ST_MakePoint($3,$4)::geography)`,
		at.Longitude, at.Latitude, site.Target.Longitude, site.Target.Latitude).Scan(&gap)
	bridgeMust(t, err)
	t.Logf("request %v -> %v, target gap %.8f m", from, to, gap)
	path, err := c.PedestrianPath(t.Context(), from, to)
	t.Logf("pedestrian trace %+v", path)
	bridgeMust(t, err)
	evidence, err := path.CheckWays(t.Context(), site.Load, store)
	bridgeMust(t, err)
	t.Logf("published ways %+v", evidence)
	if path.RequestedFrom != from || path.RequestedTo != to || !slices.Equal(joined(path.Edges), points) {
		t.Fatal("trace differs from request or route")
	}
	want := planner.PedestrianWay{WayID: wadFootway, Checked: true, PlainSurfaceTag: "paving_stones"}
	if len(evidence) != len(path.Edges) {
		t.Fatal("missing edge evidence")
	}
	for j, w := range evidence {
		if w != want || path.Edges[j].WayID != wadFootway {
			t.Errorf("unexpected footway evidence %+v", w)
		}
	}
	if !(gap > 0 && gap < 1.4) {
		t.Errorf("unexpected target gap %.8f m", gap)
	}
	// Fixture bounds allow polyline6 rounding at the junction and along the target segment.
	if !bridgeVertex(start, mapped[0]) || metresFrom(at, mapped[5:7]) > 0.15 {
		t.Error("route ends off mapped footway")
	}
	return path, evidence
}
