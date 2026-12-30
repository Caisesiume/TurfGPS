package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// AttributeRanking is a server-weighted player order for one search. No
// input slice or pointer to mutable zone metadata survives construction.
type AttributeRanking struct {
	preferences AttributePreferences
	ordinary    float64
	origin      string
}

// ValidateAttributeOrder requires every supported attribute exactly once.
func ValidateAttributeOrder(order []int16) error {
	// SPECIFICATION.md § Zone attributes and user-defined value.
	ids := [...]int16{3, 6, 8, 9, 13, 14, 15, 16, 21, 22, 23}
	if len(order) != len(ids) {
		return errors.New("incomplete attribute order")
	}
	for i, id := range order {
		if !slices.Contains(ids[:], id) || slices.Contains(order[:i], id) {
			return errors.New("unknown or repeated attribute")
		}
	}
	return nil
}

// NewAttributeRanking pairs a complete preference order with the deployment's
// configured curve (CalculationSpecification.md § Proposed rank-to-weight curve).
func NewAttributeRanking(order []int16, weights []float64, ordinary float64, origin string) (AttributeRanking, error) {
	if err := ValidateAttributeOrder(order); err != nil {
		return AttributeRanking{}, err
	}
	if len(weights) != len(order) || !(ordinary > 0) || math.IsInf(ordinary, 0) || strings.TrimSpace(origin) == "" {
		return AttributeRanking{}, errors.New("incomplete attribute ranking, weight curve or origin")
	}
	prefs := make(AttributePreferences, len(order))
	for i, id := range order {
		w := weights[i]
		if !(w > ordinary) || math.IsInf(w, 0) || (i > 0 && w >= weights[i-1]) {
			return AttributeRanking{}, errors.New("expected decreasing finite weights above the ordinary value")
		}
		prefs[id] = w
	}
	return AttributeRanking{preferences: prefs, ordinary: ordinary, origin: strings.TrimSpace(origin)}, nil
}

func (r AttributeRanking) Valid() bool { return r.preferences != nil && r.origin != "" }

// Observe the same queries as promotion, before the per-road union can
// discard discrepancies between legs. Each search owns its observations.
type rankedCopy struct {
	ZoneCopy
	repo      corridor.ZoneRepository
	types     map[int32]*int16
	conflicts map[int32]bool
}

func (c *rankedCopy) ReviewTargetsCurrent(ctx context.Context, targets []MapZone) (bool, error) {
	source, ok := c.ZoneCopy.(ReviewTargetSource)
	if !ok {
		return false, ErrReviewStale
	}
	return source.ReviewTargetsCurrent(ctx, targets)
}

func (c *rankedCopy) ZonesInCorridor(ctx context.Context, line []corridor.Point, width float64) ([]corridor.Zone, error) {
	zones, err := c.repo.ZonesInCorridor(ctx, line, width)
	if err != nil {
		return nil, err
	}
	for _, z := range zones {
		if c.conflicts[z.ID] {
			continue
		}
		if old, ok := c.types[z.ID]; ok {
			if (old == nil) != (z.TypeID == nil) || (old != nil && *old != *z.TypeID) {
				// A conflict stays missing even on a later repeat. Only a
				// scored capture requires a consistent attribute.
				delete(c.types, z.ID)
				c.conflicts[z.ID] = true
			}
		} else if z.TypeID == nil {
			c.types[z.ID] = nil
		} else {
			c.types[z.ID] = new(*z.TypeID)
		}
	}
	return zones, nil
}

// PresentRankedRecommendations uses request-local values without another
// zone query. Only admitted captures inside the ceiling are ever scored.
func (p *Planner) PresentRankedRecommendations(ctx context.Context, req Request, choose SelectCandidates, evaluate EvaluatePromoted, ranking AttributeRanking, view RecommendationView) error {
	if !ranking.Valid() {
		return errors.New("missing attribute ranking")
	}
	repo, ok := p.zones.(corridor.ZoneRepository)
	if !ok {
		return errors.New("zone copy cannot resolve corridors")
	}
	search := *p
	types := make(map[int32]*int16)
	search.zones = &rankedCopy{ZoneCopy: p.zones, repo: repo, types: types, conflicts: make(map[int32]bool)}
	return search.PresentRecommendations(ctx, req, choose, evaluate, ranking.preferences.ZoneValue(types, ranking.ordinary), view)
}
