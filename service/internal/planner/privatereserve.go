package planner

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"
)

// Only a single-way correlation has a complete identity in these two
// values. Never retain a resolver result or its admitted junction ways.
type privateReserveIdentity struct {
	drive *warnedDrive
	visit offerVisit
	mark  int
	at    Point
	way   int64
}

func screenedReserveIdentity(checks AccessChecks, site GroundSite) privateReserveIdentity {
	s, car := checks.routeOffers, checks.network
	if s == nil || s.route.ordinary == nil || !car.singleWay() || !car.matchesPosition(site.Stop) || len(s.visits[car.At]) != 1 {
		return privateReserveIdentity{}
	}
	if s.route.ordinary.load != site.Load || !s.route.hasReviewWarning() || !s.route.sameCheckedDrive(s.route.ordinary.route) {
		return privateReserveIdentity{}
	}
	visit := s.visits[car.At][0]
	// Discovery selects an occurrence. A return journey can pass the same
	// point again, so never recover the leg or marking by coordinates.
	if visit.leg < 0 || visit.leg >= len(s.route.Legs) {
		return privateReserveIdentity{}
	}
	leg := s.route.Legs[visit.leg]
	if visit.vertex <= 0 || visit.vertex >= len(leg.Shape)-1 || leg.Shape[visit.vertex] != car.At {
		return privateReserveIdentity{}
	}
	mark := -1
	if leg.Warned {
		var ok bool
		mark, ok = leg.privateWayAt(visit.vertex, car.WayID)
		if !ok {
			return privateReserveIdentity{}
		}
	}
	return privateReserveIdentity{drive: s.route.ordinary, visit: visit, mark: mark, at: car.At, way: car.WayID}
}

// privateReserveVisit proves only the original occurrence. It neither
// offers the reserve nor assigns it a cost or a supported access class.
func (b DetourBase) privateReserveVisit(ctx context.Context, d DetourCandidate) (Stop, PrivateVisit, error) {
	if ctx == nil || b.road == nil || d.road != b.road || d.individuals != nil || d.prefix != nil ||
		b.planner == nil || b.planner.data == nil || b.road.resolve == nil {
		return Stop{}, PrivateVisit{}, ErrAccessUnchecked
	}
	if err := ctx.Err(); err != nil {
		return Stop{}, PrivateVisit{}, err
	}
	c := d.candidate
	if c.zone.ID <= 0 || c.uncertainty != (AccessUncertainty{CoordinateBorderline: true, StoppingUnverified: true}) ||
		!c.reserveTraversalOK() || c.traversal.site.Load != b.load {
		return Stop{}, PrivateVisit{}, ErrReviewStale
	}
	p := c.traversal.coordinate
	if c.walk.RoundTrip > 0 && (p.path == nil || !p.path.matchesProfile(c.outbound)) {
		return Stop{}, PrivateVisit{}, ErrReviewStale
	}
	id := p.identity
	j := b.road.Route
	drive := j.ordinary
	if drive == nil || j.ZoneDataStale || drive.route.ZoneDataStale || id.drive != drive || drive.load != b.load || len(j.placed) != 0 || len(j.Locations) != len(j.Legs)+1 ||
		!j.hasReviewWarning() || !j.sameCheckedDrive(drive.route) {
		return Stop{}, PrivateVisit{}, ErrReviewStale
	}
	for _, leg := range j.Legs {
		if leg.Warned != (len(leg.Marked) > 0) {
			return Stop{}, PrivateVisit{}, ErrReviewStale
		}
	}
	target := promotedMapZones(j, []Promotion{*b.road})[c.zone.ID]
	targets, ok := b.planner.zones.(ReviewTargetSource)
	if !ok || target.ID != c.zone.ID || target.Name != c.zone.Name || target.Point != c.traversal.site.Target {
		return Stop{}, PrivateVisit{}, ErrReviewStale
	}
	source, ok := b.planner.markings.(stoppingWays)
	if !ok || !p.checks.reserveOnly || !p.checks.routeServices {
		return Stop{}, PrivateVisit{}, ErrAccessUnchecked
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return Stop{}, PrivateVisit{}, err
	}
	// Rediscover the feature and index, then resolve and screen again.
	// recheckCoordinate compares the new single-way identity in full.
	offer, err := b.reviewPositionOffer(ctx, c, source, checkReserveTraversal)
	if err != nil || offer != OfferEligible {
		return Stop{}, PrivateVisit{}, reviewFailure(ctx, err)
	}
	current, err := targets.ReviewTargetsCurrent(ctx, []MapZone{target})
	if err != nil || !current {
		return Stop{}, PrivateVisit{}, reviewFailure(ctx, err)
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return Stop{}, PrivateVisit{}, err
	}

	s := Stop{
		Zone: c.zone.ID, At: id.at, Uncertainty: c.uncertainty, walk: c.walk,
		network: &DrivingStop{At: id.at, WayID: id.way}, routeVertex: new(c.routeIndex),
	}
	if c.walk.RoundTrip > 0 {
		s.path = p.path
	}
	if id.mark >= 0 {
		s.verified = &warnedVisit{drive: drive, visit: id.visit, zone: s.Zone, network: s.network}
	}
	v, ok := drive.visitAccess(s)
	if !ok || v.Leg != id.visit.leg || v.Vertex != id.visit.vertex || v.Mark != id.mark ||
		checkOnRoute(j, []Stop{s}) != nil {
		return Stop{}, PrivateVisit{}, ErrReviewStale
	}
	return s, v, nil
}

