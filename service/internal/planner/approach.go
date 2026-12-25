package planner

import (
	"math"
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
	GainMetres     float64 // total ascent over the out-and-back
	MaxGradient    float64 // steepest absolute rise over run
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
	return m.measureProfile(l.outbound())
}

func (l *AccessConnection) outbound() []WalkSegment {
	if l.ProfileUnavailable || len(l.Profile) == 0 {
		return nil
	}
	path := l.Profile
	if a := l.ToFootway; a != nil {
		path = slices.Concat(a.Profile, path)
	}
	if a := l.Unmapped; a != nil {
		if len(a.Profile) == 0 {
			return nil
		}
		path = slices.Concat(path, a.Profile)
	}
	return path
}

func (m WalkingModel) measureProfile(path []WalkSegment) WalkMeasurement {
	duration, ok := m.roundTrip(path)
	if !ok {
		return WalkMeasurement{}
	}
	walk := WalkMeasurement{RoundTrip: duration}
	for _, s := range path {
		walk.OutboundMetres += s.Metres
		// Each descent becomes an ascent on the way back.
		rise := math.Abs(*s.RiseMetres)
		walk.GainMetres += rise
		walk.MaxGradient = max(walk.MaxGradient, rise/s.Metres)
	}
	if !positiveFinite(walk.OutboundMetres) || math.IsInf(walk.GainMetres, 0) {
		return WalkMeasurement{}
	}
	return walk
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
