package planner

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
)

// MaxCeilingMultiplier is the upper bound from
// `CalculationSpecification.md § The absolute additional-time ceiling` (FR-046).
const MaxCeilingMultiplier = "1.15"

var ceilingDecimal = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// CeilingMultiplier carries the deployment's exact factor and the record
// that set it under `CalculationSpecification.md § The absolute additional-time ceiling`.
// Its zero value leaves the planner unable to assess budgets.
type CeilingMultiplier struct {
	factor *big.Rat
	origin string
}

// ParseCeilingMultiplier accepts only a documented, positive decimal within
// the permitted bound. Rat.SetString alone would also admit fractions and exponents.
func ParseCeilingMultiplier(value, origin string) (CeilingMultiplier, error) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return CeilingMultiplier{}, errors.New("ceiling multiplier requires a documented origin")
	}
	if !ceilingDecimal.MatchString(value) {
		return CeilingMultiplier{}, errors.New("ceiling multiplier must be a plain positive decimal")
	}
	factor, ok := new(big.Rat).SetString(value)
	if !ok || factor.Sign() <= 0 {
		return CeilingMultiplier{}, errors.New("ceiling multiplier must be positive")
	}
	maximum, ok := new(big.Rat).SetString(MaxCeilingMultiplier)
	if !ok || factor.Cmp(maximum) > 0 {
		return CeilingMultiplier{}, errors.New("ceiling multiplier exceeds the permitted maximum")
	}
	return CeilingMultiplier{factor: factor, origin: origin}, nil
}

// WithCeilingMultiplier installs the validated deployment policy.
func WithCeilingMultiplier(m CeilingMultiplier) Option {
	return func(p *Planner) error {
		if m.factor == nil {
			return errors.New("unconfigured ceiling multiplier")
		}
		p.ceiling = m
		return nil
	}
}
