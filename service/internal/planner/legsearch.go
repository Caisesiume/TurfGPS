package planner

import (
	"context"
	"math/big"
	"slices"
	"time"
)

// Reserve the cost of the road once. Only the time available for visits
// can be allocated, even when the deployment sets a tighter ceiling.
func (b timeBudget) visitAllowance(deviation time.Duration) *big.Rat {
	limit := b.stated
	if b.ceiling.Cmp(limit) < 0 {
		limit = b.ceiling
	}
	return new(big.Rat).Sub(limit, big.NewRat(int64(deviation), 1))
}

// FR-050. Freeze the complete allocation before choosing any visits.
func allocateLegs(available *big.Rat, durations []time.Duration) []big.Rat {
	shares := make([]big.Rat, len(durations))
	var total time.Duration
	for _, d := range durations {
		total += d
	}
	// FR-051. As in the corridor search, stationary legs have no weight.
	for i, d := range durations {
		if d != 0 {
			shares[i].Mul(available, big.NewRat(int64(d), int64(total)))
		}
	}
	return shares
}

// The original checked road set remains the reference for deviation.
// A complete visit set can still provide a stretch alternative. Keep
// FR-042's independent single-visit rescue separate from leg selection.
func (b timeBudget) legSelections(ctx context.Context, assessed []TimeAssessment, value ZoneValue) ([]TimeAssessment, error) {
	var all []Alternative
	for i, a := range assessed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		base := a.Alternative
		if len(base.Base.Legs) < 2 || len(base.Stops) == 0 {
			continue
		}
		available := b.visitAllowance(a.RoadDeviation)
		if available.Sign() <= 0 {
			continue
		}
		durations, legs, err := budgetLegs(base.Base, base.Stops)
		if err != nil {
			return nil, err
		}
		if len(durations) < 2 {
			continue
		}
		shares := allocateLegs(available, durations)
		chosen, err := chooseLegVisits(ctx, shares, legs, base.Stops, value)
		if err != nil {
			return nil, err
		}
		if len(chosen) == len(base.Stops) {
			continue
		}
		if err := checkOnRoute(base.Base, chosen); err != nil {
			return nil, err
		}
		if all == nil {
			all = make([]Alternative, len(assessed))
			for j, original := range assessed {
				all[j] = original.Alternative
			}
		}
		// An unallocated set must not reappear as an ordinary solution.
		// A genuine stretch is assessed independently against the ceiling.
		if !a.WithinLimit && a.WithinCeiling {
			all = append(all, base)
		}
		all[i].Stops = chosen
	}
	if all == nil {
		return assessed, nil
	}
	return b.assess(ctx, all)
}

// Prefer more captured value per unit of already checked stop time.
// Rank only affordable visits and emit them in their original road order.
func chooseLegVisits(ctx context.Context, shares []big.Rat, legs []int, stops []Stop, value ZoneValue) ([]Stop, error) {
	type option struct {
		index int
		rate  *big.Rat
	}
	var chosen []Stop
	next := 0
	// FR-052. Carry only unspent time forward, keeping the allocation intact.
	remaining := new(big.Rat)
	for leg := range shares {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		remaining.Add(remaining, &shares[leg])
		var options []option
		for next < len(stops) && legs[next] == leg {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			i := next
			next++
			cost := big.NewRat(int64(stops[i].Time), 1)
			if cost.Cmp(remaining) > 0 {
				continue
			}
			worth, err := checkedWorth(Alternative{Stops: stops[i : i+1]}, value)
			if err != nil {
				return nil, err
			}
			rate := new(big.Rat).SetFloat64(worth)
			options = append(options, option{i, rate.Quo(rate, cost)})
		}
		slices.SortStableFunc(options, func(a, b option) int { return b.rate.Cmp(a.rate) })
		var selected []int
		for _, opt := range options {
			cost := big.NewRat(int64(stops[opt.index].Time), 1)
			if cost.Cmp(remaining) <= 0 {
				remaining.Sub(remaining, cost)
				selected = append(selected, opt.index)
			}
		}
		slices.Sort(selected)
		for _, i := range selected {
			chosen = append(chosen, stops[i])
		}
	}
	return chosen, ctx.Err()
}
