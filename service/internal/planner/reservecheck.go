package planner

import (
	"context"
	"slices"
)

// CheckReserve preflights a hypothetical one-for-one swap on this revision.
// It neither edits the selection nor authorizes display or acceptance.
func (z *ZoneReview) CheckReserve(ctx context.Context, rejectedZone, candidateZone int32, bound ReserveBound) (StopOffer, error) {
	if err := z.check(ctx); err != nil {
		return OfferWithheld, err
	}
	if !slices.Contains(z.selected.ids, rejectedZone) {
		return OfferWithheld, ErrReviewChange
	}
	if candidateZone <= 0 || z.selected.excluded[candidateZone] || slices.Contains(z.selected.ids, candidateZone) {
		return OfferWithheld, nil
	}
	r := z.index
	d := r.candidates[candidateZone]
	c := d.candidate
	if d.road == nil || d.road != r.base.road || d.individuals != nil || c.zone.ID != candidateZone ||
		!c.reserveTraversalOK() {
		return OfferWithheld, nil
	}

	if c.traversal.site.Load != r.base.load {
		return OfferWithheld, ErrReviewStale
	}

	// Recheck even the outgoing visit. The total includes road deviation
	// and every retained visit, including replacements from earlier edits.
	shown, err := z.Report(ctx)
	if err != nil {
		return OfferWithheld, err
	}
	removed, ok := r.priced(rejectedZone)
	if !ok {
		return OfferWithheld, ErrReviewStale
	}
	// This review can retain only priced stops. The proposal is the sole reserve.
	if !bound.fits(r.terms.budget, shown.JourneyTotal-removed.Time, 1) {
		return OfferWithheld, nil
	}
	offer, err := r.base.CheckReviewAccess(ctx, d, ReviewReserve)
	if err != nil || ctx.Err() != nil {
		return OfferWithheld, reviewFailure(ctx, err)
	}
	return offer, nil
}
