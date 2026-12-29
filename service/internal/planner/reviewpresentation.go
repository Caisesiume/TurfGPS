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
	shown map[int32]int
	terms *reviewTerms
}

// Match after curation, before any public slice reaches the view.
func indexReview(a Alternative, pools []reviewPool) *reviewIndex {
	var match *reviewPool
	for i := range pools {
		pool := &pools[i]
		if pool.base.road == nil || !a.Base.same(pool.base.road.Route) {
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
	return r.base.CheckReviewAccess(ctx, c, use)
}
