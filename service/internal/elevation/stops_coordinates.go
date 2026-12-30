package elevation

import (
	"math"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Snapshot identifies the verified stop publication, including every observation.
func (s *Stops) Snapshot() string { return s.snapshot }

func (s *Stops) Measurement(site planner.GroundSite) planner.CoordinateMeasurement {
	if !s.allowed[site] {
		return planner.CoordinateMeasurement{}
	}
	return s.measurements[site.ZoneID]
}

func (s *Stops) CoordinateReview(screen planner.CoordinateScreen) planner.CoordinateReview {
	review := s.reviews[screen.Site]
	if review.Screen != screen {
		return planner.CoordinateReview{}
	}
	return review
}

// Optional rows belong to the preceding complete, positive stop block. A
// measurement applies to every allowed site for the zone's unique target.
func (s *Stops) readCoordinates(r *clearanceReader, site planner.GroundSite) bool {
	if strings.HasPrefix(r.rest, "measured-m\t") {
		f := r.row()
		if len(f) != 3 || !surveyToken.MatchString(f[2]) || s.measurements[site.ZoneID].ZoneID != 0 {
			return false
		}
		radius, err := strconv.ParseFloat(f[1], 64)
		if err != nil || !(radius > 0) || math.IsInf(radius, 1) || strconv.FormatFloat(radius, 'f', -1, 64) != f[1] {
			return false
		}
		s.measurements[site.ZoneID] = planner.CoordinateMeasurement{
			Snapshot: s.snapshot, ZoneID: site.ZoneID, Target: site.Target, Metres: radius, Source: f[2],
		}
	}
	if !strings.HasPrefix(r.rest, "borderline\t") {
		return true
	}
	f := r.row()
	m, ok := s.measurements[site.ZoneID]
	if !ok || len(f) != 6 || f[3] != strconv.FormatFloat(m.Metres, 'f', -1, 64) || f[4] != m.Source || !surveyToken.MatchString(f[5]) {
		return false
	}
	vertex, err := strconv.Atoi(f[1])
	if err != nil || vertex < 0 || strconv.Itoa(vertex) != f[1] {
		return false
	}
	limit, err := planner.ParseDirectTolerance(f[2], f[5])
	if err != nil {
		return false
	}
	s.reviews[site] = planner.CoordinateReview{
		Screen: planner.CoordinateScreen{Site: site, Vertex: vertex, Measurement: m, DirectMetres: limit.Metres()},
		Source: f[5],
	}
	return true
}
