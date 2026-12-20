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
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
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

func TestConflictingWayTagsPreserveCurrentLoad(t *testing.T) {
	pool := migratedScratch(t, "turfgps_accessload_duplicate")
	ctx := t.Context()
	load := func(path string) (Record, error) {
		ex, err := ReadFile(path, nil)
		if err != nil {
			return Record{}, err
		}
		return Load(ctx, pool, ex, &SkipMargin{Count: 0, Origin: "test: no skips"}, nil)
	}
	prev, err := load(duplicateAmenity(t, "parking", "parking"))
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range [][2]string{{"parking", "bench"}, {"bench", "parking"}} {
		if _, err := load(duplicateAmenity(t, values[0], values[1])); err == nil || !strings.Contains(err.Error(), "conflicting") {
			t.Errorf("amenity %v: got %v, want conflict before publication", values, err)
		}
		var intact bool
		if err := pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM public.osm_extract_load) = 1
   AND EXISTS (SELECT 1 FROM public.osm_extract_load WHERE id=$1 AND current AND extract_sha256=$2)
   AND EXISTS (SELECT 1 FROM public.access_area WHERE osm_type='w' AND osm_id=$3 AND marked)`,
			prev.ID, prev.SHA256, way301(52, 5)).Scan(&intact); err != nil || !intact {
			t.Fatalf("amenity %v: prior load or marked area changed (%v)", values, err)
		}
	}
}

// #302 AC2 and AC3. Load three closed service ways with no other tags
// beyond those under test. Read the generated markings back from PostGIS.
func TestClosedHighwayRows(t *testing.T) {
	pool := migratedScratch(t, "turfgps_accessload_closed_highways")
	exFile := constructed{
		nodes: []osmNode{
			{id: 1, lat: 57.1, lon: 11.7}, {id: 2, lat: 57.1, lon: 11.701},
			{id: 3, lat: 57.101, lon: 11.701}, {id: 4, lat: 57.101, lon: 11.7},
		},
	}
	ring := []int64{1, 2, 3, 4, 1}
	exFile.ways = []osmWay{
		{1, ring, map[string]string{"highway": "service", "amenity": "parking", "access": "customers"}},
		{2, ring, map[string]string{"highway": "service", "amenity": "parking", "access": "customers", "area": "no"}},
		{3, ring, map[string]string{"highway": "service", "access": "private"}},
	}
	ex, err := ReadFile(exFile.write(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(t.Context(), pool, ex, nil, slog.Default()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		id    int64
		areas int
	}{
		{"AC2 parking", 1, 1},
		{"AC2 parking with area=no", 2, 1},
		{"AC3 private road", 3, 0},
	} {
		var way bool
		var areas, marked int
		err := pool.QueryRow(t.Context(), `
SELECT EXISTS (SELECT 1 FROM public.access_way WHERE way_id = $1 AND marked),
       count(*), count(*) FILTER (WHERE marked)
  FROM public.access_area WHERE osm_type = 'w' AND osm_id = $1`, tc.id).Scan(&way, &areas, &marked)
		if err != nil {
			t.Fatal(err)
		}
		if !way || areas != tc.areas || marked != tc.areas {
			t.Errorf("%s: marked way=%v, areas=%d (%d marked), want a marked way and %d marked areas", tc.name, way, areas, marked, tc.areas)
		}
	}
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

	rec, err := Load(t.Context(), pool, ex, nil, slog.New(h))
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
		areaSkips   int64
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

	if err := pool.QueryRow(t.Context(), `SELECT current, area_features, area_rows, areas_skipped FROM public.osm_extract_load WHERE id = $1`, rec.ID).Scan(&current, &areaFeat, &areaRowsRec, &areaSkips); err != nil ||
		!current || areaFeat != 1 || areaRowsRec != 1 || areaSkips != 1 {
		t.Errorf("the load record is current=%v with %d area features and %d area rows and %d skipped (%v), want current with 1 each", current, areaFeat, areaRowsRec, areaSkips, err)
	}
}

// A trigger that suppresses a drawable row must fail the swap even with
// enough margin to admit another skip (FR-144 AC4, #301 N3b).
func TestLostDrawableAreaRollsBack(t *testing.T) {
	pool := migratedScratch(t, "turfgps_accessload_lost_area")
	ctx := t.Context()

	square := func(c int) *Extract {
		t.Helper()
		ex, err := ReadFile(withWay(c, markedArea, 1, 2, 3, 4, 1).write(t), nil)
		if err != nil || ex.AreaFeatures != 1 {
			t.Fatalf("case %d: want one complete square, got %v, %v", c, ex, err)
		}

		return ex
	}

	prev, err := Load(ctx, pool, square(42), nil, nil)
	if err != nil || prev.AreaRows != 1 {
		t.Fatalf("loading the previous square: %+v, %v", prev, err)
	}

	if _, err := pool.Exec(ctx, `
CREATE FUNCTION suppress_area() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RETURN NULL;
END $$;
CREATE TRIGGER suppress_area BEFORE INSERT ON public.access_area
FOR EACH ROW EXECUTE FUNCTION suppress_area()`); err != nil {
		t.Fatal(err)
	}

	h := &recording{}
	_, err = Load(ctx, pool, square(43), &anyJump, slog.New(h))
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("drawable area w/%d", way301(43, 5))) {
		t.Errorf("suppressed square: got %v, want a loss naming drawable area w/%d", err, way301(43, 5))
	}

	if len(h.records) != 0 {
		t.Errorf("a lost drawable area must not be logged as a skip: %+v", h.records)
	}

	var intact bool
	if err := pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM public.osm_extract_load) = 1
   AND EXISTS (SELECT 1 FROM public.osm_extract_load WHERE id = $1 AND current AND areas_skipped = 0)
   AND (SELECT osm_id FROM public.access_area) = $2
   AND (SELECT way_id FROM public.access_way) = $2`, prev.ID, way301(42, 5)).Scan(&intact); err != nil || !intact {
		t.Errorf("expected only load %d and its original area and way after rollback: %v", prev.ID, err)
	}
}

