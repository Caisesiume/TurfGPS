package planner

import "context"

// ReviewUse identifies the provisional pool whose access is being checked.
type ReviewUse uint8

const (
	ReviewReplacement ReviewUse = iota + 1
	ReviewReserve
)

type reviewAccessMode uint8

const (
	checkPositionOnly reviewAccessMode = iota
	checkReserveTraversal
	checkPrivateVisit
)

// CheckReviewAccess filters system picks by position access only. Passing
// grants no permission to display, accept, price or serve a stop.
func (b DetourBase) CheckReviewAccess(ctx context.Context, c DetourCandidate, use ReviewUse) (StopOffer, error) {
	return b.checkReviewAccess(ctx, c, use, checkPositionOnly)
}

func (b DetourBase) checkReviewAccess(ctx context.Context, c DetourCandidate, use ReviewUse, mode reviewAccessMode) (StopOffer, error) {
	if ctx == nil {
		return OfferWithheld, ErrAccessUnchecked
	}
	if err := ctx.Err(); err != nil {
		return OfferWithheld, err
	}
	if b.road == nil || c.road != b.road {
		return OfferWithheld, ErrNotCorresponding
	}
	if use == ReviewReserve && b.road.Route.hasReviewWarning() {
		return OfferWithheld, nil
	}
	if c.individuals != nil || !c.candidate.matchesReviewUse(use) {
		return OfferWithheld, nil
	}
	if b.planner == nil || b.planner.data == nil || b.road.resolve == nil {
		return OfferWithheld, ErrAccessUnchecked
	}
	source, ok := b.planner.markings.(stoppingWays)
	if !ok {
		return OfferWithheld, ErrAccessUnchecked
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return OfferWithheld, err
	}
	offer, err := b.reviewPositionOffer(ctx, c.candidate, source, mode)
	if err != nil {
		return OfferWithheld, err
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return OfferWithheld, err
	}
	if offer != OfferEligible {
		return OfferWithheld, nil
	}
	return offer, nil
}

func (c ClassifiedCandidate) matchesReviewUse(use ReviewUse) bool {
	pos := c.reviewPosition
	if c.restricted || pos.offer() != OfferEligible || pos != c.identified {
		return false
	}
	estimate, priced := c.Estimate()
	switch use {
	case ReviewReplacement:
		stop := estimate.Stop()
		return priced && stop.additional == nil && (c.class == AccessDirectRoad || c.class == AccessParkAndWalk) &&
			c.position == pos && stop.Zone == c.zone.ID && stop.At == pos.At &&
			stop.access == c.class && stop.network.matchesPosition(pos) &&
			stop.routeVertex != nil && *stop.routeVertex == c.routeIndex
	case ReviewReserve:
		return !priced && estimate.stop.Time == 0 && c.class == AccessUncertain
	default:
		return false
	}
}

func (b DetourBase) reviewPositionOffer(ctx context.Context, c ClassifiedCandidate, source stoppingWays, mode reviewAccessMode) (StopOffer, error) {
	// Rediscover with fresh evidence, including parking on other visits.
	// A different feature, road or vertex cannot replace the original.
	checks := AccessChecks{road: publishedRoad(source, b.load)}
	pos, index, err := b.road.serviceStop(ctx, c.Zone(), checks)
	if err != nil || pos == nil || *pos != c.reviewPosition || index != c.routeIndex {
		return OfferWithheld, err
	}
	if pos.Feature.Kind == MappedParking {
		if _, ok := source.(parkingSites); !ok {
			return OfferWithheld, ErrAccessUnchecked
		}
	}
	if mode == checkReserveTraversal && c.uncertainty.CoordinateBorderline {
		if !c.reserveTraversalOK() {
			return OfferWithheld, nil
		}
		return b.recheckCoordinate(ctx, c, source)
	}
	car, err := b.road.resolve(ctx, *pos)
	if err != nil || !car.matchesPosition(*pos) {
		return OfferWithheld, err
	}

	if mode == checkPrivateVisit && !car.singleWay() {
		return OfferWithheld, nil
	}
	return b.roadOffers().atVisit(pos.At, index).selectOffer(ctx, *pos, car)
}
