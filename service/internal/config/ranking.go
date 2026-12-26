package config

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	EnvRankingWeights  = "TURFGPS_RANKING_WEIGHTS"
	EnvRankingOrdinary = "TURFGPS_RANKING_ORDINARY"
	EnvRankingOrigin   = "TURFGPS_RANKING_ORIGIN"
)

// Ranking holds the deployment's curve and its source, never a player order.
type Ranking struct {
	weights  [11]float64
	ordinary float64
	origin   string
}

// LoadRanking leaves ranking unavailable when all three settings are absent.
func LoadRanking(lookup LookupFunc) (*Ranking, error) {
	raw, hasWeights := lookup(EnvRankingWeights)
	base, hasBase := lookup(EnvRankingOrdinary)
	origin, hasOrigin := lookup(EnvRankingOrigin)
	if !hasWeights && !hasBase && !hasOrigin {
		return nil, nil
	}
	if !hasWeights || !hasBase || !hasOrigin || strings.TrimSpace(origin) == "" {
		return nil, fmt.Errorf("ranking requires %s, %s and a documented %s", EnvRankingWeights, EnvRankingOrdinary, EnvRankingOrigin)
	}
	ordinary, err := strconv.ParseFloat(strings.TrimSpace(base), 64)
	if err != nil || !(ordinary > 0) || math.IsInf(ordinary, 0) {
		return nil, fmt.Errorf("%s must be finite and positive", EnvRankingOrdinary)
	}
	r := &Ranking{ordinary: ordinary, origin: strings.TrimSpace(origin)}
	fields := strings.Split(raw, ",")
	if len(fields) != len(r.weights) {
		return nil, fmt.Errorf("%s requires %d comma-separated weights", EnvRankingWeights, len(r.weights))
	}
	for i, field := range fields {
		w, err := strconv.ParseFloat(strings.TrimSpace(field), 64)
		if err != nil || !(w > ordinary) || math.IsInf(w, 0) || (i > 0 && w >= r.weights[i-1]) {
			return nil, fmt.Errorf("%s rank %d: expected strictly decreasing finite weights above %s", EnvRankingWeights, i+1, EnvRankingOrdinary)
		}
		r.weights[i] = w
	}
	return r, nil
}

// For validates the complete order and creates a ranking for this request only.
func (r *Ranking) For(order []int16) (planner.AttributeRanking, error) {
	if r == nil {
		return planner.AttributeRanking{}, errors.New("ranking is not configured")
	}
	return planner.NewAttributeRanking(order, r.weights[:], r.ordinary, r.origin)
}
