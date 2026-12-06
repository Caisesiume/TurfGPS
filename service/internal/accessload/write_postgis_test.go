//go:build postgis

package accessload

// ADR-0009 at the writer (the Owner's second decision on PR #306): an area the
// reader takes whole and PostGIS draws nothing from is skipped with one
// warning, and the load continues and is current.
//
// IT IS BUILT ONLY UNDER THE `postgis` TAG, AND THAT IS NOT A SKIP. CI's
// `migrations` job builds it against its scratch instance; without one named
// it fails rather than skips. It refuses any host but loopback, and loads into
// a database of its own, created from the migrations and dropped after, so
// the tables the job's other tests read are never written.

import (
	"context"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testDatabaseEnv names the scratch instance. It is a test's input and never
// the service's configuration.
const testDatabaseEnv = "TURFGPS_TEST_DATABASE_URL"

// migratedScratch is a database of its own on the scratch instance, with every
// migration applied in order, as CI's job applies them, dropped when the test
// ends.
func migratedScratch(t *testing.T, name string) *pgxpool.Pool {
	t.Helper()

	raw := os.Getenv(testDatabaseEnv)
	if raw == "" {
		t.Fatalf("%s is not set: this file is built only under the postgis tag, for a scratch instance, and it fails rather than skips without one", testDatabaseEnv)
	}

	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		t.Fatalf("%s does not parse: %v", testDatabaseEnv, err)
	}

	switch cfg.ConnConfig.Host {
	case "127.0.0.1", "localhost", "::1":
	default:
		t.Fatalf("%s names host %q, not loopback; this test creates a database and runs only against a throwaway local instance", testDatabaseEnv, cfg.ConnConfig.Host)
	}

	admin, err := pgxpool.New(t.Context(), raw)
	if err != nil {
		t.Fatalf("connecting to the scratch instance: %v", err)
	}
	t.Cleanup(admin.Close)

	exec := func(p *pgxpool.Pool, stmt string) {
		t.Helper()

		if _, err := p.Exec(t.Context(), stmt); err != nil {
			t.Fatalf("%.80s: %v", strings.TrimSpace(stmt), err)
		}
	}

	exec(admin, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
	exec(admin, `CREATE DATABASE `+name+` TEMPLATE template0`)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if _, err := admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`); err != nil {
			t.Errorf("dropping %s: %v", name, err)
		}
	})

	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("%s does not parse as a URL: %v", testDatabaseEnv, err)
	}

	u.Path = "/" + name

	pool, err := pgxpool.New(t.Context(), u.String())
	if err != nil {
		t.Fatalf("connecting to %s: %v", name, err)
	}
	t.Cleanup(pool.Close)

	dir := filepath.Join("..", "..", "..", "migrations")

	files, err := filepath.Glob(filepath.Join(dir, "[0-9]*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations under %s: %v", dir, err)
	}

	slices.Sort(files)

	for _, f := range files {
		if strings.HasSuffix(f, ".verify.sql") || strings.HasSuffix(f, ".down.sql") {
			continue
		}

		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading %s: %v", f, err)
		}

		exec(pool, string(sql))
	}

	return pool
}

// TestAnAreaPostGISDrawsNothingFromIsSkippedWithAWarning: case 33 is the
// square of ringCase with two closed ways carrying access=private and no
// highway key — way 3 round the square, and way 6 out and back along one edge
// through three distinct nodes in a line, which the reader takes whole and
// which encloses nothing. The load is current, with way 3's area drawn and way
// 6's skipped with one warning naming it and the reason, counted as not_drawn,
// and the load record counting the areas drawn; way 6 keeps its own marking
// in access_way. Premise: the reader takes both areas whole, logging nothing,
// so the skip is the writer's.
func TestAnAreaPostGISDrawsNothingFromIsSkippedWithAWarning(t *testing.T) {
	pool := migratedScratch(t, "turfgps_accessload_not_drawn")

	const c = 33

	e := ringCase(c, nil, nil, map[int]map[string]string{3: {"access": "private"}})
	e.nodes = append(e.nodes, osmNode{id: node301(c, 5), lat: e.nodes[0].lat, lon: 11.7005})
	slices.SortFunc(e.nodes, func(a, b osmNode) int { return int(a.id - b.id) })
	e.ways = append(e.ways, osmWay{
		id:    way301(c, 6),
		nodes: []int64{node301(c, 1), node301(c, 5), node301(c, 2), node301(c, 1)},
		tags:  map[string]string{"note": note301, "access": "private"},
	})

	drawn, flat := way301(c, 3), way301(c, 6)

	ex, logged, err := readLogged(e.write(t))
	if err != nil || len(logged) != 0 || ex.AreaFeatures != 2 || len(ex.Areas) != 2 {
		t.Fatalf("the premise does not hold: the reader does not take ways %d and %d whole as areas with nothing logged: %v, %d areas counted, %+v", drawn, flat, err, ex.AreaFeatures, logged)
	}

	h := &recording{}

	rec, err := Load(t.Context(), pool, ex, slog.New(h))
	if err != nil {
		t.Fatalf("the load fails, want it current with way %d skipped as an area PostGIS draws nothing from: %v", flat, err)
	}

	if rec.AreaRows != 1 || rec.AreaFeatures != 1 {
		t.Errorf("the load drew %d areas and counts %d taken, want 1 and 1", rec.AreaRows, rec.AreaFeatures)
	}

	if !maps.Equal(rec.AreasSkipped, map[SkipReason]int64{SkipNotDrawn: 1}) {
		t.Errorf("the load counts the skipped areas as %v, want not_drawn once", rec.AreasSkipped)
	}

	if len(h.records) != 1 {
		t.Fatalf("the load logged %d records, want exactly one warning: %+v", len(h.records), h.records)
	}

	w := h.records[0]
	for key, v := range map[string]any{"osm_type": "way", "osm_id": flat, "reason": string(SkipNotDrawn)} {
		if got, ok := w.attrs[key]; w.level != slog.LevelWarn || !ok || got.Any() != v {
			t.Errorf("the %s warning's %s is %v, want %v", w.level, key, got, v)
		}
	}

	for key, v := range w.attrs {
		if v.Kind() == slog.KindFloat64 || strings.Contains(v.String(), "57.1") || strings.Contains(v.String(), "11.70") {
			t.Errorf("the warning's %s is %v, which carries a coordinate", key, v)
		}
	}

	var (
		areas       []int64
		access      string
		current     bool
		areaFeat    int64
		areaRowsRec int64
	)

	rows, err := pool.Query(t.Context(), `SELECT osm_id FROM public.access_area ORDER BY osm_id`)
	if err != nil {
		t.Fatal(err)
	}

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}

		areas = append(areas, id)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(areas, []int64{drawn}) {
		t.Errorf("access_area holds %v, want way %d alone", areas, drawn)
	}

	if err := pool.QueryRow(t.Context(), `SELECT access FROM public.access_way WHERE way_id = $1`, flat).Scan(&access); err != nil || access != "private" {
		t.Errorf("way %d is in access_way with access=%q (%v), want it kept with its own marking", flat, access, err)
	}

	if err := pool.QueryRow(t.Context(), `SELECT current, area_features, area_rows FROM public.osm_extract_load WHERE id = $1`, rec.ID).Scan(&current, &areaFeat, &areaRowsRec); err != nil ||
		!current || areaFeat != 1 || areaRowsRec != 1 {
		t.Errorf("the load record is current=%v with %d area features and %d area rows (%v), want current with 1 and 1", current, areaFeat, areaRowsRec, err)
	}
}

// TestEachFeatureTheFileDoesNotHoldWholeLoadsCurrent holds #301's AC14 and
// AC15 through the writer (`RD-095`, ADR-0009): each extract loads and its
// record is current, the feature draws no access_area row, it is in
// access_way exactly where its line can be built, with its own values, and
// the load counts one feature passed over per warning, by table and reason.
// Its barrier keeps its row and its pair with the way.
func TestEachFeatureTheFileDoesNotHoldWholeLoadsCurrent(t *testing.T) {
	pool := migratedScratch(t, "turfgps_accessload_not_whole")

	for _, tc := range []struct {
		name         string
		c            int
		e            constructed
		asWay        bool
		areas, ways  map[SkipReason]int64
		wantWarnings int
	}{
		{"AC14: a closed way of nodes A, B, A", 34, withWay(34, markedArea, 1, 2, 1), true, map[SkipReason]int64{SkipDegenerateRing: 1}, map[SkipReason]int64{}, 1},
		{"AC14: a closed way naming a node the file does not hold", 32, withWay(32, markedArea, 1, 2, 9, 4, 1), false, map[SkipReason]int64{SkipMissingNode: 1}, map[SkipReason]int64{SkipMissingNode: 1}, 2},
		{"AC15: a road naming a node the file does not hold", 30, withWay(30, markedRoad, 1, 2, 9), false, map[SkipReason]int64{}, map[SkipReason]int64{SkipMissingNode: 1}, 1},
		{"AC15: a road naming a single node", 31, withWay(31, markedRoad, 2), false, map[SkipReason]int64{}, map[SkipReason]int64{SkipTooFewNodes: 1}, 1},
	} {
		id, barrier := way301(tc.c, 5), node301(tc.c, 2)
		h := &recording{}

		ex, err := ReadFile(tc.e.write(t), slog.New(h))
		if err != nil {
			t.Errorf("%s: the extract is refused, want it read: %v", tc.name, err)

			continue
		}

		rec, err := Load(t.Context(), pool, ex, slog.New(h))
		if err != nil {
			t.Errorf("%s: the load fails, want it current with way %d passed over: %v", tc.name, id, err)

			continue
		}

		if len(h.records) != tc.wantWarnings {
			t.Errorf("%s: the load logged %d records, want %d warnings: %+v", tc.name, len(h.records), tc.wantWarnings, h.records)
		}

		var total int64
		for _, n := range rec.AreasSkipped {
			total += n
		}

		for _, n := range rec.WaysSkipped {
			total += n
		}

		if !maps.Equal(rec.AreasSkipped, tc.areas) || !maps.Equal(rec.WaysSkipped, tc.ways) || total != int64(len(h.records)) {
			t.Errorf("%s: the load counts areas %v and ways %v passed over for %d warnings, want areas %v and ways %v, one per warning",
				tc.name, rec.AreasSkipped, rec.WaysSkipped, len(h.records), tc.areas, tc.ways)
		}

		var current, inArea, asWay, barrierKept, paired bool

		var access *string

		err = pool.QueryRow(t.Context(), `
SELECT (SELECT current FROM public.osm_extract_load WHERE id = $1),
       EXISTS (SELECT 1 FROM public.access_area WHERE osm_type = 'w' AND osm_id = $2),
       EXISTS (SELECT 1 FROM public.access_way WHERE way_id = $2),
       (SELECT access FROM public.access_way WHERE way_id = $2),
       EXISTS (SELECT 1 FROM public.access_barrier WHERE node_id = $3 AND access = 'no' AND marked),
       EXISTS (SELECT 1 FROM public.access_barrier_way WHERE way_id = $2 AND node_id = $3)`,
			rec.ID, id, barrier).Scan(&current, &inArea, &asWay, &access, &barrierKept, &paired)
		if err != nil {
			t.Fatalf("%s: reading the load back: %v", tc.name, err)
		}

		if !current || inArea || asWay != tc.asWay || (tc.asWay && (access == nil || *access != "private")) || !barrierKept || !paired {
			t.Errorf("%s: the load is current=%v; way %d draws an area=%v, is in access_way=%v with access=%v; barrier %d kept=%v, paired=%v; want current, no area, in access_way=%v with access=private where held, the barrier kept and paired",
				tc.name, current, id, inArea, asWay, access, barrier, barrierKept, paired, tc.asWay)
		}
	}
}
