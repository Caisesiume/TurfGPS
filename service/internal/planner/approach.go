package planner

import (
	"slices"
	"time"
)

// FinalApproach is an independently identified continuation beyond the
// mapped path. A gap alone never establishes this connection.
type FinalApproach struct {
	From, To Point
	Profile  []WalkSegment
}

type WalkMeasurement struct {
	OutboundMetres float64
	RoundTrip      time.Duration
}

// MeasuredWalk includes any final approach. An uncertain measurement
// is not a stop price and cannot participate in recommendation scoring.
func (c ClassifiedCandidate) MeasuredWalk() (WalkMeasurement, bool) {
	return c.walk, c.walk.RoundTrip > 0
}

func (l *AccessConnection) reachesTarget() bool {
	if l.WalkEnd == nil || !validPoint(*l.WalkEnd) {
		return false
	}
	if *l.WalkEnd == l.To {
		return l.Unmapped == nil
	}
	a := l.Unmapped
	if a == nil || a.From != *l.WalkEnd || a.To != l.To {
		return false
	}
	return !l.ProfileUnavailable || len(a.Profile) == 0
}

func (m WalkingModel) measure(l *AccessConnection) WalkMeasurement {
	if l.ProfileUnavailable || len(l.Profile) == 0 {
		return WalkMeasurement{}
	}
	path := l.Profile
	if a := l.Unmapped; a != nil {
		if len(a.Profile) == 0 {
			return WalkMeasurement{}
		}
		path = slices.Concat(path, a.Profile)
	}
	duration, ok := m.roundTrip(path)
	if !ok {
		return WalkMeasurement{}
	}
	var distance float64
	for _, s := range path {
		distance += s.Metres
	}
	if !positiveFinite(distance) {
		return WalkMeasurement{}
	}
	return WalkMeasurement{OutboundMetres: distance, RoundTrip: duration}
}

func (l *AccessConnection) profiled() bool {
	if l.ProfileUnavailable || !hasElevations(l.Profile) {
		return false
	}
	return l.Unmapped == nil || hasElevations(l.Unmapped.Profile)
}

func hasElevations(path []WalkSegment) bool {
	if len(path) == 0 {
		return false
	}
	for _, s := range path {
		if s.RiseMetres == nil {
			return false
		}
	}
	return true
}
