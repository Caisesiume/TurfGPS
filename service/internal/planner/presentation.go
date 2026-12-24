package planner

import (
	"context"
	"errors"
	"strings"
	"unicode"
)

// RecommendationView supplies design-owned text for FR-066 and displays
// one complete result. Show must present a nonempty notice to the user
// alongside the recommendations. Empty means no candidate-limit statement.
type RecommendationView struct {
	CandidateLimitNotice string
	Show                 func(ctx context.Context, offers []Alternative, notice string) error
}

// EvaluatePromoted has the same eligibility and pricing responsibilities
// as OnRouteStops, restricted to this road's promoted candidates.
type EvaluatePromoted func(context.Context, Promotion) ([]Stop, error)

// PresentRecommendations runs one search from promotion through display.
// Any binding shaped this journey, even on a road removed by curation.
// Never infer a binding from the number of offers, stops or candidates.
func (p *Planner) PresentRecommendations(ctx context.Context, req Request, choose SelectCandidates, evaluate EvaluatePromoted, value ZoneValue, view RecommendationView) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if evaluate == nil || view.Show == nil {
		return errors.New("missing candidate evaluator or recommendation view")
	}
	budget, err := newTimeBudget(req.AdditionalTimeLimit, p.ceiling)
	if err != nil {
		return err
	}
	load, err := p.oneExtract(ctx)
	if err != nil {
		return err
	}
	batch, err := p.Promote(ctx, req, choose)
	if err != nil {
		return err
	}
	var notice string
	bases := make([]Journey, len(batch))
	for i, road := range batch {
		bases[i] = road.Route
		if road.CapBound {
			notice = view.CandidateLimitNotice
			if strings.TrimSpace(notice) == "" || strings.IndexFunc(notice, unicode.IsNumber) >= 0 {
				return errors.New("candidate limit requires a nonempty, figure-free disclosure")
			}
		}
	}
	alternatives, err := p.buildAlternatives(ctx, load, bases, func(ctx context.Context, i int, route Journey) ([]Stop, error) {
		road := batch[i]
		allowed := make(map[int32]bool, len(road.Zones))
		for _, z := range road.Zones {
			allowed[z.ID] = true
		}
		road.Route = route
		road.Zones = zoneCopyForSelection(road.Zones)
		stops, err := evaluate(ctx, road)
		if err != nil {
			return nil, err
		}
		for _, s := range stops {
			if !allowed[s.Zone] {
				return nil, errors.New("stop outside promotion or repeated")
			}
			delete(allowed, s.Zone)
		}
		return stops, nil
	})
	if err != nil {
		return err
	}
	assessed, err := budget.assess(ctx, alternatives)
	if err != nil {
		return err
	}
	result, err := offers(ctx, assessed, value)
	if err != nil {
		return err
	}
	return view.Show(ctx, result, notice)
}
