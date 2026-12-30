package planner

// A proof belongs to one validated link and one visit on the candidate's road.
// Coordinate uncertainty needs an exact review before it can carry proof.
// Missing terrain is never evidence for an unpriced alternative.
type reserveTraversal struct {
	site  GroundSite
	visit int
	walk  WalkMeasurement
}

func (c ClassifiedCandidate) reserveTraversalOK() bool {
	p := c.traversal
	return p != nil && c.matchesReviewUse(ReviewReserve) &&
		p.site.Load.ID > 0 && p.site.Load.SHA256 != "" &&
		p.site.Stop == c.reviewPosition && p.site.ZoneID == c.zone.ID &&
		p.site.Target == (Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}) &&
		p.visit == c.routeIndex && p.walk == c.walk
}
