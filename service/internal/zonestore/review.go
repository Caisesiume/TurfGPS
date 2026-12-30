package zonestore

import (
	"context"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var _ planner.ReviewTargetSource = (*Reader)(nil)

// Check every supplied target against one committed snapshot, even when a
// review mentions an ID more than once. The stop belongs to the route.
const reviewTargetsSQL = `
SELECT NOT EXISTS (
    SELECT 1
    FROM unnest($1::integer[], $2::text[], $3::double precision[], $4::double precision[])
         AS target(id, name, latitude, longitude)
    LEFT JOIN zone z ON z.id = target.id
    WHERE z.id IS NULL
       OR z.name COLLATE "C" <> target.name
       OR z.latitude <> target.latitude
       OR z.longitude <> target.longitude
)`

// ReviewTargetsCurrent reports whether all reviewed Turf targets still match the local copy.
func (r *Reader) ReviewTargetsCurrent(ctx context.Context, targets []planner.MapZone) (bool, error) {
	if len(targets) == 0 {
		return true, nil
	}

	ids := make([]int32, len(targets))
	names := make([]string, len(targets))
	latitudes := make([]float64, len(targets))
	longitudes := make([]float64, len(targets))
	for i, target := range targets {
		ids[i], names[i] = target.ID, target.Name
		latitudes[i], longitudes[i] = target.Point.Latitude, target.Point.Longitude
	}

	var current bool
	if err := r.pool.QueryRow(ctx, reviewTargetsSQL, ids, names, latitudes, longitudes).Scan(&current); err != nil {
		return false, fmt.Errorf("checking review targets: %w", err)
	}
	return current, nil
}
