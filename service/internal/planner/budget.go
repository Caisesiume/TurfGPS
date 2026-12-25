package planner

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// TimeAssessment records a checked candidate before offer curation. The
// two decisions are independent. Being within the stated limit never
// overrides the hard ceiling. These are internal figures (FR-062).
type TimeAssessment struct {
	Alternative   Alternative
	RoadDeviation time.Duration
	TurfTime      time.Duration
	Total         time.Duration
	WithinLimit   bool
	WithinCeiling bool
}

// AssessAlternatives keeps the complete set of checked roads together until
// the reference is known (#71). A road with no captures can be the reference.
// This is assessment, not permission to offer a candidate (#50).
func (p *Planner) AssessAlternatives(ctx context.Context, req Request, selectStops OnRouteStops) ([]TimeAssessment, error) {
	assessed, _, err := p.assessAlternatives(ctx, req, selectStops)
	return assessed, err
}

func (p *Planner) assessAlternatives(ctx context.Context, req Request, selectStops OnRouteStops) ([]TimeAssessment, AccessLoad, error) {
	if err := ctx.Err(); err != nil {
		return nil, AccessLoad{}, err
	}
	budget, err := newTimeBudget(req.AdditionalTimeLimit, p.ceiling)
	if err != nil {
		return nil, AccessLoad{}, err
	}
	alternatives, load, err := p.alternatives(ctx, req, selectStops)
	if err != nil {
		return nil, AccessLoad{}, err
	}
	assessed, err := budget.assess(ctx, alternatives)
	return assessed, load, err
}

// Both bounds are exact in nanoseconds. A user limit can exceed the range
// of one Go duration or lie between two ticks of the route clock.
type timeBudget struct {
	stated, ceiling *big.Rat
}

// FR-044, CalculationSpecification.md § The absolute additional-time ceiling.
func newTimeBudget(limit TimeLimit, multiplier CeilingMultiplier) (timeBudget, error) {
	if !limit.Valid() {
		return timeBudget{}, errors.New("missing or invalid additional-time limit")
	}
	if multiplier.factor == nil {
		return timeBudget{}, errors.New("unconfigured additional-time ceiling")
	}
	stated, ok := new(big.Rat).SetString(limit.seconds)
	if !ok {
		return timeBudget{}, errors.New("invalid additional-time limit")
	}
	stated.Mul(stated, big.NewRat(int64(time.Second), 1))
	return timeBudget{stated: stated, ceiling: new(big.Rat).Mul(stated, multiplier.factor)}, nil
}

// assess takes the unfiltered result of one call to Alternatives.
// FR-061, CalculationSpecification.md § Additional journey time.
// AdditionalTime checks both durations for overflow before we read the
// base time. Keep signed differences, including savings (RD-084).
func (b timeBudget) assess(ctx context.Context, all []Alternative) ([]TimeAssessment, error) {
	out := make([]TimeAssessment, len(all))
	var fastest time.Duration
	for i, a := range all {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		turf, err := a.AdditionalTime()
		if err != nil {
			return nil, fmt.Errorf("assessing route %d: %w", i, err)
		}
		base := a.Base.DrivingTime()
		if i == 0 || base < fastest {
			fastest = base
		}
		out[i] = TimeAssessment{Alternative: a, TurfTime: turf}
	}

	for i := range out {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item := &out[i]
		item.RoadDeviation = item.Alternative.Base.DrivingTime() - fastest
		item.Total = item.RoadDeviation + item.TurfTime
		cost := big.NewRat(int64(item.Total), 1)
		item.WithinLimit = cost.Cmp(b.stated) <= 0
		item.WithinCeiling = cost.Cmp(b.ceiling) <= 0
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
