package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
)

// AttributeRanking is a server-weighted player order for one search. No
// input slice or pointer to mutable zone metadata survives construction.
type AttributeRanking struct {
	preferences AttributePreferences
	ordinary    float64
	origin      string
}

// NewAttributeRanking pairs a complete preference order with the deployment's
// configured curve (CalculationSpecification.md § Proposed rank-to-weight curve).
func NewAttributeRanking(order []int16, weights []float64, ordinary float64, origin string) (AttributeRanking, error) {
	// SPECIFICATION.md § Zone attributes and user-defined value.
	ids := [...]int16{3, 6, 8, 9, 13, 14, 15, 16, 21, 22, 23}
	if len(order) != len(ids) || len(weights) != len(order) || !(ordinary > 0) || math.IsInf(ordinary, 0) || strings.TrimSpace(origin) == "" {
		return AttributeRanking{}, errors.New("incomplete attribute ranking, weight curve or origin")
	}
	prefs := make(AttributePreferences, len(order))
	for i, id := range order {
		if !slices.Contains(ids[:], id) || prefs[id] != 0 {
			return AttributeRanking{}, errors.New("unknown or repeated attribute")
		}
		w := weights[i]
		if !(w > ordinary) || math.IsInf(w, 0) || (i > 0 && w >= weights[i-1]) {
			return AttributeRanking{}, errors.New("expected decreasing finite weights above the ordinary value")
		}
		prefs[id] = w
	}
	return AttributeRanking{preferences: prefs, ordinary: ordinary, origin: strings.TrimSpace(origin)}, nil
}

func (r AttributeRanking) Valid() bool { return r.preferences != nil && r.origin != "" }

// Use the same zone records as access classification. A disagreement is
// sticky across roads and is an error only if that capture reaches scoring.
func (r AttributeRanking) values(batch []Promotion) ZoneValue {
	types := make(map[int32]*int16)
	conflicts := make(map[int32]bool)
	for _, road := range batch {
		for _, z := range road.Zones {
			if old, ok := types[z.ID]; ok {
				if (old == nil) != (z.TypeID == nil) || (old != nil && *old != *z.TypeID) {
					conflicts[z.ID] = true
				}
				continue
			}
			if z.TypeID == nil {
				types[z.ID] = nil
			} else {
				types[z.ID] = new(*z.TypeID)
			}
		}
	}
	for id := range conflicts {
		delete(types, id)
	}
	return r.preferences.ZoneValue(types, r.ordinary)
}

// PresentRankedRecommendations uses request-local values without another
// zone query. Only admitted captures inside the ceiling are ever scored.
func (p *Planner) PresentRankedRecommendations(ctx context.Context, req Request, choose SelectCandidates, evaluate EvaluatePromoted, ranking AttributeRanking, view RecommendationView) error {
	if !ranking.Valid() {
		return errors.New("missing attribute ranking")
	}
	return p.present(ctx, req, choose, evaluate, ranking.values, view)
}
