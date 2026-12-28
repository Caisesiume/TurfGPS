// Package accessstore is the PostGIS implementation of the planner's
// AccessMarkings port (#255): it reads which extract the access-marking tables
// were loaded from, and which markings a car leg's edges cross, from the
// tables of `Architecture.md § The access-marking tables`
// (`migrations/0003_access_markings.sql`), and measures the run at a location
// the user entered against the least that joins it to an unmarked way (#248,
// `run.go`, on `migrations/0004_access_run.sql`).
//
// It reads and never writes. The tables are written by the loader,
// `internal/accessload`, which nothing on the request path imports, for the
// reason `internal/zonestore` and `internal/syncstore` are two packages.
//
// THE CHECK IS ONE STATEMENT, AND IT LIVES IN THE MIGRATION. Crossings calls
// `access_crossings`, the SQL function that is step 3 of `§ The route check`,
// so the statement EXPLAINed by the migration's verify file is the one served.
// Nothing here says what is marked: that is `access_feature_marked`, the
// tables' generated column, and this package reads the column.
//
// IT FAILS CLOSED, at every step it can fail:
//
//   - With no barrier tolerance configured, Crossings checks nothing and
//     returns an error, so no car leg is served (`Architecture.md § What is
//     not decided`; `config.LoadAccessMarkings`).
//   - A row of kind `unchecked` — an input the statement could not check whole
//     — is an error, never a pass.
//   - CurrentLoad requires a current, compatible load, a way or barrier,
//     and an exact count for every table. A missing row could otherwise
//     turn a marked crossing into a clear one.
//   - Any error from the database, a table absent included, is returned as
//     one; the planner refuses the leg or the journey on it.
//
// # Concurrent reloads
//
// Both Plan and PlanLeg call CurrentLoad before the route checks and again
// before returning a leg. Each call issues one standalone SELECT through
// the pool, so the final read gets a fresh [Read Committed] snapshot.
//
// PostgreSQL 17 (CI) warns that [TRUNCATE] is transactional but not MVCC-safe.
// A check with an older snapshot that had not yet locked the feature tables
// can see them empty after a reload commits ([MVCC caveats]). Even if
// access_crossings is not inlined and reports a clear route in that window,
// the commit necessarily precedes the final read. The loader replaces the
// features, retires the old load and inserts a fresh one in [one transaction].
// It keeps the old rows in osm_extract_load, whose [identity primary key]
// prevents ID reuse. The planner therefore sees a different ID even after
// a same-file reload or A to B to A, or the read fails. Either refuses the
// result. A rollback restores the old tables.
//
// This argument covers loader publications. The counts also catch persistent
// row loss or additions. They cannot detect equal-count edits or damage
// repaired between reads.
//
// [Read Committed]: https://www.postgresql.org/docs/17/transaction-iso.html#XACT-READ-COMMITTED
// [TRUNCATE]: https://www.postgresql.org/docs/17/sql-truncate.html
// [MVCC caveats]: https://www.postgresql.org/docs/17/mvcc-caveats.html
// [one transaction]: https://www.postgresql.org/docs/17/tutorial-transactions.html
// [identity primary key]: https://www.postgresql.org/docs/17/ddl-identity-columns.html
package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// ErrNoTolerance is what Crossings returns while no barrier tolerance is
// configured: no leg is checked, so none is served.
var ErrNoTolerance = errors.New("no barrier tolerance is configured, so no car leg is checked (TURFGPS_ACCESS_BARRIER_TOLERANCE_METRES)")

// ErrNoCurrentLoad is what CurrentLoad returns where no load of the tables
// is current.
var ErrNoCurrentLoad = errors.New("no load of the access-marking tables is current")

// ErrClassification means the current load needs a guarded reload, even
// when the tiles and tables came from the same extract (#302).
var ErrClassification = errors.New("access markings require a reload with the current classification")

// ErrEmpty is what CurrentLoad returns where a load is current and the
// tables hold no way and no barrier.
var ErrEmpty = errors.New("the access-marking tables hold no feature")

