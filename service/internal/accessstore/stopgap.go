package accessstore

import (
	"context"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var _ planner.StopGapChecker = (*Store)(nil)

// StopGapBlocked checks a displaced stop by position. There is no way ID
// for the gap, so even a barrier on another way can block it. Read all
// three feature kinds in one snapshot inside the planner's load checks.
func (s *Store) StopGapBlocked(ctx context.Context, stop, end planner.Point) (bool, error) {
	if s.tolerance == nil {
		return false, ErrNoTolerance
	}
	const query = `
 WITH gap AS (
   SELECT ST_MakeLine(
     ST_SetSRID(ST_MakePoint($1, $2), 4326),
     ST_SetSRID(ST_MakePoint($3, $4), 4326)
   )::geography AS geom
 )
 SELECT EXISTS (SELECT FROM public.access_barrier b WHERE b.marked AND ST_DWithin(b.geom, g.geom, $5))
     OR EXISTS (SELECT FROM public.access_way w WHERE w.marked AND ST_DWithin(w.geom, g.geom, $5))
     OR EXISTS (SELECT FROM public.access_area a WHERE a.marked AND ST_Intersects(a.geom, g.geom))
 FROM gap g`
	var blocked bool
	err := s.pool.QueryRow(ctx, query, stop.Longitude, stop.Latitude, end.Longitude, end.Latitude, *s.tolerance).Scan(&blocked)
	return blocked, err
}
