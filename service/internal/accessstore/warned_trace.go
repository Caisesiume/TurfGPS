package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// WarnedTrace places the ordinary drive and all candidate legs in a single
// sealed publication. This supplies traversal evidence only, never permission.
func (s *Store) WarnedTrace(ctx context.Context, load planner.AccessLoad, drives [][]planner.Edge) ([][]planner.SourceSpan, error) {
	source, err := s.warnedSource(ctx, load, drives, nil)
	if err != nil {
		return nil, err
	}
	return warnedTraces(source.graph, source.gates, drives)
}

type warnedSource struct {
	graph areaGraph
	gates map[int64]bool
}

// Read independent spans alongside the drives under the same publication seal.
func (s *Store) warnedSource(ctx context.Context, load planner.AccessLoad, drives [][]planner.Edge, branches []planner.SourceSpan) (*warnedSource, error) {
	if load.ID <= 0 || load.SHA256 == "" || len(drives) == 0 {
		return nil, planner.ErrNoLeastRun
	}
	var ids []int64
	seen := make(map[int64]bool)
	for _, drive := range drives {
		if len(drive) == 0 {
			return nil, planner.ErrNoLeastRun
		}
		for _, e := range drive {
			if e.WayID <= 0 {
				return nil, planner.ErrNoLeastRun
			}
			if !seen[e.WayID] {
				ids = append(ids, e.WayID)
				seen[e.WayID] = true
			}
		}
	}
	for _, b := range branches {
		if !validParkingSpan(b) {
			return nil, ErrUnchecked
		}
		if !seen[b.WayID] {
			ids = append(ids, b.WayID)
			seen[b.WayID] = true
		}
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Pin before taking the snapshot, in loader TRUNCATE order.
	if _, err = tx.Exec(ctx, `LOCK TABLE public.access_area, public.access_barrier, public.access_way,
 public.area_run_part, public.area_run_unknown, public.area_run_publication IN ACCESS SHARE MODE`); err != nil {
		return nil, fmt.Errorf("pinning warned trace: %w", err)
	}
	var id int64
	err = tx.QueryRow(ctx, areaPublication+` AND l.id=$1 AND l.extract_sha256=$2`, load.ID, load.SHA256).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, planner.ErrNoLeastRun
	}
	if err != nil {
		return nil, fmt.Errorf("checking warned publication: %w", err)
	}
	rows, err := tx.Query(ctx, warnedParts, id, ids)
	if err != nil {
		return nil, fmt.Errorf("reading warned parts: %w", err)
	}
	defer rows.Close()
	g := areaGraph{ways: make(map[int64][]areaPart), unknown: make(map[int64]bool)}
	gates := make(map[int64]bool)
	for rows.Next() {
		var p areaPart
		var ua, ub, ga, gb bool
		if err := rows.Scan(&p.way, &p.seg, &p.part, &p.a, &p.b, &p.start.Longitude, &p.start.Latitude,
			&p.end.Longitude, &p.end.Latitude, &p.lo, &p.hi, &p.metres, &p.highway, &p.marked,
			&p.touchLo, &p.touchHi, &ua, &ub, &ga, &gb); err != nil {
			return nil, fmt.Errorf("reading warned part: %w", err)
		}
		g.unknown[p.a], g.unknown[p.b] = ua, ub
		gates[p.a], gates[p.b] = ga, gb
		g.ways[p.way] = append(g.ways[p.way], p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &warnedSource{graph: g, gates: gates}, nil
}

const warnedParts = `
 SELECT p.way_id,p.seg,p.part,p.a,p.b,p.ax,p.ay,p.bx,p.by,p.lo,p.hi,p.metres,
        p.highway,p.marked,p.touch_lo,p.touch_hi,
        u.node_id IS NOT NULL,v.node_id IS NOT NULL,
        COALESCE(a.marked,false),COALESCE(b.marked,false)
 FROM public.area_run_part p
 LEFT JOIN public.area_run_unknown u ON u.load_id=p.load_id AND u.node_id=p.a
 LEFT JOIN public.area_run_unknown v ON v.load_id=p.load_id AND v.node_id=p.b
 LEFT JOIN public.access_barrier a ON a.node_id=p.a
 LEFT JOIN public.access_barrier b ON b.node_id=p.b
 WHERE p.load_id=$1 AND p.way_id=ANY($2::bigint[])
 ORDER BY p.way_id,p.seg,p.part`

func warnedTraces(g areaGraph, gates map[int64]bool, drives [][]planner.Edge) ([][]planner.SourceSpan, error) {
	// 0012 keeps whole ways sparsely. Unlike a run prefix we need every
	// segment from ordinal one, including portions outside the driven shape.
	nodes := make(map[int64]planner.Point)
	for _, parts := range g.ways {
		seg := 0
		for _, p := range parts {
			if !p.highway || g.unknown[p.a] || g.unknown[p.b] || p.seg > seg+1 {
				return nil, planner.ErrNoLeastRun
			}
			if pt, ok := nodes[p.a]; ok && pt != p.start {
				return nil, planner.ErrNoLeastRun
			}
			if pt, ok := nodes[p.b]; ok && pt != p.end {
				return nil, planner.ErrNoLeastRun
			}
			nodes[p.a], nodes[p.b] = p.start, p.end
			seg = p.seg
		}
	}
	traces := make([][]planner.SourceSpan, len(drives))
	for i, drive := range drives {
		var end areaVertex
		for j, e := range drive {
			steps, err := g.place(e, j == 0, j == len(drive)-1)
			if err != nil {
				return nil, err
			}
			if len(steps) == 0 || j > 0 && (end.node == 0 || end != steps[0].vertex(steps[0].from)) {
				return nil, planner.ErrNoLeastRun
			}
			for _, step := range steps {
				p := step.p
				traces[i] = append(traces[i], planner.SourceSpan{
					WayID: p.way, Segment: p.seg - 1, A: p.a, B: p.b, From: step.from, To: step.to,
					GateA: gates[p.a], GateB: gates[p.b],
				})
				end = step.vertex(step.to)
			}
		}
	}
	return traces, nil
}
