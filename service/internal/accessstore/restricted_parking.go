package accessstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// RestrictedParking checks only the parking area's own restriction (RD-108).
// Validate all six counts in the same snapshot as the point probes.
func (s *Store) RestrictedParking(ctx context.Context, at planner.Point) (bool, planner.AccessLoad, error) {
	if !(at.Longitude >= -180 && at.Longitude <= 180 && at.Latitude >= -90 && at.Latitude <= 90) {
		return false, planner.AccessLoad{}, ErrUnchecked
	}
	return readRestrictedParking(s.pool.QueryRow(ctx, restrictedParkingQuery, at.Longitude, at.Latitude))
}

// NoticePublication takes a fresh snapshot after the probes. A committed
// TRUNCATE can empty an older snapshot, but the loader also publishes a
// new ID in that transaction, even when reloading the same file.
func (s *Store) NoticePublication(ctx context.Context) (planner.AccessLoad, error) {
	var load planner.AccessLoad
	err := s.pool.QueryRow(ctx, noticePublicationQuery).Scan(&load.ID, &load.SHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return planner.AccessLoad{}, ErrNoCurrentLoad
	}
	return load, err
}

const noticePublicationQuery = "SELECT id, extract_sha256 FROM public.osm_extract_load WHERE current"

// Keep the two GiST probes separate. Only the exact outline can prove
// coverage. The filled footprint can signal missing evidence, never fill
// a known hole. A positive in any overlapping area takes precedence.
const restrictedParkingQuery = `
 SELECT publication.*, CASE
   WHEN EXISTS (
     SELECT FROM public.access_area a
     WHERE a.parking_restricted AND ST_Covers(a.parking_outline, p.at)
   ) THEN true
   WHEN EXISTS (
     SELECT FROM public.access_area a
     WHERE ((a.marked AND a.parking_restricted IS NULL)
            OR (a.parking_restricted AND a.parking_outline IS NULL))
       AND ST_Covers(a.geom, p.at)
   ) THEN NULL
   ELSE false
 END
 FROM (` + extractQuery + `) publication
 CROSS JOIN (SELECT ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography AS at) p`

func readRestrictedParking(row pgx.Row) (bool, planner.AccessLoad, error) {
	var load planner.AccessLoad
	var classified, held bool
	var mismatches string
	var restricted *bool
	err := row.Scan(&load.ID, &load.SHA256, &classified, &held, &mismatches, &restricted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, planner.AccessLoad{}, ErrNoCurrentLoad
	}
	if err != nil {
		return false, planner.AccessLoad{}, fmt.Errorf("checking parking restriction: %w", err)
	}
	if err := loadError(classified, held, mismatches); err != nil {
		return false, planner.AccessLoad{}, err
	}
	if restricted == nil {
		return false, planner.AccessLoad{}, ErrUnchecked
	}
	return *restricted, load, nil
}
