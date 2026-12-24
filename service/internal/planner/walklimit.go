package planner

import (
	"errors"
	"math"
)

// WalkingLimit is the user's maximum routed distance to one zone, in
// metres (FR-080). The zero value means no setting, not a zero-metre walk.
type WalkingLimit struct {
	metres float64
	set    bool
}

func NewWalkingLimit(metres float64) (WalkingLimit, error) {
	if metres < 0 || math.IsNaN(metres) || math.IsInf(metres, 0) {
		return WalkingLimit{}, errors.New("invalid maximum walking distance")
	}
	return WalkingLimit{metres: metres, set: true}, nil
}

func (l WalkingLimit) allows(metres float64) bool {
	return !l.set || positiveFinite(metres) && metres <= l.metres
}

// The lower-level OnRouteStops API may receive previously priced stops.
// A time alone cannot establish compliance with a distance bound.
func (l WalkingLimit) admit(stops []Stop) ([]Stop, error) {
	var admitted []Stop
	for _, s := range stops {
		switch s.access {
		case AccessParkAndWalk:
			// Only classification records a measurement after pricing the profile.
			if s.walk.RoundTrip <= 0 || !positiveFinite(s.walk.OutboundMetres) || !l.allows(s.walk.OutboundMetres) {
				continue
			}
		case AccessDirectRoad:
		default:
			if l.set {
				return nil, errors.New("walking limit requires classified stops")
			}
		}
		admitted = append(admitted, s)
	}
	return admitted, nil
}
