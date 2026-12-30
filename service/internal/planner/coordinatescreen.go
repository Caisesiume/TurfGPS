package planner

import (
	"math"
	"strings"
)

// CoordinateMeasurement records measured positional uncertainty for a specific
// zone copy. A historical change in position is not a measurement.
type CoordinateMeasurement struct {
	Snapshot string
	ZoneID   int32
	Target   Point
	Metres   float64
	Source   string
}

type CoordinateScreen struct {
	Site         GroundSite
	Vertex       int
	Measurement  CoordinateMeasurement
	DirectMetres float64
}

// CoordinateReview identifies the record confirming that coordinate uncertainty
// affects classification at exactly this visit.
type CoordinateReview struct {
	Screen CoordinateScreen
	Source string
}

type coordinateScreen struct {
	snapshot string
	measure  func(GroundSite) CoordinateMeasurement
	review   func(CoordinateScreen) CoordinateReview
}

// WithCoordinateScreen binds trusted, server-side evidence to the promoted
// zone snapshot. Return zero values for unavailable records. The review
// lookup must return the screen actually reviewed, never echo a new visit.
func (checks AccessChecks) WithCoordinateScreen(snapshot string, measure func(GroundSite) CoordinateMeasurement, review func(CoordinateScreen) CoordinateReview) AccessChecks {
	checks.coordinateScreen = coordinateScreen{snapshot, measure, review}
	return checks
}

// screenCoordinate runs only on independently supported route visits.
// A borderline result always stops pricing. Only verified traversals can be reviewed.
func (c *ClassifiedCandidate) screenCoordinate(checks AccessChecks, site GroundSite, walking, verified bool, v AccessValidation) bool {
	e := checks.coordinateScreen
	if e.measure == nil || strings.TrimSpace(e.snapshot) == "" || site.Load.ID <= 0 || strings.TrimSpace(site.Load.SHA256) == "" {
		return false
	}
	limit := checks.tolerance.metres
	distance := endDistance(site.Stop.At, site.Target)
	// A barrier or level separation can require walking even inside direct
	// range. In that case distance did not decide the classification.
	if walking && distance <= limit {
		return false
	}
	m := e.measure(site)
	if m.Snapshot != e.snapshot || m.ZoneID != site.ZoneID || m.Target != site.Target || strings.TrimSpace(m.Source) == "" || !(m.Metres > 0) || math.IsInf(m.Metres, 1) {
		return false
	}
	// Direct includes equality. From outside, reaching the limit suffices.
	if (walking && m.Metres < distance-limit) || (!walking && m.Metres <= limit-distance) {
		return false
	}
	c.uncertainty.CoordinateBorderline = true
	if verified && e.review != nil {
		screen := CoordinateScreen{Site: site, Vertex: checks.vertex, Measurement: m, DirectMetres: limit}
		r := e.review(screen)
		if r.Screen == screen && strings.TrimSpace(r.Source) != "" {
			c.traversal = &reserveTraversal{site: site, walk: c.walk, coordinate: newCoordinateProof(r, checks, v)}
		}
	}
	return true
}
