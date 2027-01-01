//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"fmt"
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
	basargatanWay = 158620067
	basarDigest   = "5de875e4739bde9a90528e7fb2f68a019a083a143e876358e7800fdd86c3fb97"
)

type basarExtract struct{ bridgeExtract }

func (b basarExtract) Way(w osmpbf.Way) error {
	if w.Tags["highway"] != "" {
		b.ways[w.ID] = w
	}
	return nil
}

// The junction identifies a request, never a stop permission.
func basarSite(t *testing.T) planner.GroundSite {
	t.Helper()
	site := planner.GroundSite{ZoneID: 372, Target: planner.Point{Latitude: 57.702533, Longitude: 11.969041},
		Stop: planner.StoppingPosition{DrivingWayID: 4265188, At: planner.Point{Latitude: 57.7026059, Longitude: 11.9675016}}}
	checkBasarHistory(t, site)
	data, err := os.ReadFile("testdata/goteborg-inom-vallgraven.osm.pbf")
	bridgeMust(t, err)
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != basarDigest {
		t.Fatalf("BasarZone extract %s", got)
	}
	b := basarExtract{bridgeExtract{make(map[int64]planner.Point), make(map[int64]osmpbf.Way)}}
	bridgeMust(t, osmpbf.Read(bytes.NewReader(data), b))
	road := b.ways[site.Stop.DrivingWayID]
	if road.Tags["name"] != "Kungstorget" || road.Tags["highway"] != "residential" ||
		road.Tags["oneway"] != "yes" || road.Tags["maxspeed"] != "50" ||
		!slices.Contains(road.Nodes, 265785599) || b.points[265785599] != site.Stop.At {
		t.Fatalf("Kungstorget %v %+v", b.points[265785599], road)
	}
	near := b.ways[basargatanWay]
	if near.Tags["name"] != "Basargatan" || near.Tags["maxspeed"] != "" || !slices.Contains(near.Nodes, 124097723) ||
		b.points[124097723] != (planner.Point{Latitude: 57.7026818, Longitude: 11.9687947}) {
		t.Fatalf("Basargatan %v %+v", b.points[124097723], near)
	}
	best := math.Inf(1)
	for _, w := range b.ways {
		var shape []planner.Point
		for _, id := range w.Nodes {
			p, ok := b.points[id]
			if !ok {
				t.Fatalf("missing node %d on %d", id, w.ID)
			}
			shape = append(shape, p)
		}
		best = math.Min(best, metresFrom(site.Target, shape))
	}
	gap := metresFrom(site.Target, []planner.Point{b.points[124097723]})
	if math.Abs(best-gap) > 0.001 || math.Abs(gap-22.14) > 0.05 {
		t.Fatalf("nearest highway %.3f m, Basargatan %.3f m", best, gap)
	}
	t.Logf("BasarZone #%d %v nearest mapped highway %.2f m (local projection only)", site.ZoneID, site.Target, best)
	return site
}

// Valhalla 3.9.1, CI job 164743468529. Only the expected geometry is
// reversed. Both directions are requested independently at the original sites.
func basarVertices() []planner.Point {
	return []planner.Point{
		{Latitude: 57.702606, Longitude: 11.967502},
		{Latitude: 57.702597, Longitude: 11.967647},
		{Latitude: 57.702567, Longitude: 11.967921},
		{Latitude: 57.702559, Longitude: 11.968204},
		{Latitude: 57.702575, Longitude: 11.968414},
		{Latitude: 57.702602, Longitude: 11.968542},
		{Latitude: 57.702625, Longitude: 11.968614},
		{Latitude: 57.702682, Longitude: 11.968795},
	}
}

func TestBasarZoneFixture(t *testing.T) {
	site := basarSite(t)
	// Offline replay of the recorded vertices with no approach records.
	site.Load = planner.AccessLoad{ID: 1, SHA256: basarDigest}
	checkBasarGap(t, site, planner.Edge{WayID: basargatanWay, Shape: basarVertices()})
}

// Both dated dumps must identify the same target despite changes in scoring.
func checkBasarHistory(t *testing.T, site planner.GroundSite) {
	t.Helper()
	for _, date := range []string{"2025-01-04", "2026-08-03"} {
		raw, err := os.ReadFile("../syncstore/testdata/basarzone-" + date + ".json")
		bridgeMust(t, err)
		rows, err := zonesync.ParseAllZones([]byte("[" + string(raw) + "]"))
		bridgeMust(t, err)
		if len(rows) != 1 || rows[0].ID != site.ZoneID || rows[0].Name != "BasarZone" ||
			rows[0].Latitude != site.Target.Latitude || rows[0].Longitude != site.Target.Longitude {
			t.Fatalf("%s does not match site: %+v", date, rows)
		}
	}
}

