package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5"
)

// WalkingDistances measures each adjacent pair in order on the WGS84
// spheroid. The caller has already checked the way IDs on this publication.
// Do not use the conservative endpoint-tolerance radius for gradients.
func (s *Store) WalkingDistances(ctx context.Context, load planner.AccessLoad, spans []planner.WalkSpan) ([]float64, error) {
	if load.ID <= 0 || load.SHA256 == "" || len(spans) == 0 {
		return nil, errors.New("missing walk or publication")
	}
	x1, y1, x2, y2 := make([]float64, len(spans)), make([]float64, len(spans)), make([]float64, len(spans)), make([]float64, len(spans))
	for i, p := range spans {
		x1[i], y1[i], x2[i], y2[i] = p.From.Longitude, p.From.Latitude, p.To.Longitude, p.To.Latitude
	}
	var lengths []float64
	err := s.pool.QueryRow(ctx, `
 SELECT ARRAY(
   SELECT ST_Distance(
     ST_SetSRID(ST_MakePoint(p.x1,p.y1),4326)::geography,
     ST_SetSRID(ST_MakePoint(p.x2,p.y2),4326)::geography, true)
   FROM unnest($3::float8[], $4::float8[], $5::float8[], $6::float8[])
        WITH ORDINALITY AS p(x1,y1,x2,y2,ord)
   ORDER BY p.ord)
 FROM public.osm_extract_load l
 WHERE l.current AND l.site_member_rows IS NOT NULL
   AND l.id=$1 AND l.extract_sha256=$2 AND l.classification_revision='RD-088'`,
		load.ID, load.SHA256, x1, y1, x2, y2).Scan(&lengths)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoCurrentLoad
	}
	if err != nil {
		return nil, fmt.Errorf("measuring walking distances: %w", err)
	}
	return lengths, nil
}
