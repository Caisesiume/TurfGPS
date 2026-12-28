package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var _ planner.PedestrianWaySource = (*Store)(nil)

// PedestrianWays reads the current publication and requested way evidence
// in one statement. The left join distinguishes no matches (all unchecked)
// from a missing or superseded publication (abort this evaluation).
func (s *Store) PedestrianWays(ctx context.Context, load planner.AccessLoad, ids []int64) (planner.PedestrianWayBatch, error) {
	var empty planner.PedestrianWayBatch
	if load.ID <= 0 || load.SHA256 == "" || len(ids) == 0 {
		return empty, errors.New("missing pedestrian ways or publication")
	}
	for _, id := range ids {
		if id <= 0 {
			return empty, errors.New("invalid pedestrian way ID")
		}
	}
	rows, err := s.pool.Query(ctx, `
 SELECT l.id,l.extract_sha256,w.way_id,w.tags
 FROM public.osm_extract_load l
 LEFT JOIN public.pedestrian_way w ON w.load_id=l.id AND w.way_id=ANY($3::bigint[])
 WHERE l.current AND l.site_member_rows IS NOT NULL
   AND l.id=$1 AND l.extract_sha256=$2 AND l.classification_revision='RD-088'`, load.ID, load.SHA256, ids)
	if err != nil {
		return empty, fmt.Errorf("querying pedestrian ways: %w", err)
	}
	defer rows.Close()
	result := planner.PedestrianWayBatch{Ways: make(map[int64]osmpbf.Way, len(ids))}
	for rows.Next() {
		var id *int64
		var tags map[string]string
		if err := rows.Scan(&result.Load.ID, &result.Load.SHA256, &id, &tags); err != nil {
			return empty, fmt.Errorf("scanning pedestrian ways: %w", err)
		}
		if id != nil {
			result.Ways[*id] = osmpbf.Way{ID: *id, Tags: tags}
		}
	}
	if err := rows.Err(); err != nil {
		return empty, fmt.Errorf("reading pedestrian ways: %w", err)
	}
	if result.Load != load {
		return empty, ErrNoCurrentLoad
	}
	return result, nil
}
