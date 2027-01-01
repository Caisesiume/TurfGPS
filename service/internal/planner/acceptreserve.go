package planner

import (
	"context"
	"maps"
	"slices"
	"time"
)

func (s reviewSelection) without(pos int) reviewSelection {
	s.accepted = maps.Clone(s.accepted)
	if s.accepted[s.ids[pos]] {
		s.private = nil
	}
	delete(s.accepted, s.ids[pos])
	s.ids = slices.Delete(slices.Clone(s.ids), pos, pos+1)
	return s
}

func (s reviewSelection) pricedIDs() []int32 {
	if len(s.accepted) == 0 {
		return s.ids
	}
	return slices.DeleteFunc(slices.Clone(s.ids), func(id int32) bool { return s.accepted[id] })
}

// RequiresReserveMedia includes Undo, which may restore an unpriced stop.
func (z *ZoneReview) RequiresReserveMedia(undo bool) bool {
	return len(z.selected.accepted) > 0 || undo && z.previous != nil && len(z.previous.accepted) > 0
}

// AcceptReserve consumes the pending proposal without performing a new search.
// Undo restores the post-rejection selection, not the consumed proposal.
func (z *ZoneReview) AcceptReserve(ctx context.Context, id int32) (*ZoneReview, PresentedAlternative, error) {
	if err := z.check(ctx); err != nil {
		return nil, PresentedAlternative{}, err
	}
	if id <= 0 || z.reserve != id || z.previous == nil || z.suggested != 0 || z.selected.excluded[id] || slices.Contains(z.selected.ids, id) {
		return nil, PresentedAlternative{}, ErrReviewChange
	}
	// Include the outgoing visit in the final identity check, just as on
	// proposal. The successor checks the candidate alongside retained stops.
	before := ZoneReview{index: z.index, bound: z.bound, selected: *z.previous}
	checked := make(reviewChecks)
	if z.IsPrivate() {
		if err := z.recheckPrivateProposal(ctx, checked); err != nil {
			return nil, PresentedAlternative{}, err
		}
	} else if _, err := before.report(ctx, checked); err != nil {
		return nil, PresentedAlternative{}, err
	}
	previous := z.selected
	accepted := make(map[int32]bool, len(previous.accepted)+1)
	maps.Copy(accepted, previous.accepted)
	accepted[id] = true
	next := &ZoneReview{index: z.index, bound: z.bound, previous: &previous, selected: reviewSelection{
		ids: z.index.insertVisit(previous.ids, id), excluded: previous.excluded, accepted: accepted, private: z.pending,
	}}
	return next.verified(ctx, checked)
}

// Keep ties in selection order, including at a shared walking stop.
func (r *reviewIndex) insertVisit(ids []int32, id int32) []int32 {
	vertex := r.candidates[id].candidate.routeIndex
	pos := len(ids)
	for pos > 0 && r.candidates[ids[pos-1]].candidate.routeIndex > vertex {
		pos--
	}
	return slices.Insert(slices.Clone(ids), pos, id)
}

// Join only after pricing. Every retained reserve needs its original visit,
// fresh access and traversal, and a place in the final target check.
func (r *reviewIndex) joinReserves(ctx context.Context, a *Alternative, selection reviewSelection, bound ReserveBound, checked reviewChecks) (time.Duration, error) {
	count := len(selection.accepted)
	if !bound.fits(r.terms.budget, a.JourneyTotal, count) {
		return 0, ErrReviewBudget
	}
	upper := a.JourneyTotal
	seen := make(map[int32]bool, count)
	for _, id := range selection.ids {
		if !selection.accepted[id] {
			continue
		}
		d, err := r.reserveCandidate(id)
		c := d.candidate
		if err != nil || d.road == nil || seen[id] || selection.excluded[id] || c.uncertainty != (AccessUncertainty{CoordinateBorderline: true, StoppingUnverified: true}) {
			return 0, ErrReviewStale
		}
		var s Stop
		if r.terms.drive != nil {
			var binding privateReserveBinding
			s, binding, err = r.proveReserve(ctx, id, selection, bound)
			if err != nil || selection.private == nil || binding != *selection.private {
				return 0, reviewFailure(ctx, err)
			}
		} else {
			offer, err := r.reserveAccess(ctx, d)
			if err != nil || offer != OfferEligible {
				return 0, reviewFailure(ctx, err)
			}

			s = Stop{
				Zone: id, At: c.reviewPosition.At, routeVertex: new(c.routeIndex),
				access: AccessUncertain, Uncertainty: c.uncertainty,
				walk: c.walk, path: c.traversal.coordinate.path,
			}
		}
		seen[id] = true
		checked[id] = reviewVisit{base: r.base, zone: c.zone, position: c.reviewPosition, vertex: c.routeIndex}
		a.Stops = append(a.Stops, s)
		upper += bound.duration
		if upper < 0 {
			return 0, ErrReviewBudget
		}
	}
	if len(seen) != count {
		return 0, ErrReviewStale
	}
	order := make(map[int32]int, len(selection.ids))
	for i, id := range selection.ids {
		order[id] = i
	}
	slices.SortFunc(a.Stops, func(x, y Stop) int { return order[x.Zone] - order[y.Zone] })
	if _, _, err := budgetLegs(a.Journey, a.Stops); err != nil {
		return 0, ErrReviewStale
	}
	return upper, nil
}
