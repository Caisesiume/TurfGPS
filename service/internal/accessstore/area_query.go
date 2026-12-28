package accessstore

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// AreaRun proves one contiguous prefix, read outwards from an entered
// location. The planner still checks the tile identity around the whole
// plan. Pin the graph before the first snapshot: the loader can TRUNCATE.
func (s *Store) AreaRun(ctx context.Context, edges []planner.Edge, hits []planner.Crossing) (planner.AreaRunMeasure, error) {
	var result planner.AreaRunMeasure
	if len(edges) == 0 {
		return result, planner.ErrNoLeastRun
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, `LOCK TABLE public.access_area, public.access_way, public.area_run_part, public.area_run_unknown, public.area_run_publication IN ACCESS SHARE MODE`); err != nil {
		return result, fmt.Errorf("pinning area run evidence: %w", err)
	}
	var id int64
	err = tx.QueryRow(ctx, areaPublication).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, planner.ErrNoLeastRun
	}
	if err != nil {
		return result, fmt.Errorf("checking area publication: %w", err)
	}
	g, err := readAreaComponent(ctx, tx, id, edges[0].WayID)
	if err != nil {
		return result, err
	}
	run, err := g.followRun(edges, hits)
	if err != nil {
		return result, err
	}
	if err := verifyObserved(ctx, tx, edges, run); err != nil {
		return result, err
	}
	back, ahead, err := trimDistances(ctx, tx, run.start)
	if err != nil {
		return result, err
	}
	return run.measure(ctx, g, back, ahead)
}

// The loader verifies counts when publishing. Any later change to the
// graph or unknown incidences revokes its publication transactionally.
const areaPublication = `
 SELECT l.id FROM public.osm_extract_load l
 JOIN public.area_run_publication p ON p.load_id=l.id
 WHERE l.current AND l.site_member_rows IS NOT NULL
   AND l.classification_revision='RD-088' AND p.revision='RD-106'
 AND p.part_rows > 0`

// Fetch a superset at source-way granularity. Only touching restricted
// portions are connected by the actual shortest-path search. Include the
// unmarked continuations of real junctions as exit witnesses.
const areaComponent = `
 WITH RECURSIVE component(way_id) AS (
   SELECT $2::bigint
   UNION
   SELECT n.way_id FROM component c
   JOIN public.area_run_part w ON w.load_id=$1 AND w.way_id=c.way_id
   JOIN public.area_run_part n ON n.load_id=$1 AND
     (n.a IN (w.a,w.b) OR n.b IN (w.a,w.b))
   WHERE (w.marked OR cardinality(w.areas)>0) AND (n.marked OR cardinality(n.areas)>0)
 ), needed AS (
   SELECT way_id FROM component
   UNION
   SELECT n.way_id FROM component c
   JOIN public.area_run_part w ON w.load_id=$1 AND w.way_id=c.way_id
   JOIN public.area_run_part n ON n.load_id=$1 AND
     (n.a IN (w.a,w.b) OR n.b IN (w.a,w.b))
   WHERE (w.marked OR cardinality(w.areas)>0) AND n.highway
 )
 SELECT p.way_id,p.seg,p.part,p.a,p.b,p.ax,p.ay,p.bx,p.by,p.lo,p.hi,p.metres,
        p.highway,p.marked,p.areas,p.touch_lo,p.touch_hi,
        u.node_id IS NOT NULL,v.node_id IS NOT NULL
 FROM needed JOIN public.area_run_part p USING(way_id)
 LEFT JOIN public.area_run_unknown u ON u.load_id=p.load_id AND u.node_id=p.a
 LEFT JOIN public.area_run_unknown v ON v.load_id=p.load_id AND v.node_id=p.b
 WHERE p.load_id=$1 ORDER BY p.way_id,p.seg,p.part`

func readAreaComponent(ctx context.Context, tx pgx.Tx, id, first int64) (areaGraph, error) {
	var empty areaGraph
	rows, err := tx.Query(ctx, areaComponent, id, first)
	if err != nil {
		return empty, fmt.Errorf("reading area component: %w", err)
	}
	defer rows.Close()
	g := areaGraph{ways: make(map[int64][]areaPart), unknown: make(map[int64]bool)}
	for rows.Next() {
		var p areaPart
		var ua, ub bool
		err = rows.Scan(&p.way, &p.seg, &p.part, &p.a, &p.b, &p.start.Longitude, &p.start.Latitude, &p.end.Longitude, &p.end.Latitude, &p.lo, &p.hi, &p.metres, &p.highway, &p.marked, &p.areas, &p.touchLo, &p.touchHi, &ua, &ub)
		if err != nil {
			return empty, fmt.Errorf("reading area portion: %w", err)
		}
		if ua {
			g.unknown[p.a] = true
		}
		if ub {
			g.unknown[p.b] = true
		}
		prev := g.ways[p.way]
		if !p.follows(prev) {
			return empty, planner.ErrNoLeastRun
		}
		g.ways[p.way] = append(prev, p)
	}
	if err = rows.Err(); err != nil {
		return empty, err
	}
	for _, parts := range g.ways {
		if parts[len(parts)-1].hi != 1 {
			return empty, planner.ErrNoLeastRun
		}
	}
	return g, nil
}

func (p areaPart) follows(prev []areaPart) bool {
	if !(p.a > 0 && p.b > 0 && p.a != p.b && p.seg > 0 && p.part > 0 && p.lo >= 0 && p.hi <= 1 && p.lo < p.hi && p.metres > 0 && !math.IsInf(p.metres, 0)) {
		return false
	}
	if len(prev) == 0 {
		return p.part == 1 && p.lo == 0
	}
	last := prev[len(prev)-1]
	if p.seg == last.seg {
		return last.a == p.a && last.b == p.b && last.start == p.start && last.end == p.end && last.hi == p.lo && last.part+1 == p.part && last.marked == p.marked && last.highway == p.highway
	}
	return last.hi == 1 && p.lo == 0 && p.part == 1 && (p.seg != last.seg+1 || (last.b == p.a && last.end == p.start))
}

// The partial first portion must use the same geography measurement as
// the stored pieces. Multiplying a length by a planar fraction is unsafe.
func trimDistances(ctx context.Context, tx pgx.Tx, s areaStep) (float64, float64, error) {
	p := s.p
	switch s.from {
	case p.lo:
		return 0, p.metres, nil
	case p.hi:
		return p.metres, 0, nil
	}
	var back, ahead float64
	err := tx.QueryRow(ctx, `
 WITH line AS (SELECT ST_SetSRID(ST_MakeLine(ST_Point($1,$2),ST_Point($3,$4)),4326) AS g)
 SELECT ST_Length(ST_LineSubstring(g,$5,$6)::geography),
        ST_Length(ST_LineSubstring(g,$6,$7)::geography) FROM line`,
		p.start.Longitude, p.start.Latitude, p.end.Longitude, p.end.Latitude, p.lo, s.from, p.hi).Scan(&back, &ahead)
	if err != nil {
		return 0, 0, err
	}
	if !(back > 0 && ahead > 0 && !math.IsInf(back+ahead, 0)) {
		return 0, 0, planner.ErrNoLeastRun
	}
	return back, ahead, nil
}
