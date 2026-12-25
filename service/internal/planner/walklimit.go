package planner

import (
	"errors"
	"math"
)

// WalkingLimit holds optional user limits per zone (FR-077, FR-080).
// The zero value imposes no preferences. It cannot change the provider's
// mandatory GradientThreshold or make an excluded path eligible.
type WalkingLimit struct {
	metres, gain, gradient *float64
}

func validWalkMaximum(v float64) bool {
	return v >= 0 && !math.IsInf(v, 1)
}

func NewWalkingLimit(metres float64) (WalkingLimit, error) {
	if !validWalkMaximum(metres) {
		return WalkingLimit{}, errors.New("invalid maximum walking distance")
	}
	return WalkingLimit{metres: &metres}, nil
}

// WithMaximumGain limits total ascent in metres, including the return.
func (l WalkingLimit) WithMaximumGain(metres float64) (WalkingLimit, error) {
	if !validWalkMaximum(metres) {
		return l, errors.New("invalid maximum elevation gain")
	}
	l.gain = &metres
	return l, nil
}

// WithMaximumGradient limits absolute rise over run on every section.
func (l WalkingLimit) WithMaximumGradient(ratio float64) (WalkingLimit, error) {
	if !validWalkMaximum(ratio) {
		return l, errors.New("invalid maximum walking gradient")
	}
	l.gradient = &ratio
	return l, nil
}

func (l WalkingLimit) permits(w WalkMeasurement) bool {
	return w.RoundTrip > 0 && positiveFinite(w.OutboundMetres) &&
		(l.metres == nil || w.OutboundMetres <= *l.metres) &&
		(l.gain == nil || w.GainMetres <= *l.gain) &&
		(l.gradient == nil || w.MaxGradient <= *l.gradient)
}

// The lower-level OnRouteStops API may receive previously priced stops.
// A time alone cannot establish compliance with walking limits.
func (l WalkingLimit) admit(stops []Stop) ([]Stop, error) {
	var admitted []Stop
	for _, s := range stops {
		switch s.access {
		case AccessParkAndWalk:
			// Only classification records a measurement after pricing the profile.
			if !l.permits(s.walk) {
				continue
			}
		case AccessDirectRoad:
		default:
			if l != (WalkingLimit{}) {
				return nil, errors.New("walking limit requires classified stops")
			}
		}
		admitted = append(admitted, s)
	}
	return admitted, nil
}