func TestBasarZonePairedWalk(t *testing.T) {
	site := basarSite(t)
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

	// A pedestrian request at a junction does not establish a stopping feature.
	p, err := planner.New(c, heldCopy{}, store, tiles, planner.EndsWithin(testEndTolerance))
	bridgeMust(t, err)
	offer, err := p.SelectStopOffer(ctx, site.Target, site.Stop)
	bridgeMust(t, err)
	if offer != planner.OfferWithheld || offer.Accept() == nil {
		t.Errorf("unverified junction offered: %v", offer)
	}

	out, back := basarVertices(), basarVertices()
	slices.Reverse(back)
	from, to := site.Stop.At, site.Target
	outbound := planner.PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: []planner.Edge{{WayID: basargatanWay, Shape: out}}}
	returned := planner.PedestrianPath{RequestedFrom: to, RequestedTo: from, Edges: []planner.Edge{{WayID: basargatanWay, Shape: back}}}
	t.Run("outbound", func(t *testing.T) { checkBasarDirection(t, c, pool, outbound, site.Target) })
	t.Run("return", func(t *testing.T) { checkBasarDirection(t, c, pool, returned, site.Target) })

	trip, err := planner.TraceWalk(ctx, c, store, site.Load, from, to)
	bridgeMust(t, err)
	way := planner.PedestrianWay{WayID: basargatanWay, Checked: true, PlainSurfaceTag: "asphalt"}
	if !reflect.DeepEqual(trip, planner.WalkTrace{Outbound: outbound, Return: returned, Ways: []planner.PedestrianWay{way, way}}) {
		t.Fatalf("unexpected Basargatan round trip: %+v", trip)
	}
	checkBasarGap(t, site, trip.Outbound.Edges[0])
}

func checkBasarDirection(t *testing.T, c *Client, pool *pgxpool.Pool, want planner.PedestrianPath, target planner.Point) {
	t.Helper()
	from, to := want.RequestedFrom, want.RequestedTo
	points, _ := bridgeRoute(t, c, from, to)
	if !slices.Equal(points, want.Edges[0].Shape) {
		t.Fatalf("unexpected /route vertices %v", points)
	}
	path, err := c.PedestrianPath(t.Context(), from, to)
	bridgeMust(t, err)
	if !reflect.DeepEqual(path, want) {
		t.Fatalf("unexpected pedestrian trace %+v", path)
	}
	at := points[len(points)-1]
	if from == target {
		at = points[0]
	}
	var gap float64
	err = pool.QueryRow(t.Context(), `SELECT ST_Distance(ST_MakePoint($1,$2)::geography,ST_MakePoint($3,$4)::geography)`,
		at.Longitude, at.Latitude, target.Longitude, target.Latitude).Scan(&gap)
	bridgeMust(t, err)
	t.Logf("requested %v -> %v, way %d, target gap %.2f m", from, to, path.Edges[0].WayID, gap)
	if !(math.Abs(gap-22.15) < 0.005) {
		t.Fatalf("target gap %.6f m, want 22.15 m to the nearest cm", gap)
	}
}

func checkBasarGap(t *testing.T, site planner.GroundSite, edge planner.Edge) {
	t.Helper()
	terrain, err := elevation.NewTerrain(site.Load, nil, nil)
	bridgeMust(t, err)
	var spans []planner.WalkSpan
	for i, p := range edge.Shape[1:] {
		spans = append(spans, planner.WalkSpan{WayID: edge.WayID, From: edge.Shape[i], To: p})
	}
	check := func(start planner.Point, want string) {
		t.Helper()
		site.Stop.At = start
		approaches, err := terrain.MappedApproaches(t.Context(), site)
		bridgeMust(t, err)
		if len(approaches) != 0 {
			t.Fatalf("unexpected approach %+v", approaches)
		}
		result, err := terrain.CheckWalkTerrain(t.Context(), site, spans)
		if err == nil || err.Error() != want || !reflect.DeepEqual(result, planner.WalkTerrain{}) {
			t.Fatalf("expected %q, got %+v %v", want, result, err)
		}
		t.Logf("start %v: %v", site.Stop.At, err)
	}
	check(site.Stop.At, "unidentified or disconnected walking stretch")
	// Isolate the far end using the actual first vertex. Only the terrain
	// query changes. The route, target and absence of stop permission remain.
	check(edge.Shape[0], "walk does not reach target")
}
