//go:build postgis

package accessstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Store uses public-qualified tables on its own connections. Give it a new
// database and publish through 0012, including its sparse selection and seal.
func warnedTraceDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	raw := os.Getenv("TURFGPS_TEST_DATABASE_URL")
	if raw == "" {
		t.Fatal("requires a local PostGIS scratch database")
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil || (cfg.ConnConfig.Host != "localhost" && cfg.ConnConfig.Host != "127.0.0.1" && cfg.ConnConfig.Host != "::1") {
		t.Fatal("requires loopback database")
	}
	cfg.ConnConfig.Fallbacks = nil
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	db := fmt.Sprintf("warned_trace_%d", admin.PgConn().PID())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+db+" TEMPLATE template0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+db); err != nil {
			t.Error(err)
		}
	})
	cfg.ConnConfig.Database = db
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "migrations", "[0-9]*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("finding migrations: %v", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, ".down.sql") || strings.HasSuffix(file, ".verify.sql") {
			continue
		}
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	return pool
}

func TestWarnedTracePostGIS(t *testing.T) {
	ctx := t.Context()
	pool := warnedTraceDatabase(t)
	_, err := pool.Exec(ctx, `
CREATE TEMP TABLE run_node(id bigint PRIMARY KEY, lon double precision, lat double precision) ON COMMIT DROP;
CREATE TEMP TABLE run_road(id bigint PRIMARY KEY, nodes bigint[]) ON COMMIT DROP;
INSERT INTO run_node VALUES (1,0,0),(2,1,0),(3,2,0),(4,3,0),(5,4,0),(6,5,0),(7,6,0),(8,4,1);
-- Only direct neighbours of 7 survive. Missing node 999 makes 6 unknown.
INSERT INTO run_road VALUES (7,'{1,2,3}'),(8,'{3,4}'),(9,'{3,5,8,3}'),
                            (10,'{3,6}'),(11,'{6,999}'),(12,'{4,7}');
INSERT INTO public.access_way(way_id,nodes,access,geom)
VALUES (7,'{1,2,3}','private','SRID=4326;LINESTRING(0 0,1 0,2 0)');
INSERT INTO public.access_area(osm_type,osm_id,access,geom)
VALUES ('w',41,'private',ST_Multi(ST_MakeEnvelope(-.5,-.5,.5,.5,4326)));
INSERT INTO public.access_barrier(node_id,barrier,access,geom) VALUES
 (2,'gate','private','SRID=4326;POINT(1 0)'),(3,'gate','yes','SRID=4326;POINT(2 0)');
INSERT INTO public.access_barrier_way VALUES (7,2),(7,3),(8,3),(9,3),(10,3);
INSERT INTO public.osm_extract_load
 (extract_sha256,way_features,way_rows,barrier_features,barrier_rows,barrier_way_rows,
  way_exit_rows,area_features,area_rows,current,classification_revision,site_member_rows)
VALUES (repeat('a',64),1,1,2,2,5,0,1,1,true,'RD-088',0);
SELECT public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;`)
	if err != nil {
		t.Fatal(err)
	}
	// Distinguish invalid source evidence from a missing way. The repeated
	// node lies beyond the uniquely placed first segment of way 9.
	var ready bool
	err = pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM public.area_run_part WHERE way_id=9)=3
   AND EXISTS (SELECT FROM public.area_run_part p JOIN public.area_run_unknown u
               ON u.load_id=p.load_id AND u.node_id=p.b WHERE p.way_id=10)
   AND NOT EXISTS (SELECT FROM public.area_run_part WHERE way_id=12)`).Scan(&ready)
	if err != nil || !ready {
		t.Fatalf("unexpected sparse publication: ready=%v, err=%v", ready, err)
	}
	store, err := New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	load, err := store.CurrentLoad(ctx)
	if err != nil {
		t.Fatal(err)
	}
	edge := func(id int64, xs ...float64) planner.Edge {
		e := traceEdge(xs...)
		e.WayID = id
		return e
	}
	drives := [][]planner.Edge{
		{traceEdge(.25, 1, 2), edge(8, 2, 2.75)},
		{traceEdge(.25, 1)},
		{traceEdge(1, 2), edge(8, 2, 2.75)},
	}
	a := planner.SourceSpan{WayID: 7, Segment: 0, A: 1, B: 2, From: .25, To: .5, GateB: true}
	b := planner.SourceSpan{WayID: 7, Segment: 0, A: 1, B: 2, From: .5, To: 1, GateB: true}
	c := planner.SourceSpan{WayID: 7, Segment: 1, A: 2, B: 3, From: 0, To: 1, GateA: true}
	d := planner.SourceSpan{WayID: 8, Segment: 0, A: 3, B: 4, From: 0, To: .75}
	check := func(drives [][]planner.Edge, want [][]planner.SourceSpan) {
		t.Helper()
		got, err := store.WarnedTrace(ctx, load, drives)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, %v, want %+v", got, err, want)
		}
	}
	check(drives, [][]planner.SourceSpan{{a, b, c, d}, {a, b}, {c, d}})
	for _, span := range []*planner.SourceSpan{&a, &b, &c, &d} {
		span.From, span.To = span.To, span.From
	}
	check([][]planner.Edge{
		{edge(8, 2.75, 2), traceEdge(2, 1, .25)},
		{edge(8, 2.75, 2), traceEdge(2, 1)},
		{traceEdge(1, .25)},
	}, [][]planner.SourceSpan{{d, c, b, a}, {d, c}, {b, a}})

	refuse := func(name string, candidate planner.AccessLoad, paths [][]planner.Edge) {
		t.Helper()
		got, err := store.WarnedTrace(ctx, candidate, paths)
		if got != nil || !errors.Is(err, planner.ErrNoLeastRun) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
	for _, tc := range []struct {
		name string
		road planner.Edge
	}{
		{"repeated node", edge(9, 2, 4)},
		{"unknown endpoint", edge(10, 2, 5)},
		{"outside sparse graph", edge(12, 3, 6)},
	} {
		path := []planner.Edge{tc.road}
		refuse(tc.name, load, [][]planner.Edge{path, path, path})
	}
	stale := load
	stale.ID++
	refuse("stale load", stale, drives)
	stale = load
	stale.SHA256 = strings.Repeat("b", 64)
	refuse("wrong digest", stale, drives)
	// A count-preserving edit revokes the publication even with the same load.
	if _, err := pool.Exec(ctx, "UPDATE public.area_run_part SET metres=metres WHERE way_id=8"); err != nil {
		t.Fatal(err)
	}
	refuse("revoked publication", load, drives)
}
