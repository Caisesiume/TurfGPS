package planner

import (
	"context"
	"fmt"
	"slices"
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
	assessed, load, err := p.assessAlternatives(ctx, req, selectStops)
	if err != nil {
		return nil, err
	}
	return p.currentOffers(ctx, load, assessed, value)
}

// Scoring may outlive the publication that admitted the stops, even
// when the file is unchanged. Check again before releasing any offers.
func (p *Planner) currentOffers(ctx context.Context, load AccessLoad, assessed []TimeAssessment, value ZoneValue) ([]Alternative, error) {
	result, err := offers(ctx, assessed, value)
	if err != nil {
		return nil, err
	}
	if err := p.checkDetourLoad(ctx, load); err != nil {
		return nil, err
	}
	return result, nil
}

func offers(ctx context.Context, assessed []TimeAssessment, value ZoneValue) ([]Alternative, error) {
	eligible := make([]Alternative, 0, len(assessed))
	fits := make([]bool, 0, len(assessed))
	scores := make([]tradeoffScore, 0, len(assessed))
	// Reuse the sign from scoring. Never query preferences again for display.
	positive := make(map[int32]bool)
	if score := value; score != nil {
		value = func(id int32) (float64, error) {
			v, err := score(id)
			positive[id] = v > 0
			return v, err
		}
	}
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
		a.Alternative.JourneyTotal = a.Total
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
	explainStretch(offered, positive)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return offered, nil
}

// FR-048. Compare only with surviving within-limit alternatives.
func explainStretch(offered []Alternative, positive map[int32]bool) {
	var within []map[int32]bool
	union := make(map[int32]bool)
	for i, a := range offered {
		offered[i].Gain = nil
		if !a.Stretch {
			set := make(map[int32]bool)
			for _, id := range a.Captured() {
				set[id], union[id] = true, true
			}
			within = append(within, set)
		}
	}
	if len(within) == 0 {
		return
	}
	for i, a := range offered {
		if a.Stretch {
			offered[i].Gain = stretchGain(a.Stops, positive, union, within)
		}
	}
}

func stretchGain(stops []Stop, positive, union map[int32]bool, within []map[int32]bool) []int32 {
	seen := make(map[int32]bool)
	var all, added []int32
	for _, stop := range stops {
		for _, id := range stop.ZoneIDs() {
			if seen[id] || !positive[id] {
				continue
			}
			seen[id] = true
			all = append(all, id)
			if !union[id] {
				added = append(added, id)
			}
		}
	}
	if len(added) > 0 {
		return added
	}
	// A combination is a gain only if no compliant offer has it.
	for _, route := range within {
		if !slices.ContainsFunc(all, func(id int32) bool { return !route[id] }) {
			return nil
		}
	}
	return all
}