// ErrUnchecked is what Crossings returns where the statement could not check
// the edges it was given whole.
var ErrUnchecked = errors.New("the access-marking check could not read the leg whole")

// Store reads the access-marking tables.
type Store struct {
	pool      *pgxpool.Pool
	tolerance *float64
}

var _ planner.AccessMarkings = (*Store)(nil)

// New returns a Store reading through pool, counting a marked barrier as
// passed within barrierToleranceMetres of a stretch. A nil tolerance is the
// unconfigured constant: the Store then checks no leg.
func New(pool *pgxpool.Pool, barrierToleranceMetres *float64) (*Store, error) {
	if pool == nil {
		return nil, errors.New("no pool on the store")
	}

	var tolerance *float64

	if barrierToleranceMetres != nil {
		v := *barrierToleranceMetres
		tolerance = &v
	}

	return &Store{pool: pool, tolerance: tolerance}, nil
}

// Read the publication ID, classification and PBF digest in the same snapshot.
// Older writers omit the revision or site count. Require a guarded reload
// even for an extract with zero site members (#302, #303).
// Count once per table in the statement that reads the publication (#266).
// Exact counts scan a table or index at both ends of a successful plan.
// Estimates and results cached by load ID can miss an out-of-band DELETE.
// https://www.postgresql.org/docs/17/functions-aggregate.html
const extractQuery = `
WITH held AS MATERIALIZED (
    SELECT (SELECT count(*) FROM public.access_way) AS ways,
           (SELECT count(*) FROM public.access_barrier) AS barriers,
           (SELECT count(*) FROM public.access_barrier_way) AS pairs,
           (SELECT count(*) FROM public.access_way_exit) AS exits,
           (SELECT count(*) FROM public.access_area) AS areas,
           (SELECT count(*) FROM public.access_site_member) AS members
)
SELECT l.id, l.extract_sha256, COALESCE(l.classification_revision = 'RD-088', false) AND l.site_member_rows IS NOT NULL,
       ways > 0 OR barriers > 0,
       concat_ws(', ',
           CASE WHEN ways <> l.way_rows THEN 'access_way' END,
           CASE WHEN barriers <> l.barrier_rows THEN 'access_barrier' END,
           CASE WHEN pairs <> l.barrier_way_rows THEN 'access_barrier_way' END,
           CASE WHEN exits <> l.way_exit_rows THEN 'access_way_exit' END,
           CASE WHEN areas IS DISTINCT FROM l.area_rows THEN 'access_area' END,
           CASE WHEN members IS DISTINCT FROM l.site_member_rows THEN 'access_site_member' END)
  FROM public.osm_extract_load l CROSS JOIN held
 WHERE l.current`

// CurrentLoad returns the publication ID and digest of a usable load.
func (s *Store) CurrentLoad(ctx context.Context) (planner.AccessLoad, error) {
	var (
		load             planner.AccessLoad
		classified, held bool
		mismatches       string
	)

	err := s.pool.QueryRow(ctx, extractQuery).Scan(&load.ID, &load.SHA256, &classified, &held, &mismatches)
	if errors.Is(err, pgx.ErrNoRows) {
		return planner.AccessLoad{}, ErrNoCurrentLoad
	}

	if err != nil {
		return planner.AccessLoad{}, fmt.Errorf("reading the current load of the access-marking tables: %w", err)
	}

	if err := loadError(classified, held, mismatches); err != nil {
		return planner.AccessLoad{}, err
	}

	return load, nil
}

func loadError(classified, held bool, mismatches string) error {
	var failures []error
	if !classified {
		failures = append(failures, ErrClassification)
	}
	if !held {
		failures = append(failures, ErrEmpty)
	}
	if mismatches != "" {
		failures = append(failures, fmt.Errorf("%s row count differs from the current access load", mismatches))
	}
	return errors.Join(failures...)
}

// crossingsQuery is step 3 of `§ The route check`, as the migration defines
// it.
const crossingsQuery = `
SELECT edge_index, kind, osm_type, osm_id, longitude, latitude
  FROM public.access_crossings($1::bigint[], $2::integer[], $3::double precision[], $4::double precision[], $5::double precision)`