// Keep the reviewed occurrence and configured amount across the proposal,
// acceptance and Undo. A different valid occurrence cannot replace it.
type privateReserveBinding struct {
	zone      MapZone
	visit     PrivateVisit
	identity  privateReserveIdentity
	review    CoordinateReview
	traversal *reserveTraversal
	bound     ReserveBound
}

func (r *reviewIndex) proveReserve(ctx context.Context, id int32, selection reviewSelection, bound ReserveBound) (Stop, privateReserveBinding, error) {
	var empty privateReserveBinding
	d, err := r.reserveCandidate(id)
	if err != nil || d.road == nil || selection.excluded[id] || r.terms.staleCopy || r.terms.drive == nil || r.base.road.Route.ordinary != r.terms.drive {
		return Stop{}, empty, ErrReviewStale
	}
	if _, priced := r.terms.options[id]; priced {
		return Stop{}, empty, ErrReviewStale
	}
	for _, other := range selection.ids {
		if other != id && r.candidates[other].candidate.routeIndex == d.candidate.routeIndex {
			return Stop{}, empty, ErrReviewStale
		}
	}
	s, v, err := r.base.privateReserveVisit(ctx, d)
	if err != nil {
		return Stop{}, empty, err
	}
	p := d.candidate.traversal
	zone := r.terms.zones[id]
	zone.Stop, zone.path = s.At, s.path
	if strings.TrimSpace(zone.Name) == "" || !validPoint(zone.Point) || !validPoint(zone.Stop) {
		return Stop{}, empty, ErrReviewStale
	}
	return s, privateReserveBinding{zone, v, p.coordinate.identity, p.coordinate.review, p, bound}, nil
}

// Replay the rejection against the same selection. This also rechecks
// priced alternatives and the ceiling before disclosing or consuming it.
func (z *ZoneReview) recheckPrivateProposal(ctx context.Context, checked reviewChecks) error {
	if z.pending == nil || z.previous == nil || z.suggested != 0 || z.reserve != z.pending.zone.ID {
		return ErrReviewStale
	}
	before := ZoneReview{index: z.index, selected: *z.previous, bound: z.bound}
	current := make(map[int32]bool, len(before.selected.ids))
	next, retained, err := before.pricedRejection(ctx, z.removed, checked, current)
	if err != nil {
		return err
	}
	if next.suggested != 0 || current[z.reserve] || z.selected.excluded[z.reserve] || z.pending.bound != z.bound ||
		!slices.Equal(next.selected.ids, z.selected.ids) || !maps.Equal(next.selected.excluded, z.selected.excluded) ||
		len(z.selected.accepted) != 0 || z.selected.private != nil {
		return ErrReviewStale
	}
	if !z.bound.fits(z.index.terms.budget, retained, 1) {
		return ErrReviewBudget
	}
	if !slices.Contains(z.index.order, z.reserve) {
		return ErrReviewStale
	}
	return nil
}

// Only a freshly joined reserve may widen a private report. Bind the
// public stop, map data and range to that exact join, even on clean legs.
type privateReserveReport struct {
	binding privateReserveBinding
	stop    Stop
	total   time.Duration
}

func (a PresentedAlternative) matchesPrivateReserve(p PresentedStop, v PrivateVisit) bool {
	proof := a.privateReserve
	if a.Base.ZoneDataStale || a.Journey.ZoneDataStale || a.Journey.ordinary.route.ZoneDataStale ||
		proof == nil || a.privateProof == nil || a.review != nil || proof.stop != p.Stop || a.JourneyUpper == nil {
		return false
	}
	b := proof.binding
	d := a.privateProof.candidates[p.Zone]
	c := d.candidate
	if d.road != a.privateProof.base.road || d.road.Route.ZoneDataStale || d.prefix != nil || d.individuals != nil ||
		!c.reserveTraversalOK() || !c.uncertainty.CoordinateBorderline || c.traversal != b.traversal {
		return false
	}
	q := c.traversal.coordinate
	return b.identity.drive == a.Journey.ordinary && b.identity == q.identity && b.review == q.review && v == b.visit &&
		b.identity.visit == (offerVisit{v.Leg, v.Vertex}) && b.identity.mark == v.Mark && b.review.Screen.Site == c.traversal.site &&
		b.review.Screen.Vertex == c.routeIndex && b.zone.Point == c.traversal.site.Target && b.zone.Name == c.zone.Name &&
		p.Zone == b.zone.ID && p.Zone == c.zone.ID && p.At == b.identity.at && p.network.WayID == b.identity.way && *p.routeVertex == c.routeIndex &&
		p.Time == 0 && p.access == AccessUncertain && p.additional == nil && p.Uncertainty == c.uncertainty &&
		len(p.mapZones) == 1 && p.mapZones[0] == b.zone && p.ReserveUpperBound == b.bound.duration && b.bound.duration > 0 &&
		a.JourneyTotal == proof.total && *a.JourneyUpper == proof.total+b.bound.duration
}
