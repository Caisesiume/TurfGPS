package accessload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Record is what one load wrote.
type Record struct {
	StoppingWays, PedestrianWays               int64
	ID                                         int64
	SHA256                                     string
	WayRows, BarrierRows, AreaRows             int64
	SiteMemberRows                             int64
	BarrierWayRows, WayExitRows                int64
	WayFeatures, BarrierFeatures, AreaFeatures int64

	// AreasSkipped counts, by reason, the areas the load skipped: those the
	// reader could not take whole and those PostGIS drew nothing from
	// (SkipNotDrawn). WaysSkipped counts the ways whose geometry could not be
	// built. Each was logged once as a warning (ADR-0009). The load record
	// holds the total of each, so the next load's guard can compare.
	AreasSkipped, WaysSkipped map[SkipReason]int64
	// SiteMembersSkipped excludes features already counted as ways or areas.
	SiteMembersSkipped map[SkipReason]int64
}

// SkipMargin is the mass-skip guard's margin (the Owner's decision on PR #306,
// https://github.com/Caisesiume/TurfGPS/pull/306#issuecomment-7490451704): the
// most features a load may skip beyond its predecessor's count and still go
// current. It is configured, with its origin, and has no default
// (config.LoadAccessSkipMargin); a smaller margin is the stricter.
type SkipMargin struct {
	Count  int64
	Origin string
}

// SkipJumpError is a load the guard kept from going current: it skipped more
// features than its predecessor by more than the margin, or there is no margin
// to compare by. Nothing is written: a current load stays current, and where
// none was, none is.
type SkipJumpError struct {
	// Skipped counts all skipped features, including site members.
	Skipped int64

	// Predecessor is the id of the load compared with, and PredecessorSkipped
	// the features it skipped: the current load, or, where none is, the load
	// most recently made current (FR-145, DECISIONS.md § RD-097).
	Predecessor, PredecessorSkipped int64

	// PredecessorCurrent is whether the predecessor is the current load.
	PredecessorCurrent bool

	// Margin is the margin compared by, nil where none is set.
	Margin *SkipMargin
}

func (e *SkipJumpError) Error() string {
	predecessor := fmt.Sprintf("current load %d", e.Predecessor)
	outcome := fmt.Sprintf("load %d stays current", e.Predecessor)

	if !e.PredecessorCurrent {
		predecessor = fmt.Sprintf("load %d, the load most recently made current", e.Predecessor)
		outcome = "no load is current"
	}

	if e.Margin == nil {
		return fmt.Sprintf("the load skipped %d features against the %d skipped by %s, and no skip margin is set to compare them by, so the load is not made current and %s (ADR-0009)",
			e.Skipped, e.PredecessorSkipped, predecessor, outcome)
	}

	return fmt.Sprintf("the load skipped %d features, %d more than the %d of %s, which is over the skip margin of %d (origin: %s), so the load is not made current and %s (ADR-0009)",
		e.Skipped, e.Skipped-e.PredecessorSkipped, e.PredecessorSkipped, predecessor, e.Margin.Count, e.Margin.Origin, outcome)
}

// keyColumns are the twelve access keys' columns, in Keys' order.
const keyColumns = `motorcar, motor_vehicle, vehicle, access,
	motorcar_forward, motor_vehicle_forward, vehicle_forward, access_forward,
	motorcar_backward, motor_vehicle_backward, vehicle_backward, access_backward`

// The staging tables, session-private and dropped at commit. They hold what
// the reader supplied. The access geometry is built, and the
// marking computed, as the rows enter the feature tables.
var staging = []string{
	`CREATE TEMP TABLE access_load_way (
		way_id bigint NOT NULL, ` + typedKeys() + `,
		nodes bigint[] NOT NULL, lons double precision[] NOT NULL, lats double precision[] NOT NULL
	) ON COMMIT DROP`,
	`CREATE TEMP TABLE access_load_barrier (
		node_id bigint NOT NULL, barrier text, ` + typedKeys() + `,
		lon double precision NOT NULL, lat double precision NOT NULL
	) ON COMMIT DROP`,
	`CREATE TEMP TABLE access_load_barrier_way (way_id bigint NOT NULL, node_id bigint NOT NULL) ON COMMIT DROP`,
	`CREATE TEMP TABLE access_load_junction (way_id bigint NOT NULL, node_id bigint NOT NULL) ON COMMIT DROP`,
	`CREATE TEMP TABLE access_load_area (
		osm_type char(1) NOT NULL, osm_id bigint NOT NULL,
		parking_restricted boolean NOT NULL, parking_wkt text NOT NULL, ` + typedKeys() + `
	) ON COMMIT DROP`,
	`CREATE TEMP TABLE access_load_area_line (
		osm_type char(1) NOT NULL, osm_id bigint NOT NULL, way_id bigint NOT NULL,
		lons double precision[] NOT NULL, lats double precision[] NOT NULL
	) ON COMMIT DROP`,
}

