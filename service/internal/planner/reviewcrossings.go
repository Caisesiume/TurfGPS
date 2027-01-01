package planner

import (
	"context"
	"slices"
)

// Replay on the bound drive. Replanning or accepting a different warning
// would require a new review. The caller checks publication on both sides.
func (p *Planner) recheckReviewLeg(ctx context.Context, leg Leg) error {
	hits, err := p.markings.Crossings(ctx, leg.Edges)
	if err != nil {
		return reviewFailure(ctx, err)
	}
	// Validate before stretches can merge duplicates or skip a bad index.
	barriers := make(map[int64]Point)
	for _, hit := range hits {
		if hit.Edge < 0 || hit.Edge >= len(leg.Edges) || hit.OSMID <= 0 {
			return ErrReviewStale
		}
		switch {
		case hit.Kind == "way" && hit.OSMType == "w" && hit.OSMID == leg.Edges[hit.Edge].WayID && hit.At == (Point{}):
		case hit.Kind == "barrier" && hit.OSMType == "n" && validPoint(hit.At):
			if at, seen := barriers[hit.OSMID]; seen && at != hit.At {
				return ErrReviewStale
			}
			barriers[hit.OSMID] = hit.At
		case hit.Kind == "area" && (hit.OSMType == "w" || hit.OSMType == "r") && hit.At == (Point{}):
		default:
			return ErrReviewStale
		}
	}
	a := answer{edges: leg.Edges, shape: leg.Shape, crossings: hits}
	if leg.Warned {
		if !slices.Equal(stretches(a), leg.Marked) {
			return ErrReviewStale
		}
		return nil
	}
	if len(hits) != len(leg.admitted) {
		return ErrReviewStale
	}
	// Run observations have no display order. Match edge and feature
	// together, including multiplicity, even if the store reordered rows.
	if !slices.Equal(hits, leg.admitted) {
		counts := make(map[Crossing]int, len(hits))
		for _, hit := range leg.admitted {
			counts[hit]++
		}
		for _, hit := range hits {
			if counts[hit] == 0 {
				return ErrReviewStale
			}
			counts[hit]--
		}
	}
	// Private review permits only the ordinary drive between entered ends.
	if err := p.checkRuns(ctx, &a, legEnds{fromEntered: true, toEntered: true}); err != nil || len(a.refused) != 0 {
		return reviewFailure(ctx, err)
	}
	return nil
}
