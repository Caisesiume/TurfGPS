package planner

import (
	_ "embed"
	"errors"
	"math/big"
	"strings"
)

// Extracted from CalculationSpecification.md § The maximum speed limit for
// a stopping road. The parity test guards this service build input.
//
//go:embed road.max
var maxStoppingSpeed string

// StoppingRoad reports the way at the identified feature. The map source
// establishes ClassAdmitted under SPECIFICATION.md § Enforceable exclusions
// and supplies the resolved highest applicable numeric limit in km/h.
// A missing decision or unestablished limit never admits the way.
type StoppingRoad struct {
	WayID               int64
	ClassAdmitted       bool
	EstablishedLimitKPH string
}

type StoppingRoadPolicy struct {
	maximum *big.Rat
	origin  string
}

func ParseStoppingRoadPolicy(value, origin string) (StoppingRoadPolicy, error) {
	limit := positiveDecimal(value)
	bound := positiveDecimal(strings.TrimSpace(maxStoppingSpeed))
	if limit == nil || bound == nil || limit.Cmp(bound) > 0 || strings.TrimSpace(origin) == "" {
		return StoppingRoadPolicy{}, errors.New("invalid stopping road maximum or missing origin")
	}
	return StoppingRoadPolicy{maximum: limit, origin: strings.TrimSpace(origin)}, nil
}

func (p StoppingRoadPolicy) admits(r StoppingRoad) bool {
	speed := positiveDecimal(r.EstablishedLimitKPH)
	return p.maximum != nil && r.WayID > 0 && r.ClassAdmitted && speed != nil && speed.Cmp(p.maximum) <= 0
}
