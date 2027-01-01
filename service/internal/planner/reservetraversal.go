package planner

import (
	"context"
	"slices"
)

// A proof belongs to one validated link and one visit on the candidate's road.
// Coordinate uncertainty needs an exact review before it can carry proof.
// Missing terrain is never evidence for an unpriced alternative.
type reserveTraversal struct {
	coordinate *coordinateProof
	site       GroundSite
	visit      int
	walk       WalkMeasurement
}

func (c ClassifiedCandidate) reserveTraversalOK() bool {
	p := c.traversal
	return p != nil && (p.coordinate != nil) == c.uncertainty.CoordinateBorderline && c.matchesReviewUse(ReviewReserve) &&
		p.site.Load.ID > 0 && p.site.Load.SHA256 != "" &&
		p.site.Stop == c.reviewPosition && p.site.ZoneID == c.zone.ID &&
		p.site.Target == (Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}) &&
		p.visit == c.routeIndex && p.walk == c.walk
}

// Keep the reviewed record and evidence providers, never a pricing callback,
// resolved car, cached road lookup or previous offer decision.
type coordinateProof struct {
	identity privateReserveIdentity
	review   CoordinateReview
	checks   AccessChecks
	path     *checkedWalkPath
	ways     []PedestrianWay
}

func newCoordinateProof(r CoordinateReview, checks AccessChecks, v AccessValidation) *coordinateProof {
	identity := screenedReserveIdentity(checks, r.Screen.Site)
	if identity.drive != nil && v.path != nil {
		path := *v.path
		path.outbound = slices.Clone(path.outbound)
		path.back = slices.Clone(path.back)
		path.retraced = slices.Clone(path.retraced)
		v.path = &path
	}
	return &coordinateProof{
		identity: identity,
		review:   r, path: v.path, ways: slices.Clone(v.Connection.Ways),
		checks: AccessChecks{
			routeServices: true, reserveOnly: true, coordinateScreen: checks.coordinateScreen,
			Excluded: checks.Excluded, ground: checks.ground, Walk: checks.Walk,
			Walking: checks.Walking, Labels: checks.Labels,
		},
	}
}

// Discovery has already matched the exact feature and occurrence. Repeat
// both stop exclusions, car resolution, offer and traversal on this load.
func (b DetourBase) recheckCoordinate(ctx context.Context, c ClassifiedCandidate, source stoppingWays) (StopOffer, error) {
	p := c.traversal
	proof := p.coordinate
	checks := proof.checks
	checks.load, checks.vertex = b.load, c.routeIndex
	checks.road, checks.resolve = publishedRoad(source, b.load), b.road.resolve
	checks.roadPolicy, checks.tolerance, checks.maximumWalk = b.road.stopping, b.road.direct, b.road.maximumWalk
	checks.routeOffers = b.roadOffers().atVisit(c.reviewPosition.At, c.routeIndex)
	checks.selectOffer = checks.routeOffers.selectOffer
	fresh := ClassifiedCandidate{zone: c.zone}
	if err := fresh.checkPosition(ctx, checks, c.reviewPosition, nil); err != nil {
		return OfferWithheld, err
	}
	q := fresh.traversal
	if q == nil || q.coordinate == nil || q.coordinate.identity != proof.identity ||
		q.coordinate.review != proof.review || q.site != p.site ||
		q.walk != p.walk || !slices.Equal(q.coordinate.ways, proof.ways) ||
		!slices.EqualFunc(fresh.outbound, c.outbound, sameReserveSegment) {
		return OfferWithheld, nil
	}
	if p.walk.RoundTrip > 0 {
		a, b := proof.path, q.coordinate.path
		if a == nil || b == nil || a.site != p.site || b.site != p.site ||
			(proof.identity.drive != nil && !slices.Equal(a.retraced, b.retraced)) ||
			!slices.Equal(a.outbound, b.outbound) || !slices.Equal(a.back, b.back) {
			return OfferWithheld, nil
		}
	}
	return OfferEligible, nil
}

func sameReserveSegment(a, b WalkSegment) bool {
	return a.Metres == b.Metres && a.Surface == b.Surface && a.RiseMetres != nil && b.RiseMetres != nil && *a.RiseMetres == *b.RiseMetres
}
