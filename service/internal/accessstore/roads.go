package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5"
)

// StoppingWay reads the resolved way and its publication in one snapshot.
// Missing evidence on a current load returns a way with no tags so the
// planner can try another place. A missing or replaced load aborts the lookup.
func (s *Store) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	var way planner.StoppingWayEvidence
	if id <= 0 || load.ID <= 0 || load.SHA256 == "" {
		return way, errors.New("missing stopping way or publication")
	}
	way.ID = id
	var marked *bool
	err := s.pool.QueryRow(ctx, `
 SELECT w.tags,
        COALESCE(l.service_tags_revision=2 AND w.tags->>'highway'='service', false),
        CASE WHEN l.service_tags_revision IN (1,2) AND w.tags->>'highway'='service'
             -- Raw stopping tags cannot show a restriction lent by a site.
             THEN EXISTS (SELECT FROM public.access_way a WHERE a.way_id=w.way_id AND a.marked)
                  OR public.access_feature_marked(
                     w.tags->>'motorcar',w.tags->>'motor_vehicle',w.tags->>'vehicle',w.tags->>'access',
                     w.tags->>'motorcar:forward',w.tags->>'motor_vehicle:forward',w.tags->>'vehicle:forward',w.tags->>'access:forward',
                     w.tags->>'motorcar:backward',w.tags->>'motor_vehicle:backward',w.tags->>'vehicle:backward',w.tags->>'access:backward')
        END
 FROM public.osm_extract_load l
 LEFT JOIN public.stopping_way w ON w.load_id=l.id AND w.way_id=$3
 WHERE l.current AND l.site_member_rows IS NOT NULL
   AND l.id=$1 AND l.extract_sha256=$2 AND l.classification_revision='RD-088'`,
		load.ID, load.SHA256, id).Scan(&way.Tags, &way.LevelTagsComplete, &marked)
	if errors.Is(err, pgx.ErrNoRows) {
		return planner.StoppingWayEvidence{}, ErrNoCurrentLoad
	}
	if err != nil {
		return planner.StoppingWayEvidence{}, fmt.Errorf("reading stopping evidence: %w", err)
	}
	if marked != nil {
		way.ServiceRestriction = planner.NoRestrictionRecorded
		if *marked {
			way.ServiceRestriction = planner.RestrictionRecorded
		}
	}
	return way, nil
}
