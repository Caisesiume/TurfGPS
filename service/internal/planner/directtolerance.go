package planner

import (
	_ "embed"
	"errors"
	"math/big"
	"strings"
)

// directtolerance.max contains the decimal extracted from
// CalculationSpecification.md § Direct-access tolerance. Keep the enforcement
// bound in the service build context. TestDirectTolerancePolicyMatchesSpecification
// checks it against the source in a full checkout.
//
//go:embed directtolerance.max
var directMaximumText string

// DirectTolerance holds the deployment's direct-access distance and its
// documented origin. The zero value leaves direct access disabled.
type DirectTolerance struct {
	metres float64
	origin string
}

// ParseDirectTolerance accepts a nonnegative decimal number of metres.
// The maximum is an enforcement constant. A deployment may only tighten it.
func ParseDirectTolerance(value, origin string) (DirectTolerance, error) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return DirectTolerance{}, errors.New("direct-access tolerance requires a documented origin")
	}
	if !plainDecimal.MatchString(value) {
		return DirectTolerance{}, errors.New("direct-access tolerance must be a nonnegative decimal in metres")
	}
	maximum := positiveDecimal(strings.TrimSpace(directMaximumText))
	if maximum == nil {
		return DirectTolerance{}, errors.New("invalid direct-access tolerance policy")
	}
	metres, ok := new(big.Rat).SetString(value)
	if !ok || metres.Cmp(maximum) > 0 {
		return DirectTolerance{}, errors.New("direct-access tolerance exceeds the permitted maximum")
	}
	// Compare the exact decimals first. Round down to the greatest allowed
	// float64 distance so even a sub-ULP tightening is respected.
	return DirectTolerance{metres: queryMetres(metres), origin: origin}, nil
}

func (d DirectTolerance) valid() bool {
	return d.origin != ""
}

// Metres returns the effective threshold used by the direct access check.
// Recorded coordinate reviews must match this same rounded value.
func (d DirectTolerance) Metres() float64 { return d.metres }

// within measures from the established stop. endDistance (ends.go) bounds
// the WGS 84 geodesic from above, so its slack favours walking validation.
// Equality at the measured boundary qualifies, with no added margin.
func (d DirectTolerance) within(stop, zone Point) bool {
	return d.valid() && validPoint(stop) && validPoint(zone) && endDistance(stop, zone) <= d.metres
}

// WithDirectTolerance binds the deployment policy to every promotion.
func WithDirectTolerance(d DirectTolerance) Option {
	return func(p *Planner) error {
		if !d.valid() {
			return errors.New("unconfigured direct tolerance")
		}
		p.direct = d
		return nil
	}
}