// Crossings returns every marking the edges cross.
func (s *Store) Crossings(ctx context.Context, edges []planner.Edge) ([]planner.Crossing, error) {
	if s.tolerance == nil {
		return nil, ErrNoTolerance
	}

	ways := make([]int64, len(edges))

	var (
		pointEdges []int32
		lons, lats []float64
	)

	for i, e := range edges {
		ways[i] = e.WayID

		for _, p := range e.Shape {
			// The statement's edges are numbered from 1, in order.
			pointEdges = append(pointEdges, int32(i+1))
			lons = append(lons, p.Longitude)
			lats = append(lats, p.Latitude)
		}
	}

	rows, err := s.pool.Query(ctx, crossingsQuery, ways, pointEdges, lons, lats, *s.tolerance)
	if err != nil {
		return nil, fmt.Errorf("checking the leg against the access markings: %w", err)
	}
	defer rows.Close()

	var out []planner.Crossing

	for rows.Next() {
		var (
			edge     int32
			kind     string
			osmType  *string
			osmID    *int64
			lon, lat *float64
		)

		if err := rows.Scan(&edge, &kind, &osmType, &osmID, &lon, &lat); err != nil {
			return nil, fmt.Errorf("reading a crossing: %w", err)
		}

		if kind == "unchecked" {
			return nil, ErrUnchecked
		}

		if osmType == nil || osmID == nil || edge < 1 || int(edge) > len(edges) {
			return nil, fmt.Errorf("%w: a %s crossing names no feature or no edge", ErrUnchecked, kind)
		}

		c := planner.Crossing{Edge: int(edge) - 1, Kind: kind, OSMType: *osmType, OSMID: *osmID}
		if lon != nil && lat != nil {
			c.At = planner.Point{Latitude: *lat, Longitude: *lon}
		}

		out = append(out, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("checking the leg against the access markings: %w", err)
	}

	return out, nil
}

// Simplification at zero removes only redundant collinear vertices.
// Compare the remaining segments in order. All bends must match;
// the outer points may slide only along their own directed segment.
// ST_SharedPaths returns travel in the same direction in its first
// component. A point contact, reversal or disjoint segment cannot match.
const samePathQuery = `
WITH paths AS (
    SELECT side, ST_Simplify(ST_MakeLine(ST_SetSRID(ST_MakePoint(lon,lat),4326) ORDER BY seq), 0) AS path
      FROM unnest($1::integer[], $2::double precision[], $3::double precision[])
           WITH ORDINALITY AS p(side, lon, lat, seq)
     GROUP BY side
)
SELECT ST_NPoints(a.path) = ST_NPoints(b.path)
   AND NOT EXISTS (
       SELECT 1
         FROM ST_DumpSegments(a.path) x
         JOIN ST_DumpSegments(b.path) y ON y.path = x.path
        WHERE (x.path[1] > 1 AND NOT ST_OrderingEquals(ST_StartPoint(x.geom), ST_StartPoint(y.geom)))
           OR ST_IsEmpty(ST_GeometryN(ST_SharedPaths(x.geom, y.geom), 1)) IS DISTINCT FROM false
   )
  FROM paths a CROSS JOIN paths b
 WHERE a.side = 0 AND b.side = 1`

var _ planner.PathComparison = (*Store)(nil)

// SamePath compares two directed traversals of a single OSM way (#68).
func (s *Store) SamePath(ctx context.Context, a, b []planner.Point) (bool, error) {
	var sides []int32
	var lons, lats []float64
	for side, path := range [][]planner.Point{a, b} {
		for _, pt := range path {
			sides = append(sides, int32(side))
			lons = append(lons, pt.Longitude)
			lats = append(lats, pt.Latitude)
		}
	}
	var same bool
	if err := s.pool.QueryRow(ctx, samePathQuery, sides, lons, lats).Scan(&same); err != nil {
		return false, fmt.Errorf("comparing directed way traversals: %w", err)
	}
	return same, nil
}