// typedKeys declares each key's column as text.
func typedKeys() string {
	out := ""

	for _, k := range Keys {
		if out != "" {
			out += ", "
		}

		out += column(k) + " text"
	}

	return out
}

// column is the column a key is stored in: its name with the colon of a
// directional form as an underscore.
func column(key string) string {
	b := []byte(key)
	for i := range b {
		if b[i] == ':' {
			b[i] = '_'
		}
	}

	return string(b)
}

// The swap: the feature tables replaced in the transaction that records the
// load as current. The axis order is named: ST_MakePoint takes longitude, then
// latitude.
const (
	truncateFeatures = `TRUNCATE public.access_site_member, public.access_way_exit, public.access_barrier_way, public.access_area, public.access_barrier, public.access_way, public.stopping_way, public.pedestrian_way,
 public.area_run_part, public.area_run_unknown, public.area_run_publication,
 public.parking_area, public.parking_publication`

	insertWays = `
INSERT INTO public.access_way (way_id, ` + keyColumns + `, geom, nodes)
SELECT s.way_id, ` + keyColumns + `,
       (SELECT ST_MakeLine(ST_SetSRID(ST_MakePoint(p.lon, p.lat), 4326) ORDER BY p.ord)
          FROM unnest(s.lons, s.lats) WITH ORDINALITY AS p(lon, lat, ord))::geography,
       s.nodes
  FROM pg_temp.access_load_way s`

	insertBarriers = `
INSERT INTO public.access_barrier (node_id, barrier, ` + keyColumns + `, geom)
SELECT node_id, barrier, ` + keyColumns + `, ST_SetSRID(ST_MakePoint(lon, lat), 4326)::geography
  FROM pg_temp.access_load_barrier`

	insertBarrierWays = `
INSERT INTO public.access_barrier_way (way_id, node_id)
SELECT way_id, node_id FROM pg_temp.access_load_barrier_way`

	// A node of a marked way where a `highway` way not marked meets it: the
	// meeting way is in the junctions because it is a highway way, and it is
	// not marked where access_way does not hold it or holds it unmarked.
	insertExits = `
INSERT INTO public.access_way_exit (way_id, node_id)
SELECT DISTINCT m.way_id, j.node_id
  FROM public.access_way m
 CROSS JOIN LATERAL unnest(m.nodes) AS n(node_id)
  JOIN pg_temp.access_load_junction j ON j.node_id = n.node_id AND j.way_id <> m.way_id
  LEFT JOIN public.access_way o ON o.way_id = j.way_id
 WHERE m.marked
   AND (o.way_id IS NULL OR NOT o.marked)`

	// An area, drawn from its linework: each way a line, the lines noded
	// together, every face they enclose, and the union of the faces. Every
	// face is taken, so a ring inside another fills rather than cuts a hole:
	// an inner ring's interior is inside the area (access ignores roles,
	// read.go), which can only refuse more legs, never fewer, and a leg
	// reaching a hole crosses the area round it anyway. An area whose
	// linework encloses nothing yields no row, and Load skips it (ADR-0009).
	areaFaces = `ST_Polygonize(ARRAY[(
       SELECT ST_UnaryUnion(ST_Collect(
                  (SELECT ST_MakeLine(ST_SetSRID(ST_MakePoint(p.lon, p.lat), 4326) ORDER BY p.ord)
                     FROM unnest(l.lons, l.lats) WITH ORDINALITY AS p(lon, lat, ord))))
         FROM pg_temp.access_load_area_line l
        WHERE l.osm_type = a.osm_type AND l.osm_id = a.osm_id)])`

	// Keep unsupported parking outlines NULL. The filled access faces cannot prove parking coverage.
	insertAreas = `
INSERT INTO public.access_area (osm_type, osm_id, ` + keyColumns + `, geom, parking_restricted, parking_outline)
SELECT a.osm_type, a.osm_id, ` + keyColumns + `, d.geom::geography, a.parking_restricted,
       CASE WHEN ST_IsValid(p.outline, 0) AND NOT ST_IsEmpty(p.outline) THEN p.outline::geography END
  FROM pg_temp.access_load_area a
 CROSS JOIN LATERAL (
       SELECT ST_GeomFromText(NULLIF(a.parking_wkt, ''), 4326) AS outline
       ) p
 CROSS JOIN LATERAL (
       SELECT ST_Multi(ST_CollectionExtract(ST_Union(f.geom), 3)) AS geom
         FROM ST_Dump(` + areaFaces + `) AS f
       ) d
 WHERE d.geom IS NOT NULL AND NOT ST_IsEmpty(d.geom) AND ST_Area(d.geom) > 0`

	// Only re-polygonize missing keys. Check the faces directly, independent
	// of the insert's union, filters and row count. A missing row with any
	// face is a lost feature, never a not_drawn skip (FR-144 AC4, RD-098,
	// https://github.com/Caisesiume/TurfGPS/issues/301#issuecomment-7877296787, N3b).
	undrawnAreas = `
SELECT a.osm_type, a.osm_id, ST_IsEmpty(` + areaFaces + `)
  FROM pg_temp.access_load_area a
 WHERE NOT EXISTS (SELECT 1 FROM public.access_area t WHERE t.osm_type = a.osm_type AND t.osm_id = a.osm_id)
 ORDER BY 1, 2`

	// The staged lines, indexed by the area they draw, so the area insert
	// finds each area's lines by the index rather than by scanning every line
	// once per area, which grows with the square of the areas (#309). The
	// table is the session's own and dropped at commit: this is no DDL on the
	// schema.
	indexAreaLines = `CREATE INDEX ON pg_temp.access_load_area_line (osm_type, osm_id)`
	analyzeStaged  = `ANALYZE pg_temp.access_load_area, pg_temp.access_load_area_line`

	// The load the guard compares with, the features it skipped and whether it
	// is current: the current load, or, where none is, the load most recently
	// made current (FR-145, DECISIONS.md § RD-097 and § RD-098,
	// https://github.com/Caisesiume/TurfGPS/issues/301#issuecomment-7877296787, N4). TRUNCATE serializes
	// writers through commit, so the identity assigned at insert orders
	// publications. loaded_at dates transaction start, before staging.
	// Refused loads leave no row, so only the first ever has no predecessor.
	predecessorSkips = `
SELECT id, areas_skipped + ways_skipped + site_members_skipped, current
  FROM public.osm_extract_load
 ORDER BY current DESC, id DESC
 LIMIT 1
   FOR UPDATE`

	retireCurrent = `UPDATE public.osm_extract_load SET current = false WHERE current`

	// Publish the classification only in the guarded swap transaction (#302).
	insertRecord = `
INSERT INTO public.osm_extract_load
       (extract_sha256, extract_timestamp, way_features, way_rows, barrier_features, barrier_rows,
        barrier_way_rows, way_exit_rows, area_features, area_rows, areas_skipped, ways_skipped, current, classification_revision, service_tags_revision,
        site_member_rows, site_members_skipped)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, true, 'RD-088', CASE WHEN $13 THEN 2 END, $14, $15)
RETURNING id`
)

