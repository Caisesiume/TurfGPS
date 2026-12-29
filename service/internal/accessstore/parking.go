package accessstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5"
)

// ParkingSite checks the typed member, including permissive members. The
// publisher verifies that every stored site is marked. An incomplete table
// cannot establish absence, even for an otherwise current publication.
func (s *Store) ParkingSite(ctx context.Context, load planner.AccessLoad, osmType string, osmID int64) (bool, error) {
	if load.ID <= 0 || load.SHA256 == "" || osmID <= 0 || (osmType != "n" && osmType != "w" && osmType != "r") {
		return false, errors.New("missing parking identity or publication")
	}
	var named bool
	err := s.pool.QueryRow(ctx, `
 SELECT count(*) FILTER (WHERE m.parking AND m.osm_type=$3 AND m.osm_id=$4) > 0
 FROM public.osm_extract_load l
 LEFT JOIN public.access_site_member m ON true
 WHERE l.current AND l.id=$1 AND l.extract_sha256=$2 AND l.classification_revision='RD-088'
 GROUP BY l.id,l.site_member_rows
 HAVING count(m.site_id)=l.site_member_rows`, load.ID, load.SHA256, osmType, osmID).Scan(&named)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNoCurrentLoad
	}
	if err != nil {
		return false, fmt.Errorf("reading parking site: %w", err)
	}
	return named, nil
}

// Preserve vetoes at the exact node so discovery cannot fall back to a
// generic service stop there. A legacy NULL never establishes parking.
func parkingEvidence(raw []byte, named []int64, marked *bool, tags map[string]string) ([]planner.ParkingNode, error) {
	if raw == nil {
		return nil, nil
	}
	var records []struct {
		ID         int64    `json:"id"`
		Latitude   *float64 `json:"latitude"`
		Longitude  *float64 `json:"longitude"`
		Restricted *bool    `json:"restricted"`
	}
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("reading parking nodes: %w", err)
	}
	if records == nil {
		return nil, errors.New("expected parking node array")
	}
	if len(records) == 0 {
		return []planner.ParkingNode{}, nil
	}
	// ARRAY(SELECT ...) returns an empty array for checked absence. SQL
	// NULL means the membership check did not establish a result.
	if named == nil {
		return nil, ErrNoCurrentLoad
	}
	restricted := marked == nil || *marked || parkingConflict(tags)
	sites := make(map[int64]bool, len(named))

	for _, id := range named {
		sites[id] = true
	}
	seen := make(map[int64]bool, len(records))
	nodes := make([]planner.ParkingNode, len(records))
	for i, r := range records {
		if r.ID <= 0 || seen[r.ID] || r.Restricted == nil ||
			r.Latitude == nil || *r.Latitude < -90 || *r.Latitude > 90 ||
			r.Longitude == nil || *r.Longitude < -180 || *r.Longitude > 180 {
			return nil, fmt.Errorf("invalid parking node at index %d", i)
		}
		seen[r.ID] = true
		nodes[i] = planner.ParkingNode{
			ID: r.ID, At: planner.Point{Latitude: *r.Latitude, Longitude: *r.Longitude},
			Restriction: planner.NoRestrictionRecorded, SiteChecked: true, NamedByMarkedSite: sites[r.ID],
		}
		if restricted || *r.Restricted {
			nodes[i].Restriction = planner.RestrictionRecorded
		}
	}
	return nodes, nil
}

// The SQL classifier checks the twelve plain and directional access keys.
// Other qualifiers have no interpretation that can clear a parking stop.
func parkingConflict(tags map[string]string) bool {
	for key := range tags {
		family, qualifier, qualified := strings.Cut(key, ":")
		switch family {
		case "parking", "stopping", "barrier", "restriction", "amenity":
			return true
		case "access", "vehicle", "motor_vehicle", "motorcar":
			if qualified && qualifier != "forward" && qualifier != "backward" {
				return true
			}
		}
	}
	return false
}
