// Package elevation reads observations, never a verdict about the walk.
package elevation

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cell identifies one source pixel. Scales are positive degrees per pixel.
// The manifest identifies the elevation input, independently of the road map.
type Cell struct {
	Manifest      string
	Block         int64
	Column, Row   int
	Width, Height float64
}

// Sample keeps every requested visit. A nil height is unknown. A measured
// zero or negative height is usable as an observation. Neither a height
// nor two visits to one cell establish gradient or terrain clearance.
type Sample struct {
	At     planner.Point
	Cell   Cell
	Metres *float64
}

type Reader struct {
	pool     *pgxpool.Pool
	manifest string
}

func New(pool *pgxpool.Pool, manifest string) (*Reader, error) {
	if pool == nil {
		return nil, errors.New("missing elevation database")
	}
	if len(manifest) != 64 || strings.ToLower(manifest) != manifest {
		return nil, errors.New("invalid elevation manifest digest")
	}
	if _, err := hex.DecodeString(manifest); err != nil {
		return nil, errors.New("invalid elevation manifest digest")
	}
	return &Reader{pool: pool, manifest: manifest}, nil
}

// Keep all in-grid matches, including nodata. An overlapping tile with
// nodata cannot silently give precedence to a different tile. Bounds on
// one-based indices reject the far side of a shared block edge.
// Materialize distinct cell reads before replaying visits in input order.
const lookup = `
WITH visits AS MATERIALIZED (
 SELECT ST_SetSRID(ST_MakePoint(x,y),4326) AS pt, n
 FROM unnest($2::float8[], $3::float8[]) WITH ORDINALITY AS p(x,y,n)
), hits AS MATERIALIZED (
 SELECT p.n,b.id,c.columnx AS col,c.rowy AS rownum
 FROM visits p
 JOIN public.elevation_block b ON ST_ConvexHull(b.rast) && p.pt
 CROSS JOIN LATERAL ST_WorldToRasterCoord(b.rast,p.pt) c
 WHERE b.manifest_sha256=$1
   AND c.columnx BETWEEN 1 AND ST_Width(b.rast)
   AND c.rowy BETWEEN 1 AND ST_Height(b.rast)
), cells AS MATERIALIZED (
 SELECT h.id,h.col,h.rownum,ST_ScaleX(b.rast) AS dx,-ST_ScaleY(b.rast) AS dy,
        ST_Value(b.rast,1,h.col,h.rownum,true) AS metres
 FROM (SELECT DISTINCT id,col,rownum FROM hits) h
 JOIN public.elevation_block b ON b.id=h.id
)
SELECT h.n,c.id,c.col,c.rownum,c.dx,c.dy,c.metres
FROM hits h JOIN cells c USING(id,col,rownum)
ORDER BY h.n`

// Read uses one statement snapshot for the entire path. Gaps, overlaps
// and non-finite readings remain unknown. Database errors abort the batch.
func (r *Reader) Read(ctx context.Context, points []planner.Point) ([]Sample, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.pool == nil || len(points) == 0 {
		return nil, errors.New("missing elevation reader or path")
	}
	out := make([]Sample, len(points))
	lon, lat := make([]float64, len(points)), make([]float64, len(points))
	for i, p := range points {
		if !(p.Longitude >= -180 && p.Longitude <= 180 && p.Latitude >= -90 && p.Latitude <= 90) {
			return nil, fmt.Errorf("invalid elevation point %d", i)
		}
		out[i].At = p
		lon[i], lat[i] = p.Longitude, p.Latitude
	}
	rows, err := r.pool.Query(ctx, lookup, r.manifest, lon, lat)
	if err != nil {
		return nil, fmt.Errorf("querying elevation: %w", err)
	}
	defer rows.Close()
	last := 0
	for rows.Next() {
		var n int
		cell := Cell{Manifest: r.manifest}
		var height *float64
		if err := rows.Scan(&n, &cell.Block, &cell.Column, &cell.Row, &cell.Width, &cell.Height, &height); err != nil {
			return nil, fmt.Errorf("reading elevation: %w", err)
		}
		if n < 1 || n > len(out) || n < last {
			return nil, errors.New("unexpected elevation visit")
		}
		s := &out[n-1]
		if n == last {
			s.Cell, s.Metres = Cell{}, nil
			continue
		}
		last = n
		s.Cell = cell
		// 32BF can saturate an infinite input to either finite endpoint.
		// Neither endpoint is a measurement. NaN also fails this comparison.
		if height != nil && math.Abs(*height) < math.MaxFloat32 {
			s.Metres = height
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading elevation batch: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