// Load replaces the access-marking tables with ex in one transaction and
// records it as the current load, logging to log each area it skips because
// PostGIS draws nothing from its linework; a nil log discards them, and
// Record.AreasSkipped counts them either way. Any failure rolls the whole load
// back.
//
// THE MASS-SKIP GUARD (the Owner's decision on PR #306, ADR-0009, FR-145). The
// load's predecessor is the current load, or, where none is, the load most
// recently made current. Where there is one, this load goes current only if it
// skipped no more features across all three counts than the predecessor did
// plus margin; with margin nil it goes current only where there is none.
// Otherwise it returns a *SkipJumpError and writes nothing: a current load
// stays current, and where none was, none is. Only the first load ever, into
// a load table holding no row, has nothing to compare with and goes current
// whatever it skipped (DECISIONS.md § RD-097).
func Load(ctx context.Context, pool *pgxpool.Pool, ex *Extract, margin *SkipMargin, log *slog.Logger) (Record, error) {
	if ex == nil {
		return Record{}, errors.New("no extract to load")
	}
	return load(ctx, pool, ex, "", margin, log)
}

func load(ctx context.Context, pool *pgxpool.Pool, ex *Extract, path string, margin *SkipMargin, log *slog.Logger) (Record, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Record{}, fmt.Errorf("opening the load's transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	fromFile := ex == nil
	var roads, walks int64
	if fromFile {
		ex, roads, walks, err = stageRoads(ctx, tx, path, log)
		if err != nil {
			return Record{}, fmt.Errorf("staging road geometry, stopping and pedestrian ways: %w", err)
		}
	}

	for _, stmt := range staging {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return Record{}, fmt.Errorf("creating a staging table: %w", err)
		}
	}

	if err := stage(ctx, tx, ex); err != nil {
		return Record{}, err
	}

	for _, stmt := range []string{indexAreaLines, analyzeStaged} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return Record{}, fmt.Errorf("indexing the staged area lines: %w", err)
		}
	}

	rec := Record{
		SHA256: ex.SHA256, WayFeatures: ex.WayFeatures, BarrierFeatures: ex.BarrierFeatures, AreaFeatures: ex.AreaFeatures,
		AreasSkipped: maps.Clone(ex.Skipped), WaysSkipped: maps.Clone(ex.SkippedWays),
		SiteMembersSkipped: maps.Clone(ex.SkippedSiteMembers),
	}

	if rec.AreasSkipped == nil {
		rec.AreasSkipped = map[SkipReason]int64{}
	}

	if _, err := tx.Exec(ctx, truncateFeatures); err != nil {
		return Record{}, fmt.Errorf("emptying the feature tables: %w", err)
	}

	for _, step := range []struct {
		what string
		sql  string
		rows *int64
	}{
		{"the ways", insertWays, &rec.WayRows},
		{"the barriers", insertBarriers, &rec.BarrierRows},
		{"the barriers' ways", insertBarrierWays, &rec.BarrierWayRows},
		{"the ways' exits", insertExits, &rec.WayExitRows},
		{"the areas", insertAreas, &rec.AreaRows},
	} {
		tag, err := tx.Exec(ctx, step.sql)
		if err != nil {
			return Record{}, fmt.Errorf("writing %s: %w", step.what, err)
		}

		*step.rows = tag.RowsAffected()
	}

	// An area read whole that PostGIS drew nothing from is skipped with a
	// warning, as an area the reader could not take whole is (ADR-0009), and
	// leaves the count of areas taken; the record's own CHECK then refuses
	// counts that differ for any other reason, and this says which.
	var undrawn []skipped
	if rec.AreaRows != ex.AreaFeatures {
		undrawn, err = undrawnIn(ctx, tx, ex.Areas)
		if err != nil {
			return Record{}, err
		}

		if err := skipUndrawn(log, ex.Areas, undrawn, rec.AreasSkipped); err != nil {
			return Record{}, err
		}

		rec.AreaFeatures -= int64(len(undrawn))
	}

	rec.SiteMemberRows, err = publishSiteMembers(ctx, tx, ex.SiteMembers, undrawn)
	if err != nil {
		return Record{}, err
	}

	if rec.AreaRows != rec.AreaFeatures {
		return Record{}, fmt.Errorf("a feature was lost on load: %d areas read, %d drawn and %d not drawn", ex.AreaFeatures, rec.AreaRows, ex.AreaFeatures-rec.AreaFeatures)
	}

	if rec.WayRows != ex.WayFeatures || rec.BarrierRows != ex.BarrierFeatures || rec.BarrierWayRows != int64(len(ex.BarrierWays)) {
		return Record{}, fmt.Errorf("a feature was lost on load: %d ways read and %d written, %d barriers read and %d written, %d barrier-way pairs read and %d written",
			ex.WayFeatures, rec.WayRows, ex.BarrierFeatures, rec.BarrierRows, len(ex.BarrierWays), rec.BarrierWayRows)
	}

	areasSkipped, waysSkipped := total(rec.AreasSkipped), total(rec.WaysSkipped)

	siteSkipped := total(rec.SiteMembersSkipped)
	if err := guardSkips(ctx, tx, areasSkipped+waysSkipped+siteSkipped, margin); err != nil {
		return Record{}, err
	}

	if _, err := tx.Exec(ctx, retireCurrent); err != nil {
		return Record{}, fmt.Errorf("retiring the current load: %w", err)
	}

	var timestamp any
	if !ex.Timestamp.IsZero() {
		timestamp = ex.Timestamp
	}

	if err := tx.QueryRow(ctx, insertRecord, ex.SHA256, timestamp, ex.WayFeatures, rec.WayRows, ex.BarrierFeatures,
		rec.BarrierRows, rec.BarrierWayRows, rec.WayExitRows, rec.AreaFeatures, rec.AreaRows, areasSkipped, waysSkipped, roads > 0,
		rec.SiteMemberRows, siteSkipped).Scan(&rec.ID); err != nil {
		return Record{}, fmt.Errorf("recording the load: %w", err)
	}

	if fromFile {
		if _, err := tx.Exec(ctx, `SELECT public.publish_area_runs($1::bigint)`, rec.ID); err != nil {
			return Record{}, fmt.Errorf("publishing area runs: %w", err)
		}
	}

	if roads > 0 {
		tag, err := tx.Exec(ctx, `INSERT INTO public.stopping_way (way_id,load_id,tags,parking_nodes)
			SELECT way_id,$1,tags,parking_nodes FROM pg_temp.staged_stopping_way`, rec.ID)
		if err != nil {
			return Record{}, fmt.Errorf("publishing stopping ways: %w", err)
		}
		rec.StoppingWays = tag.RowsAffected()
		if rec.StoppingWays != roads {
			return Record{}, fmt.Errorf("stopping ways: %d read, %d written", roads, rec.StoppingWays)
		}
	}

	if walks > 0 {
		tag, err := tx.Exec(ctx, `INSERT INTO public.pedestrian_way (way_id,load_id,tags)
			SELECT way_id,$1,tags FROM pg_temp.staged_pedestrian_way`, rec.ID)
		if err != nil {
			return Record{}, fmt.Errorf("publishing pedestrian ways: %w", err)
		}
		rec.PedestrianWays = tag.RowsAffected()
		if rec.PedestrianWays != walks {
			return Record{}, fmt.Errorf("pedestrian ways: %d read, %d written", walks, rec.PedestrianWays)
		}
	}

	// Counts alone cannot detect a lost restriction or a point moved to a
	// different road. The run tables have already been consumed at this point.
	if fromFile {
		var id int64
		err := tx.QueryRow(ctx, `SELECT way_id
			FROM pg_temp.staged_stopping_way s FULL JOIN public.stopping_way p USING (way_id)
			WHERE s.way_id IS NULL OR p.way_id IS NULL OR p.load_id <> $1
			   OR (s.tags, s.parking_nodes) IS DISTINCT FROM (p.tags, p.parking_nodes)
			LIMIT 1`, rec.ID).Scan(&id)
		if err == nil {
			return Record{}, fmt.Errorf("missing or incorrect stopping evidence for way %d", id)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Record{}, fmt.Errorf("checking stopping evidence: %w", err)
		}

		if err := publishParking(ctx, tx, rec, ex.parkingAreas); err != nil {
			return Record{}, fmt.Errorf("publishing parking boundaries: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Record{}, fmt.Errorf("committing the load: %w", err)
	}

	return rec, nil
}

// guardSkips refuses, as a *SkipJumpError, a load that skipped skipped
// features where it has a predecessor and margin is nil, or where skipped
// exceeds the predecessor's count by more than margin. Only a load table
// holding no row leaves a load unguarded.
func guardSkips(ctx context.Context, tx pgx.Tx, skipped int64, margin *SkipMargin) error {
	var (
		predecessor, predecessorSkipped int64
		isCurrent                       bool
	)

	err := tx.QueryRow(ctx, predecessorSkips).Scan(&predecessor, &predecessorSkipped, &isCurrent)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("reading what the predecessor load skipped: %w", err)
	}

	// skipped and predecessorSkipped are counts, never negative, so the
	// difference cannot overflow where their sum with the margin could.
	if margin == nil || skipped-predecessorSkipped > margin.Count {
		return &SkipJumpError{Skipped: skipped, Predecessor: predecessor, PredecessorSkipped: predecessorSkipped, PredecessorCurrent: isCurrent, Margin: margin}
	}

	return nil
}

