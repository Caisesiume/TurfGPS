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
	if !l.startsAtCar() || l.WalkEnd == nil || !validPoint(*l.WalkEnd) {
		return false
	}
	return l.joinsTarget(l.To) && (!l.ProfileUnavailable || l.Unmapped == nil || len(l.Unmapped.Profile) == 0)
}

// Compare the physical endpoints of both parts with the actual zone.
// A supplied continuation can itself start late or end short.
func (l *AccessConnection) joinsTarget(target Point) bool {
	if *l.WalkEnd == target {
		return l.Unmapped == nil
	}
	a := l.Unmapped
	return a != nil && a.From == *l.WalkEnd && a.To == target
}

func (m WalkingModel) measure(l *AccessConnection) WalkMeasurement {
	if l.ProfileUnavailable || len(l.Profile) == 0 {
		return WalkMeasurement{}
	}
	path := l.Profile
	if a := l.ToFootway; a != nil {
		path = slices.Concat(a.Profile, path)
	}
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
	return (l.ToFootway == nil || hasElevations(l.ToFootway.Profile)) && (l.Unmapped == nil || hasElevations(l.Unmapped.Profile))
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
