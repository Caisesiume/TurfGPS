package planner

import (
	"context"
	"fmt"
)

// Recommend is the final offer boundary for one journey (FR-045). The
// selector supplies eligible, already priced stops as in Alternatives.
// Use AttributePreferences.ZoneValue for the user's zone values.
//
// Assess the full set before excluding anything. Filtering out an expensive
// capture must never remove its road from the conventional reference set.
// Only survivors participate in comparisons, duplicate removal and the
// within-limit capture guarantee. An empty set is a valid result.
func (p *Planner) Recommend(ctx context.Context, req Request, selectStops OnRouteStops, value ZoneValue) ([]Alternative, error) {
	assessed, err := p.AssessAlternatives(ctx, req, selectStops)
	if err != nil {
		return nil, err
	}
	return offers(ctx, assessed, value)
}

func offers(ctx context.Context, assessed []TimeAssessment, value ZoneValue) ([]Alternative, error) {
	eligible := make([]Alternative, 0, len(assessed))
	fits := make([]bool, 0, len(assessed))
	scores := make([]tradeoffScore, 0, len(assessed))
	for i, a := range assessed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !a.WithinCeiling {
			continue
		}

		worth, err := checkedWorth(a.Alternative, value)
		if err != nil {
			return nil, fmt.Errorf("valuing alternative %d: %w", i, err)
		}
		// Keep the assessment attached through every removal. The fits
		// slice also requires a capture and cannot identify stretches.
		a.Alternative.Stretch = !a.WithinLimit
		eligible = append(eligible, a.Alternative)
		fits = append(fits, a.WithinLimit && len(a.Alternative.Stops) > 0)
		scores = append(scores, tradeoffScore{cost: a.Total, worth: worth})
	}

	// Scores are aligned with the first pass only. Use the checked whole
	// costs since the alternatives can have different road baselines.
	beaten := func(_ []Alternative, i int) (bool, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		for _, other := range scores {
			if other.beats(scores[i]) {
				return true, nil
			}
		}
		return false, nil
	}
	offered, err := curate(eligible, fits, beaten, RemoveDuplicate)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return offered, nil
}
