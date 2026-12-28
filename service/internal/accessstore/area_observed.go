package accessstore

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Clip straight pairs separately: a folded trace can visit the same place
// twice. Merge adjacent linework only after union, never dropping isolated
// points from a mixed collection. A connected subset of a straight segment
// containing its start is a prefix, regardless of GEOS output orientation.
const observedSegments = `
 WITH segments AS (
   SELECT seq, way_id, ST_SetSRID(ST_MakeLine(ST_Point(ax,ay),ST_Point(bx,by)),4326) AS line
   FROM unnest($1::bigint[], $2::float8[], $3::float8[], $4::float8[], $5::float8[])
     WITH ORDINALITY AS s(way_id,ax,ay,bx,by,seq)
 ), clipped AS MATERIALIZED (
   SELECT seq,line, EXISTS (
     SELECT FROM (
       SELECT geom FROM public.access_area
       WHERE marked AND ST_Intersects(geom::geometry,s.line)
       UNION ALL
       SELECT geom FROM public.access_area
       WHERE marked AND ST_Intersects(geom,s.line::geography)
         AND NOT ST_Intersects(geom::geometry,s.line)
     ) a WHERE public.area_run_consistent(s.line,a.geom) IS NOT TRUE
   ) AS inconsistent, CASE WHEN EXISTS (
     SELECT FROM public.access_way w WHERE w.way_id=s.way_id AND w.marked
   ) THEN line ELSE (
     SELECT ST_Union(ST_Intersection(s.line,a.geom::geometry))
     FROM public.access_area a WHERE a.marked AND ST_Intersects(a.geom::geometry,s.line)
   ) END AS hit
   FROM segments s
 )
 SELECT CASE
   WHEN inconsistent THEN 'invalid'
   WHEN hit IS NULL THEN 'clear'
   WHEN ST_Equals(hit,ST_StartPoint(line)) THEN 'touch'
   WHEN ST_Equals(hit,line) THEN 'full'
   WHEN GeometryType(hit) IN ('LINESTRING','MULTILINESTRING')
     AND GeometryType(ST_LineMerge(hit))='LINESTRING'
     AND ST_Intersects(hit,ST_StartPoint(line))
     AND NOT ST_Intersects(hit,ST_EndPoint(line)) THEN 'partial'
   ELSE 'invalid' END
 FROM clipped ORDER BY seq`

// Check the rounded traversal in the source proof's snapshot. Only the
// first clear edge (or the rest of the exit edge) belongs to this proof.
func verifyObserved(ctx context.Context, tx pgx.Tx, edges []planner.Edge, prefix areaPrefix) error {
	n := len(prefix.ways)
	limit := n
	if !prefix.interiorExit {
		limit++
	}
	if n == 0 || limit > len(edges) {
		return planner.ErrNoLeastRun
	}

	var ways []int64
	var ax, ay, bx, by []float64
	var exitStart int
	var prev planner.Point
	for i, e := range edges[:limit] {
		if i == limit-1 {
			exitStart = len(ways)
		}
		if e.WayID <= 0 || i < n && e.WayID != prefix.ways[i] || len(e.Shape) < 2 || i > 0 && prev != e.Shape[0] {
			return planner.ErrNoLeastRun
		}
		start := len(ways)
		for j, p := range e.Shape {
			if !traceCoordinate(p) {
				return planner.ErrNoLeastRun
			}
			if j > 0 && p != prev {
				ways = append(ways, e.WayID)
				ax = append(ax, prev.Longitude)
				ay = append(ay, prev.Latitude)
				bx = append(bx, p.Longitude)
				by = append(by, p.Latitude)
			}
			prev = p
		}
		if start == len(ways) {
			return planner.ErrNoLeastRun
		}
	}

	rows, err := tx.Query(ctx, observedSegments, ways, ax, ay, bx, by)
	if err != nil {
		return fmt.Errorf("clipping observed run: %w", err)
	}
	defer rows.Close()
	exited := false
	count := 0
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			return err
		}
		switch {
		case count < exitStart:
			if kind != "full" {
				return planner.ErrNoLeastRun
			}
		case exited:
			if kind != "clear" {
				return planner.ErrNoLeastRun
			}
		case kind == "full" && prefix.interiorExit:
		// Still restricted on the final edge.
		case kind == "partial" && prefix.interiorExit:
			exited = true
		case kind == "clear" || kind == "touch":
			// A shared boundary point may start the first clear segment.
			// An interior exit needs positive restriction on this edge too.
			if prefix.interiorExit && count == exitStart {
				return planner.ErrNoLeastRun
			}
			exited = true
		default:
			return planner.ErrNoLeastRun
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if count != len(ways) || !exited {
		return planner.ErrNoLeastRun
	}
	return nil
}
