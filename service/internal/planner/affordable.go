package planner

import (
	"context"
	"time"
)

// Keep the evaluator's order and snapshot the evidence before the next
// evaluation can reuse its buffer. Ordinary roads already have checked stops.
func independentCandidates(candidates []DetourCandidate) []DetourCandidate {
	var originals []DetourCandidate
	for i, c := range candidates {
		if len(c.individuals) != 0 {
			if originals == nil {
				originals = append(originals, candidates[:i]...)
			}
			originals = append(originals, c.individuals...)
		} else if originals != nil {
			originals = append(originals, c)
		}
	}
	return originals
}

// FR-042. A single stop leaves its checked drive unchanged. Find the
// cheapest whole-journey addition, retaining road and visit order on ties.
func (b timeBudget) assessWithFallback(ctx context.Context, all []Alternative, pools []reviewPool, originals [][]DetourCandidate, value ZoneValue) ([]TimeAssessment, error) {
	full, err := b.assess(ctx, all)
	if err != nil {
		return nil, err
	}
	assessed, err := b.legSelections(ctx, full, value)
	if err != nil {
		return nil, err
	}
	for _, a := range assessed {
		if a.WithinLimit && a.WithinCeiling && len(a.Alternative.Stops) != 0 {
			return assessed, nil
		}
	}

	var stop Stop
	var road int
	var bestCost time.Duration
	for i, a := range full {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stops := a.Alternative.Stops
		if originals[i] != nil {
			base := DetourBase{road: pools[i].base.road}
			singles, err := base.admittedStops(originals[i])
			if err != nil {
				return nil, err
			}
			stops = singles
		}
		for _, s := range stops {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if s.Time <= 0 {
				return nil, ErrUnpricedStop
			}
			// A costlier individual cannot improve on the full visit.
			// This also bounds the sum by the already checked total.
			if s.Time > a.TurfTime {
				continue
			}
			cost := a.RoadDeviation + s.Time
			if stop.Time == 0 || cost < bestCost {
				road, stop, bestCost = i, s, cost
			}
		}
	}
	if stop.Time == 0 {
		return assessed, nil
	}
	best := all[road]
	best.Stops = []Stop{stop}
	if err := checkOnRoute(best.Base, best.Stops); err != nil {
		return nil, err
	}

	// Reuse exact budget arithmetic with every reference road present.
	checked, err := b.assess(ctx, append(all, best))
	if err != nil {
		return nil, err
	}
	if extra := checked[len(all)]; extra.WithinLimit && extra.WithinCeiling {
		return append(assessed, extra), nil
	}
	return assessed, nil
}
