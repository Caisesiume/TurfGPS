//go:build postgis

package accessstore

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Keep the fixture private even when other packages share the scratch server.
type observedScratch struct{ pgx.Tx }

func (s observedScratch) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return s.Tx.Query(ctx, strings.ReplaceAll(sql, "public.access_", "pg_temp.access_"), args...)
}

func TestObservedAreaRun(t *testing.T) {
	ctx := t.Context()
	raw := os.Getenv("TURFGPS_TEST_DATABASE_URL")
	if raw == "" {
		t.Fatal("requires a local PostGIS scratch database")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil || (cfg.Host != "localhost" && cfg.Host != "127.0.0.1" && cfg.Host != "::1") {
		t.Fatal("requires loopback database")
	}
	cfg.Fallbacks = nil
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
 CREATE EXTENSION IF NOT EXISTS postgis;
 CREATE TEMP TABLE access_way(way_id bigint, marked boolean);
 CREATE TEMP TABLE access_area(geom geography(MultiPolygon,4326), marked boolean);
 INSERT INTO access_way VALUES (8,true);
 INSERT INTO access_area VALUES
 ('SRID=4326;MULTIPOLYGON(((-.01 59.999,.02 59.999,.02 60.001,.04 60.001,.04 60.000005,.06 60.000005,.06 60.002,-.01 60.002,-.01 59.999)))',true),
 ('SRID=4326;MULTIPOLYGON(((-.001 .001,.003 .001,.003 -.0001,.007 -.0001,.007 .0000001,.008 .0000001,.008 -.002,-.001 -.002,-.001 .001)))',true),
 ('SRID=4326;MULTIPOLYGON(((.02 -.001,.023 -.001,.023 .001,.02 .001,.02 -.001)))',true),
 ('SRID=4326;MULTIPOLYGON(((.022 -.001,.025 -.001,.025 .001,.022 .001,.022 -.001)))',true),
 ('SRID=4326;MULTIPOLYGON(((.027 0,.028 .001,.026 .001,.027 0)))',true)`)
	if err != nil {
		t.Fatal(err)
	}
	rounded, run := observedFixture(t)
	source := traceEdge(0, .01)
	source.Shape[1].Latitude = .0000004
	marked := traceEdge(.004, .006)
	marked.WayID = 8
	// The same polygon is crossed again only on the geographic arc.
	arc := traceEdge(0, .1)
	arc.Shape[0].Latitude, arc.Shape[1].Latitude = 60, 60
	for _, tc := range []struct {
		name   string
		edges  []planner.Edge
		prefix areaPrefix
		valid  bool
	}{
		{"source misses second lobe", []planner.Edge{source}, run, true},
		{"geographic reentry under one planar hit", []planner.Edge{arc}, run, false},
		{"rounded reentry under one hit", rounded, run, false},
		{"overlap", []planner.Edge{traceEdge(.021, .026)}, run, true},
		{"isolated tangent after exit", []planner.Edge{traceEdge(.021, .029)}, run, false},
		{"simple exit", []planner.Edge{traceEdge(0, .005)}, run, true},
		{"exit at vertex", []planner.Edge{traceEdge(0, .003, .005)}, run, true},
		{"collapsed suffix", []planner.Edge{traceEdge(0, .003)}, run, false},
		{"later segment reentry", []planner.Edge{traceEdge(0, .005, .01)}, run, false},
		{"return to boundary", []planner.Edge{traceEdge(0, .005, .003)}, run, false},
		{"shared exit", []planner.Edge{traceEdge(0, .003), traceEdge(.003, .005)}, areaPrefix{ways: []int64{7}}, true},
		{"wrong exit edge", []planner.Edge{traceEdge(0, .003), traceEdge(.003, .005)}, run, false},
		{"marked way", []planner.Edge{marked, traceEdge(.006, .0065)}, areaPrefix{ways: []int64{8}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyObserved(ctx, observedScratch{tx}, tc.edges, tc.prefix)
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, planner.ErrNoLeastRun) {
				t.Fatalf("valid=%v, got %v", tc.valid, err)
			}
		})
	}
}

func observedFixture(t *testing.T) ([]planner.Edge, areaPrefix) {
	t.Helper()
	// The first lobe must cover the origin. Its top sits above both paths.
	g := traceFixture()
	g.ways[7] = g.ways[7][:2]
	for i := range g.ways[7] {
		p := &g.ways[7][i]
		p.end = planner.Point{Longitude: .01, Latitude: .0000004}
	}
	g.ways[7][0].hi = .3
	g.ways[7][1].lo = .3
	rounded := []planner.Edge{traceEdge(0, .01), traceEdge(.01, .02)}
	run, err := g.followRun(rounded, []planner.Crossing{{Kind: "area", OSMType: "w", OSMID: 1}})
	if err != nil || !run.interiorExit {
		t.Fatalf("source prefix: %+v, %v", run, err)
	}
	return rounded, run
}

func TestObservedSourceOnly(t *testing.T) { observedFixture(t) }