// total is the sum of counts.
func total(counts map[SkipReason]int64) int64 {
	var n int64
	for _, c := range counts {
		n += c
	}

	return n
}

// undrawnIn returns only proven empty drawings and fails on a lost area.
func undrawnIn(ctx context.Context, tx pgx.Tx, areas []Area) ([]skipped, error) {
	rows, err := tx.Query(ctx, undrawnAreas)
	if err != nil {
		return nil, fmt.Errorf("finding the areas not drawn: %w", err)
	}

	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (skipped, error) {
		var (
			typ   string
			id    int64
			empty bool
		)

		if err := row.Scan(&typ, &id, &empty); err != nil {
			return skipped{}, err
		}

		if len(typ) != 1 {
			return skipped{}, fmt.Errorf("an area not drawn reads as osm_type %q, id %d", typ, id)
		}

		if !empty {
			for _, a := range areas {
				if a.Type == typ[0] && a.ID == id && len(a.siteIDs) > 0 {
					return skipped{}, fmt.Errorf("site %v lost drawable area %s/%d on load", a.siteIDs, typ, id)
				}
			}
			return skipped{}, fmt.Errorf("a feature was lost on load: drawable area %s/%d has no access_area row", typ, id)
		}

		return skipped{typ: typ[0], id: id}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("finding the areas not drawn: %w", err)
	}

	return out, nil
}

