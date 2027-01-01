package planner

import (
	"context"
	"slices"
)

// Snapshot each independent classification before the evaluator reuses its
// buffer. A repeated ID stays ambiguous even if one outcome was excluded.
type reviewPool struct {
	base       DetourBase
	candidates map[int32]DetourCandidate
	order      []int32
	prefixes   map[*walkCaptures]Stop
}

// Keep the exact evaluated groups alongside the independent fallback pool.
// Flattened individuals alone cannot establish that a group was offered.
func evaluatedReviewPool(base DetourBase, evaluated []DetourCandidate) (reviewPool, []DetourCandidate) {
	singles := independentCandidates(evaluated)
	if singles == nil {
		return newReviewPool(base, evaluated), nil
	}
	pool := newReviewPool(base, singles)
	for _, d := range evaluated {
		s := d.candidate.estimate.stop
		if d.road == base.road && d.prefix != nil && s.additional != nil && d.prefix.original == s && len(d.individuals) == len(d.prefix.ids) {
			if pool.prefixes == nil {
				pool.prefixes = make(map[*walkCaptures]Stop)
			}
			pool.prefixes[s.additional] = s
		}
	}
	return pool, singles
}

func newReviewPool(base DetourBase, singles []DetourCandidate) reviewPool {
	pool := reviewPool{base: base}
	if !slices.ContainsFunc(singles, func(c DetourCandidate) bool { return c.candidate.reviewPosition != (StoppingPosition{}) }) {
		return pool
	}
	counts := make(map[int32]int, len(singles))
	for _, c := range singles {
		counts[c.candidate.zone.ID]++
	}
	for _, c := range singles {
		id := c.candidate.zone.ID
		if counts[id] != 1 || c.road != base.road || c.candidate.reviewPosition == (StoppingPosition{}) || c.candidate.Class() == AccessExcluded {
			continue
		}
		if pool.candidates == nil {
			pool.candidates = make(map[int32]DetourCandidate)
		}
		pool.candidates[id] = c
		pool.order = append(pool.order, id)
	}
	return pool
}

type reviewIndex struct {
	reviewPool
	shown   map[int32]int
	terms   *reviewTerms
	rebuilt map[Stop]Stop // Edited group to its original evaluated prefix.
}

func (j Journey) hasReviewWarning() bool {
	return slices.ContainsFunc(j.Legs, func(l Leg) bool { return l.Warned || len(l.Marked) != 0 })
}

func (b DetourBase) matchesReviewRoad(j Journey) bool {
	road := b.road.Route
	return j.ordinary == road.ordinary && j.sameCheckedDrive(road) && (j.ordinary == nil || j.ordinary.load == b.load)
}

// Match after curation, before any public slice reaches the view.
func indexReview(a Alternative, pools []reviewPool) *reviewIndex {
	var match *reviewPool
	for i := range pools {
		pool := &pools[i]
		if pool.base.road == nil || !pool.base.matchesReviewRoad(a.Base) {
			continue
		}
		if match != nil {
			return nil
		}
		match = pool
	}
	if match == nil || len(match.candidates) == 0 {
		return nil
	}
	index := &reviewIndex{reviewPool: *match, shown: make(map[int32]int)}
	for _, stop := range a.Stops {
		for _, id := range stop.ZoneIDs() {
			index.shown[id]++
		}
	}
	return index
}

// CheckReviewAccess filters a provisional candidate against the original
// presentation. It grants no display, acceptance or placement permission
// and provides no cost, budget, terrain or scoring decision.
func (a PresentedAlternative) CheckReviewAccess(ctx context.Context, rejectedZone, candidateZone int32, use ReviewUse) (StopOffer, error) {
	if ctx == nil {
		return OfferWithheld, ErrAccessUnchecked
	}
	if err := ctx.Err(); err != nil {
		return OfferWithheld, err
	}
	r := a.review
	if r == nil || r.shown[rejectedZone] != 1 || r.shown[candidateZone] != 0 {
		return OfferWithheld, nil
	}
	c := r.candidates[candidateZone]
	if c.road == nil {
		return OfferWithheld, nil
	}
	if r.base.road != nil && r.base.road.Route.hasReviewWarning() {
		if use != ReviewReplacement || NewPrivateZoneReview(a) == nil {
			return OfferWithheld, nil
		}
		if _, ok := r.terms.options[candidateZone]; !ok || !r.privateOption(c.candidate.estimate.stop, r.terms.zones) {
			return OfferWithheld, nil
		}
		// As in reviewOrder, even one surviving capture keeps the visit occupied.
		for id := range r.shown {
			if id != rejectedZone && r.candidates[id].candidate.routeIndex == c.candidate.routeIndex {
				return OfferWithheld, nil
			}
		}
		return r.base.checkReviewAccess(ctx, c, use, checkPrivateVisit)
	}
	return r.base.CheckReviewAccess(ctx, c, use)
}
