package planner

import (
	"math"
	"time"
)

// WalkSegment belongs to the routed outbound profile on AccessConnection.
// RiseMetres is signed. A measured flat segment has a non-nil zero.
// Surface carries the engine's path or surface data.
type WalkSegment struct {
	Metres     float64
	RiseMetres *float64
	Surface    string
}

// WalkingModel uses the session's configured speed. The engine supplies
// grade and surface adjustments (Architecture.md D6). No default curve.
type WalkingModel struct {
	// Threshold is enforcement configuration for this elevation provider.
	Threshold     GradientThreshold
	ConfiguredMPS float64
	SegmentMPS    func(configuredMPS, grade float64, surface string) float64
}

func positiveFinite(x float64) bool { return x > 0 && !math.IsInf(x, 0) }

func walkDuration(seconds float64) (time.Duration, bool) {
	ns := math.Ceil(seconds * float64(time.Second))
	if !positiveFinite(ns) || ns >= float64(math.MaxInt64) {
		return 0, false
	}
	return time.Duration(ns), true
}

// CalculationSpecification.md § Elevation-aware walking time.
func (m WalkingModel) roundTrip(path []WalkSegment) (time.Duration, bool) {
	if len(path) == 0 || m.SegmentMPS == nil || !positiveFinite(m.ConfiguredMPS) {
		return 0, false
	}
	var seconds float64
	for _, back := range []bool{false, true} {
		for step := range path {
			i := step
			if back {
				i = len(path) - 1 - step
			}
			s := path[i]
			if !positiveFinite(s.Metres) || s.RiseMetres == nil {
				return 0, false
			}
			grade := *s.RiseMetres / s.Metres
			if math.IsNaN(grade) || math.IsInf(grade, 0) {
				return 0, false
			}
			if back {
				grade = -grade
			}
			speed := m.SegmentMPS(m.ConfiguredMPS, grade, s.Surface)
			if !positiveFinite(speed) {
				return 0, false
			}
			seconds += s.Metres / speed
		}
	}
	return walkDuration(seconds)
}

// CalculationSpecification.md § Flat-distance fallback. This estimate
// is kept separate from Stop and AccessEstimate.
func (m WalkingModel) fallback(link *AccessConnection, terrain TerrainEvidence) time.Duration {
	if !terrain.ConnectedPath || terrain.CompleteProfile || !link.ProfileUnavailable || len(link.Profile) != 0 || !positiveFinite(m.ConfiguredMPS) {
		return 0
	}
	d := endDistance(link.From.At, link.To)
	duration, _ := walkDuration((d + d) / m.ConfiguredMPS)
	return duration
}
