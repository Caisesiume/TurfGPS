//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/Caisesiume/TurfGPS/service/internal/zonesync"
	"github.com/jackc/pgx/v5/pgxpool"
)

const basarDigest = "5de875e4739bde9a90528e7fb2f68a019a083a143e876358e7800fdd86c3fb97"

type basarExtract struct{ bridgeExtract }

func (b basarExtract) Way(w osmpbf.Way) error {
	if w.Tags["highway"] != "" {
		b.ways[w.ID] = w
	}
	return nil
}

// Historical projections in syncstore/historical_replay_test.go, 2025-01-04
// and 2026-08-03. The junction identifies a request, never a stop permission.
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
	near := b.ways[158620067]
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

func TestBasarZoneFixture(t *testing.T) { basarSite(t) }

// Read the two existing historical projections rather than maintaining a
// third copy of the dumps. Only identity and location are shared.
func checkBasarHistory(t *testing.T, site planner.GroundSite) {
	t.Helper()
	src, err := os.ReadFile("../syncstore/historical_replay_test.go")
	bridgeMust(t, err)
	for _, key := range []string{"basar25", "basar26"} {
		m := regexp.MustCompile("(?m)^\\s*" + key + "\\s*=\\s*`([^`]+)`").FindSubmatch(src)
		if len(m) != 2 {
			t.Fatalf("missing historical projection %s", key)
		}
		rows, err := zonesync.ParseAllZones([]byte("[" + string(m[1]) + "]"))
		bridgeMust(t, err)
		if len(rows) != 1 || rows[0].ID != site.ZoneID || rows[0].Name != "BasarZone" || rows[0].Latitude != site.Target.Latitude || rows[0].Longitude != site.Target.Longitude {
			t.Fatalf("%s does not match site: %+v", key, rows)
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

	var paths [2]planner.PedestrianPath
	var ways []planner.PedestrianWay
	var refused error
	var ran [2]bool
	for i, name := range []string{"outbound", "return"} {
		t.Run(name, func(t *testing.T) {
			ran[i] = true
			from, to := site.Stop.At, site.Target
			if i == 1 {
				from, to = to, from
			}
			points, _ := bridgeRoute(t, c, from, to)
			if len(points) < 2 || points[0] == points[len(points)-1] {
				t.Fatalf("collapsed route %v", points)
			}
			at := points[len(points)-1]
			if i == 1 {
				at = points[0]
			}
			var gap float64
			err := pool.QueryRow(t.Context(), `SELECT ST_Distance(ST_MakePoint($1,$2)::geography,ST_MakePoint($3,$4)::geography)`, at.Longitude, at.Latitude, site.Target.Longitude, site.Target.Latitude).Scan(&gap)
			bridgeMust(t, err)
			t.Logf("requested %v -> %v routed %v -> %v target gap %.2f m", from, to, points[0], points[len(points)-1], gap)
			if !(gap > 22) {
				t.Errorf("unexpected BasarZone endpoint %v (%.3f m)", at, gap)
			}
			path, err := c.PedestrianPath(t.Context(), from, to)
			if err != nil {
				var mismatch *traceMismatch
				var engine *engineFailure
				if !errors.Is(err, ErrWaysUnnamed) || !reflect.DeepEqual(path, planner.PedestrianPath{}) {
					t.Fatal(err)
				}
				switch {
				case errors.As(err, &mismatch):
					t.Logf("unmatched trace %v ways %v: %v", mismatch.shape, movingWays(mismatch.edges), err)
				case errors.As(err, &engine) && engine.status == 400 && engine.code == 443:
					t.Logf("edge_walk refused (443): %v", err)
				default:
					t.Fatalf("unexpected way failure: %v", err)
				}
				if refused == nil {
					refused = err
				}
				return
			}
			if path.RequestedFrom != from || path.RequestedTo != to || !sameWalk(points, joined(path.Edges)) {
				t.Fatalf("route changed: %+v", path)
			}
			checked, err := path.CheckWays(t.Context(), site.Load, store)
			bridgeMust(t, err)
			if len(checked) != len(path.Edges) {
				t.Fatalf("way evidence %+v", checked)
			}
			for j, w := range checked {
				if !w.Checked || w.WayID != path.Edges[j].WayID {
					t.Fatalf("missing way evidence %+v", w)
				}
			}
			t.Logf("trace %v ordered ways %+v", joined(path.Edges), checked)
			paths[i] = path
			ways = append(ways, checked...)
			if i == 0 {
				checkBasarGap(t, site, path)
			}
		})
	}
	if !ran[0] || !ran[1] {
		return
	}
	trip, err := planner.TraceWalk(ctx, c, store, site.Load, site.Stop.At, site.Target)
	if refused != nil {
		if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, ErrWaysUnnamed) || !reflect.DeepEqual(trip, planner.WalkTrace{}) || !strings.HasSuffix(err.Error(), refused.Error()) {
			t.Fatalf("partial or unexpected trace %+v: %v", trip, err)
		}
		return
	}
	bridgeMust(t, err)
	if !reflect.DeepEqual(trip, planner.WalkTrace{Outbound: paths[0], Return: paths[1], Ways: ways}) {
		t.Fatalf("paired trace differs: %+v", trip)
	}
}

// TraceWalk checks ways, not approaches. Pass the untouched spans through
// the production terrain validator without a survey or clearance records.
func checkBasarGap(t *testing.T, site planner.GroundSite, path planner.PedestrianPath) {
	t.Helper()
	terrain, err := elevation.NewTerrain(site.Load, nil, nil)
	bridgeMust(t, err)
	approaches, err := terrain.MappedApproaches(t.Context(), site)
	bridgeMust(t, err)
	if len(approaches) != 0 {
		t.Fatalf("unexpected approach %+v", approaches)
	}
	var spans []planner.WalkSpan
	for _, e := range path.Edges {
		for i := 1; i < len(e.Shape); i++ {
			spans = append(spans, planner.WalkSpan{WayID: e.WayID, From: e.Shape[i-1], To: e.Shape[i]})
		}
	}
	result, err := terrain.CheckWalkTerrain(t.Context(), site, spans)
	want := "walk does not reach target"
	if len(spans) == 0 {
		t.Fatal("empty named walk")
	}
	if spans[0].From != site.Stop.At {
		want = "unidentified or disconnected walking stretch"
	}
	if err == nil || err.Error() != want || !reflect.DeepEqual(result, planner.WalkTerrain{}) {
		t.Fatalf("expected %q, got %+v %v", want, result, err)
	}
	t.Logf("no checked approach: %v", err)
}