// skipUndrawn logs each area PostGIS drew nothing from once, as a warning
// naming it, its type and the reason, and counts them into counts.
func skipUndrawn(log *slog.Logger, areas []Area, undrawn []skipped, counts map[SkipReason]int64) error {
	s := newSkipper(log, areaSkipped)
	kinds := make(map[skipped]string, len(undrawn))
	for _, u := range undrawn {
		kinds[u] = ""
	}

	for _, a := range areas {
		key := skipped{a.Type, a.ID}
		if _, missing := kinds[key]; missing {
			kinds[key] = a.Kind
			s.siteIDs[key] = a.siteIDs
			// undrawnIn has already rejected any lost drawable area.
			// An empty retained ring was counted under its original reason.
			if a.partial {
				s.seen[key] = true
			}
		}
	}

	for _, u := range undrawn {
		if err := s.skip(u.typ, u.id, kinds[u], SkipNotDrawn, 0, "is read whole, and PostGIS draws no area from its linework: it encloses nothing"); err != nil {
			return err
		}
	}

	for reason, n := range s.counts {
		counts[reason] += n
	}

	return nil
}

// stage copies ex into the staging tables.
func stage(ctx context.Context, tx pgx.Tx, ex *Extract) error {
	keyCols := make([]string, len(Keys))
	for i, k := range Keys {
		keyCols[i] = column(k)
	}

	values := func(v Values) []any {
		out := make([]any, len(v))
		for i := range v {
			out[i] = v[i]
		}

		return out
	}

	wayCols := append(append([]string{"way_id"}, keyCols...), "nodes", "lons", "lats")
	ways := make([][]any, len(ex.Ways))

	for i, w := range ex.Ways {
		ways[i] = append(append([]any{w.ID}, values(w.Values)...), w.Nodes, w.Lons, w.Lats)
	}

	barrierCols := append(append([]string{"node_id", "barrier"}, keyCols...), "lon", "lat")
	barriers := make([][]any, len(ex.Barriers))

	for i, b := range ex.Barriers {
		barriers[i] = append(append([]any{b.ID, b.Barrier}, values(b.Values)...), b.Lon, b.Lat)
	}

	areaCols := append([]string{"osm_type", "osm_id", "parking_restricted", "parking_wkt"}, keyCols...)
	areas := make([][]any, len(ex.Areas))

	var lines [][]any

	for i, a := range ex.Areas {
		areas[i] = append([]any{string(a.Type), a.ID, a.parkingRestricted, a.parkingWKT}, values(a.Values)...)

		for _, l := range a.Lines {
			lines = append(lines, []any{string(a.Type), a.ID, l.Way, l.Lons, l.Lats})
		}
	}

	pairs := func(ps []Pair) [][]any {
		out := make([][]any, len(ps))
		for i, p := range ps {
			out[i] = []any{p.Way, p.Node}
		}

		return out
	}

	for _, c := range []struct {
		table string
		cols  []string
		rows  [][]any
	}{
		{"access_load_way", wayCols, ways},
		{"access_load_barrier", barrierCols, barriers},
		{"access_load_barrier_way", []string{"way_id", "node_id"}, pairs(ex.BarrierWays)},
		{"access_load_junction", []string{"way_id", "node_id"}, pairs(ex.Junctions)},
		{"access_load_area", areaCols, areas},
		{"access_load_area_line", []string{"osm_type", "osm_id", "way_id", "lons", "lats"}, lines},
	} {
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"pg_temp", c.table}, c.cols, pgx.CopyFromRows(c.rows))
		if err != nil {
			return fmt.Errorf("staging %s: %w", c.table, err)
		}

		if n != int64(len(c.rows)) {
			return fmt.Errorf("staging %s: %d of %d rows copied", c.table, n, len(c.rows))
		}
	}

	return nil
}