// anyJump is a skip margin no load exceeds, for a test that loads one extract
// after another into one database and does not test the mass-skip guard.
var anyJump = SkipMargin{Count: math.MaxInt64, Origin: "test: the guard is not under test"}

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

		rec, err := Load(t.Context(), pool, ex, &anyJump, slog.New(h))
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

// TestTheMassSkipGuard holds the Owner's decision on PR #306 (ADR-0009,
// https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7490451704): a
// load whose skip count, areas and ways together, exceeds its predecessor's by
// more than the margin is not made current, nor is any load with a
// predecessor while no margin is set; nothing it read is written, and the
// current load keeps serving. The predecessor is the current load, or, where
// none is, the load most recently made current (FR-145, DECISIONS.md
// § RD-097), so a load made after the current flag is cleared is guarded too,
// and its refusal leaves none current. Only the first load ever, into an empty
// load table, goes current whatever it skipped. Each load records what it
// skipped, so the next can compare.
//
// Case 40's extract skips one way (its way 5 has a single node) and holds
// case 40's barrier; case 41's skips nothing and holds case 41's barrier, so
// which load the tables serve is read from the barrier they hold. Case 41's
// skips are then set to three areas, a count the guard compares and the
// record holds as it would a read's.
func TestTheMassSkipGuard(t *testing.T) {
	pool := migratedScratch(t, "turfgps_accessload_skip_guard")

	first, err := ReadFile(withWay(40, markedRoad, 2).write(t), nil)
	if err != nil || first.SkippedWays[SkipTooFewNodes] != 1 {
		t.Fatalf("the premise does not hold: case 40 is not read with one way skipped: %v, %v", err, first)
	}

	other, err := ReadFile(withWay(41, markedRoad, 1, 2).write(t), nil)
	if err != nil || total(other.Skipped)+total(other.SkippedWays) != 0 {
		t.Fatalf("the premise does not hold: case 41 is not read with nothing skipped: %v, %v", err, other)
	}

	more := *other
	more.Skipped = map[SkipReason]int64{SkipMissingWay: 3}

	// serving is the current load's id and skip counts, and the barrier the
	// tables hold.
	serving := func(t *testing.T) (id, areas, ways, barrier int64) {
		t.Helper()

		if err := pool.QueryRow(t.Context(), `
SELECT l.id, l.areas_skipped, l.ways_skipped, (SELECT b.node_id FROM public.access_barrier b)
  FROM public.osm_extract_load l WHERE l.current`).Scan(&id, &areas, &ways, &barrier); err != nil {
			t.Fatalf("reading the current load: %v", err)
		}

		return id, areas, ways, barrier
	}

	// refusal holds that a load was refused as a jump past predecessor, which
	// is the current load where isCurrent, with margin as given.
	refusal := func(t *testing.T, name string, err error, predecessor, predecessorSkipped, skipped int64, isCurrent bool, margin *SkipMargin) {
		t.Helper()

		var jump *SkipJumpError
		if !errors.As(err, &jump) {
			t.Fatalf("%s: the load gave %v, want it refused by the mass-skip guard", name, err)
		}

		if jump.Predecessor != predecessor || jump.PredecessorSkipped != predecessorSkipped || jump.PredecessorCurrent != isCurrent || jump.Skipped != skipped || jump.Margin != margin {
			t.Errorf("%s: the refusal names predecessor load %d skipping %d (current=%v), this load skipping %d, margin %v; want %d, %d (current=%v), %d, %v",
				name, jump.Predecessor, jump.PredecessorSkipped, jump.PredecessorCurrent, jump.Skipped, jump.Margin, predecessor, predecessorSkipped, isCurrent, skipped, margin)
		}
	}

	// refused holds that a load was refused as a jump past the current load,
	// with margin as given, and that the current load still serves.
	refused := func(t *testing.T, name string, err error, current int64, currentSkipped, skipped int64, margin *SkipMargin) {
		t.Helper()

		refusal(t, name, err, current, currentSkipped, skipped, true, margin)

		if id, _, _, barrier := serving(t); id != current || barrier != node301(40, 2) {
			t.Errorf("%s: load %d is current and the tables hold barrier %d, want load %d still serving with case 40's barrier %d",
				name, id, barrier, current, node301(40, 2))
		}
	}

	rec, err := Load(t.Context(), pool, first, nil, nil)
	if err != nil {
		t.Fatalf("the first load ever, into an empty load table with no margin set, is refused, want it current: %v", err)
	}

	if id, areas, ways, barrier := serving(t); id != rec.ID || areas != 0 || ways != 1 || barrier != node301(40, 2) {
		t.Fatalf("after the first load, load %d is current recording %d areas and %d ways skipped, holding barrier %d; want load %d recording 0 and 1, holding %d",
			id, areas, ways, barrier, rec.ID, node301(40, 2))
	}

	_, err = Load(t.Context(), pool, other, nil, nil)
	refused(t, "a load skipping fewer, with no margin set", err, rec.ID, 1, 0, nil)

	one := &SkipMargin{Count: 1, Origin: "test"}
	_, err = Load(t.Context(), pool, &more, one, nil)
	refused(t, "a load skipping 3 over a current load's 1, margin 1", err, rec.ID, 1, 3, one)

	two := &SkipMargin{Count: 2, Origin: "test"}

	next, err := Load(t.Context(), pool, &more, two, nil)
	if err != nil {
		t.Fatalf("a load skipping 3 over a current load's 1, margin 2, is refused, want it current: %v", err)
	}

	if id, areas, ways, barrier := serving(t); id != next.ID || areas != 3 || ways != 0 || barrier != node301(41, 2) {
		t.Errorf("a load skipping 3 over 1, margin 2: load %d is current recording %d areas and %d ways skipped, holding barrier %d; want load %d recording 3 and 0, holding %d",
			id, areas, ways, barrier, next.ID, node301(41, 2))
	}

	zero := &SkipMargin{Count: 0, Origin: "test"}

	last, err := Load(t.Context(), pool, first, zero, nil)
	if err != nil {
		t.Fatalf("a load skipping 1 over a current load's 3, margin 0, is refused, want it current: %v", err)
	}

	if id, _, _, barrier := serving(t); id != last.ID || barrier != node301(40, 2) {
		t.Errorf("a load skipping fewer, margin 0: load %d is current holding barrier %d, want load %d holding %d", id, barrier, last.ID, node301(40, 2))
	}

	// NO LOAD CURRENT, EARLIER LOADS RECORDED (FR-145, DECISIONS.md § RD-097):
	// the current flag is cleared, as a restore or an operator stopping
	// planning may clear it. The predecessor is then the load most recently
	// made current, last, which skipped 1; next, made current before it,
	// skipped 3, so a guard reading any other row, or none, lets case 41's
	// three areas through with margin 1.
	if _, err := pool.Exec(t.Context(), `UPDATE public.osm_extract_load SET current = false WHERE current`); err != nil {
		t.Fatalf("clearing the current flag: %v", err)
	}

	// noneCurrent holds that a refused load left no load current and the
	// tables as last left them.
	noneCurrent := func(t *testing.T, name string) {
		t.Helper()

		var n, barrier int64
		if err := pool.QueryRow(t.Context(), `
SELECT (SELECT count(*) FROM public.osm_extract_load WHERE current), (SELECT b.node_id FROM public.access_barrier b)`).Scan(&n, &barrier); err != nil {
			t.Fatalf("%s: reading the load table: %v", name, err)
		}

		if n != 0 || barrier != node301(40, 2) {
			t.Errorf("%s: %d load(s) current and the tables hold barrier %d, want none current and case 40's barrier %d untouched", name, n, barrier, node301(40, 2))
		}
	}

	_, err = Load(t.Context(), pool, other, nil, nil)
	refusal(t, "none current, no margin set", err, last.ID, 1, 0, false, nil)
	noneCurrent(t, "none current, no margin set")

	_, err = Load(t.Context(), pool, &more, one, nil)
	refusal(t, "none current, a load skipping 3 over the last current load's 1, margin 1", err, last.ID, 1, 3, false, one)
	noneCurrent(t, "none current, margin 1")

	after, err := Load(t.Context(), pool, &more, two, nil)
	if err != nil {
		t.Fatalf("none current, a load skipping 3 over the last current load's 1, margin 2, exactly the margin, is refused, want it current: %v", err)
	}

	if id, areas, _, barrier := serving(t); id != after.ID || areas != 3 || barrier != node301(41, 2) {
		t.Errorf("none current, margin 2: load %d is current recording %d areas skipped, holding barrier %d; want load %d recording 3, holding %d",
			id, areas, barrier, after.ID, node301(41, 2))
	}

	// Exercise both start orders with the same publications (RD-098 N4).
	// The load skipping 87 publishes first, then the clean load.
	high := *other
	high.Skipped = map[SkipReason]int64{SkipMissingWay: 87}

	older, err := Load(t.Context(), pool, &high, &anyJump, nil)
	if err != nil {
		t.Fatal(err)
	}

	clean, err := Load(t.Context(), pool, other, zero, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, order := range []struct {
		name        string
		startedLast int64
	}{
		{"matching starts, 87 skips after zero", clean.ID},
		{"inverted starts, 87 skips after zero", older.ID},
	} {
		if _, err := pool.Exec(t.Context(), `
UPDATE public.osm_extract_load SET current = false,
       loaded_at = CASE WHEN id = $1 THEN timestamptz '2099-01-02' ELSE timestamptz '2099-01-01' END
 WHERE id IN ($2, $3)`, order.startedLast, clean.ID, older.ID); err != nil {
			t.Fatal(err)
		}

		_, err = Load(t.Context(), pool, &high, zero, nil)
		refusal(t, order.name, err, clean.ID, 0, 87, false, zero)
	}

	var unchanged bool
	if err := pool.QueryRow(t.Context(), `
SELECT NOT bool_or(current) AND max(id) = $1 FROM public.osm_extract_load`, clean.ID).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("refusal must leave no current row and load %d last: %v", clean.ID, err)
	}

	// A current row outranks a greater identity. With no margin the
	// refusal must identify the selected row even if it allows more skips.
	if _, err := pool.Exec(t.Context(), `UPDATE public.osm_extract_load SET current = true WHERE id = $1`, older.ID); err != nil {
		t.Fatal(err)
	}

	_, err = Load(t.Context(), pool, &high, nil, nil)
	refusal(t, "current before highest identity", err, older.ID, 87, 87, true, nil)
}
