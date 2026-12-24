package planner

import (
	"errors"
	"math"
	"math/big"
	"strings"
)

// GradientThreshold is supplied with the elevation provider, never by
// the journey request. The unit is absolute rise over horizontal run.
// CalculationSpecification.md § Enforcement constants that do not yet exist.
type GradientThreshold struct {
	maximum *big.Rat
	origin  string
}

func ParseGradientThreshold(value, origin string) (GradientThreshold, error) {
	limit := positiveDecimal(value)
	if limit == nil || strings.TrimSpace(origin) == "" {
		return GradientThreshold{}, errors.New("invalid or undocumented enforcement gradient")
	}
	return GradientThreshold{maximum: limit, origin: strings.TrimSpace(origin)}, nil
}

// Check every known section, even when other samples are missing.
// An out-and-back traverses each gradient in both directions.
func (g GradientThreshold) excludes(link *AccessConnection) bool {
	return link.ToFootway != nil && g.steep(link.ToFootway.Profile) || g.steep(link.Profile) || link.Unmapped != nil && g.steep(link.Unmapped.Profile)
}

func (g GradientThreshold) steep(path []WalkSegment) bool {
	var rise, run big.Rat
	for _, s := range path {
		if s.RiseMetres == nil || !positiveFinite(s.Metres) {
			continue
		}
		if rise.SetFloat64(math.Abs(*s.RiseMetres)) == nil {
			continue
		}
		run.SetFloat64(s.Metres)
		if rise.Cmp(run.Mul(&run, g.maximum)) > 0 {
			return true
		}
	}
	return false
}
