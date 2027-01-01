package planner

import (
	"context"
	"errors"
	"slices"
	"time"
)

// CheckReserve preflights a hypothetical one-for-one swap on this revision.
// It neither edits the selection nor authorizes display or acceptance.
func (z *ZoneReview) CheckReserve(ctx context.Context, rejectedZone, candidateZone int32, bound ReserveBound) (StopOffer, error) {
	if err := z.check(ctx); err != nil {
		return OfferWithheld, err
	}
	if z.IsPrivate() {
		return OfferWithheld, nil
	}
	pos := slices.Index(z.selected.ids, rejectedZone)
	if pos < 0 {
		return OfferWithheld, ErrReviewChange
	}
	if candidateZone <= 0 || z.selected.excluded[candidateZone] || slices.Contains(z.selected.ids, candidateZone) {
		return OfferWithheld, nil
	}
	d, err := z.index.reserveCandidate(candidateZone)
	if err != nil || d.road == nil {
		return OfferWithheld, err
	}
	r := z.index
	// Recheck even the outgoing visit. The total includes road deviation
	// and every retained visit, including replacements from earlier edits.
	checked := make(reviewChecks, len(z.selected.ids))
	_, err = z.report(ctx, checked)
	if err != nil {
		return OfferWithheld, err
	}
	kept := z.selected.without(pos)
	// Verify the projected selection too. A retained walk may now start
	// the group, or be the only remaining capture.
	projected, err := r.reviewReport(ctx, kept, z.bound, checked)
	if err != nil {
		return OfferWithheld, reviewFailure(ctx, err)
	}
	if len(kept.accepted) > 0 && z.bound != bound || !bound.fits(r.terms.budget, projected.JourneyTotal, len(kept.accepted)+1) {
		return OfferWithheld, nil
	}
	offer, err := r.reserveAccess(ctx, d)
	if err != nil || offer != OfferEligible {
		return offer, err
	}
	if err := z.checkTargets(ctx, checked, candidateZone); err != nil {
		return OfferWithheld, err
	}
	return offer, nil
}

func (r *reviewIndex) reserveCandidate(candidateZone int32) (DetourCandidate, error) {
	d := r.candidates[candidateZone]
	c := d.candidate
	if d.road == nil || d.road != r.base.road || d.individuals != nil || c.zone.ID != candidateZone ||
		!c.reserveTraversalOK() {
		return DetourCandidate{}, nil
	}

	if c.traversal.site.Load != r.base.load {
		return DetourCandidate{}, ErrReviewStale
	}
	if c.uncertainty.CoordinateBorderline {
		// checkTargets compares the held zone to the feed. Bind that same
		// zone to the traversal before checking the proposal.
		target := r.terms.zones[candidateZone]
		if target.ID != candidateZone || target.Point != c.traversal.site.Target || target.Name != c.zone.Name {
			return DetourCandidate{}, ErrReviewStale
		}
	}

	return d, nil
}

func (r *reviewIndex) reserveAccess(ctx context.Context, d DetourCandidate) (StopOffer, error) {
	offer, err := r.base.checkReviewAccess(ctx, d, ReviewReserve, checkReserveTraversal)
	if err != nil || ctx.Err() != nil {
		return OfferWithheld, reviewFailure(ctx, err)
	}
	return offer, nil
}

// Reject has already verified the outgoing and retained visits. Reserves
// share one bound and have no ranking, so keep discovery order.
func (z *ZoneReview) firstReserve(ctx context.Context, current map[int32]bool, retained time.Duration) (int32, error) {
	if (z.IsPrivate() && len(z.selected.accepted) > 0) || !z.bound.fits(z.index.terms.budget, retained, len(z.selected.accepted)+1) {
		return 0, nil
	}
	for _, id := range z.index.order {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if id <= 0 || current[id] || z.selected.excluded[id] {
			continue
		}
		if z.IsPrivate() {
			_, proof, err := z.index.proveReserve(ctx, id, z.selected, z.bound)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return 0, err
				}
				continue
			}
			z.pending = &proof
			return id, nil
		}
		d, err := z.index.reserveCandidate(id)
		if err != nil {
			return 0, err
		}
		if d.road == nil {
			continue
		}
		offer, err := z.index.reserveAccess(ctx, d)
		if err != nil {
			return 0, err
		}
		if offer == OfferEligible {
			return id, nil
		}
	}
	return 0, nil
}

// RecheckReserve verifies the pending proposal against the pre-rejection
// selection again. A successful check grants no display or acceptance rights.
func (z *ZoneReview) RecheckReserve(ctx context.Context) (int32, error) {
	if err := z.check(ctx); err != nil {
		return 0, err
	}
	if z.reserve == 0 || z.previous == nil {
		return 0, nil
	}
	if z.IsPrivate() {
		checked := make(reviewChecks)
		if err := z.recheckPrivateProposal(ctx, checked); err != nil {
			return 0, err
		}
		_, binding, err := z.index.proveReserve(ctx, z.reserve, z.selected, z.bound)
		if err != nil || binding != *z.pending {
			return 0, reviewFailure(ctx, err)
		}
		if _, _, err := z.verified(ctx, checked); err != nil {
			return 0, err
		}
		return z.reserve, nil
	}
	before := ZoneReview{index: z.index, selected: *z.previous, bound: z.bound}
	offer, err := before.CheckReserve(ctx, z.removed, z.reserve, z.bound)
	if err != nil || offer != OfferEligible {
		return 0, err
	}
	return z.reserve, nil
}

// ReserveProposal describes one unselected visit. The bound is additional
// time for that visit alone, never a price or a change to JourneyTotal.
type ReserveProposal struct {
	Zone              MapZone
	UpperBoundSeconds string
	RequiresWalk      bool
	PrivateVisit      *PrivateVisit
}

// ReserveProposal exposes only an independently reviewed coordinate screen.
// Generic uncertainty and placement-only markers carry no such proof.
func (z *ZoneReview) ReserveProposal(ctx context.Context) (*ReserveProposal, error) {
	id, err := z.RecheckReserve(ctx)
	if err != nil || id == 0 || z.suggested != 0 {
		return nil, err
	}
	c := z.index.candidates[id].candidate
	if c.uncertainty != (AccessUncertainty{CoordinateBorderline: true, StoppingUnverified: true}) {
		return nil, nil
	}
	p := c.traversal
	zone := z.index.terms.zones[id]
	zone.Stop = p.site.Stop.At
	if p.walk.RoundTrip > 0 {
		zone.path = p.coordinate.path
	}
	// Target verification can span a publication change.
	b := z.index.base
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return nil, reviewFailure(ctx, err)
	}
	proposal := &ReserveProposal{
		Zone:              zone,
		UpperBoundSeconds: journeySeconds(z.bound.duration),
		RequiresWalk:      p.walk.RoundTrip > 0,
	}
	if z.IsPrivate() {
		if zone != z.pending.zone {
			return nil, ErrReviewStale
		}
		proposal.PrivateVisit = new(z.pending.visit)
	}
	return proposal, nil
}
