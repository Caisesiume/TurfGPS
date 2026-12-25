package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5"
)

// StoppingWay reads the resolved way and its publication in one snapshot.
// Missing evidence on a current load returns a way with no tags so the
// planner can try another place. A missing or replaced load aborts the lookup.
func (s *Store) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (osmpbf.Way, error) {
	if id <= 0 || load.ID <= 0 || load.SHA256 == "" {
		return osmpbf.Way{}, errors.New("missing stopping way or publication")
	}
	way := osmpbf.Way{ID: id}
	err := s.pool.QueryRow(ctx, `
 SELECT w.tags FROM public.osm_extract_load l
 LEFT JOIN public.stopping_way w ON w.load_id=l.id AND w.way_id=$3
 WHERE l.current AND l.id=$1 AND l.extract_sha256=$2 AND l.classification_revision='RD-088'`,
		load.ID, load.SHA256, id).Scan(&way.Tags)
	if errors.Is(err, pgx.ErrNoRows) {
		return osmpbf.Way{}, ErrNoCurrentLoad
	}
	if err != nil {
		return osmpbf.Way{}, fmt.Errorf("reading stopping evidence: %w", err)
	}
	return way, nil
}
