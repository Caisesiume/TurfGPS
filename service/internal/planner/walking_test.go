package planner

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// Dimension the fake engine from the fixture, independent of production settings.
func fixtureWalking(t *testing.T) WalkingModel {
	t.Helper()
	return WalkingModel{Threshold: fixtureGradient(t), ConfiguredMPS: testDirectTolerance(t).metres / takeoverTime(nil, false).Seconds(),
		SegmentMPS: func(base, grade float64, _ string) float64 {
			if grade > 0 {
				return base / (1 + grade)
			}
			return base
		}}
}

func TestWalkingCost(t *testing.T) {
	t.Parallel()
	model := fixtureWalking(t)
	target := northBy(testDirectTolerance(t).metres * 2)(shops)
	d := endDistance(shops, target)
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}}}
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
	base := takeoverTime(nil, false)
	checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, _ AccessClass) (Stop, error) {
		return Stop{At: pos.At, Zone: z.ID, Time: base}, nil
	}
	var grades []float64
	checks.Walking.SegmentMPS = func(speed, grade float64, s string) float64 {
		grades = append(grades, grade)
		return model.SegmentMPS(speed, grade, s)
	}
	classify := func(mod func(*AccessValidation)) ClassifiedCandidate {
		checks.Walk = func(_ context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
			v := supportedAccess(z, pos, AccessParkAndWalk)
			v.Connection.Profile = []WalkSegment{{Metres: d, RiseMetres: new(float64)}, {Metres: d, RiseMetres: new(float64)}}
			mod(&v)
			return []AccessValidation{v}, nil
		}
		got, err := p.ClassifyAccess(t.Context(), checks)
		if err != nil || len(got) != 1 {
			t.Fatalf("classify: %v", err)
		}
		return got[0]
	}
	price := func(c ClassifiedCandidate) time.Duration {
		e, ok := c.Estimate()
		if !ok || c.Class() != AccessParkAndWalk || c.fallbackWalk != 0 {
			t.Fatal("missing profiled price")
		}
		return e.Stop().Time - base
	}
	flat := price(classify(func(*AccessValidation) {}))
	expected, _ := walkDuration((d + d + d + d) / model.ConfiguredMPS)
	if flat != expected {
		t.Fatalf("routed time %v, want %v", flat, expected)
	}
	grades = nil
	rise := testDirectTolerance(t).metres
	climb := price(classify(func(v *AccessValidation) { v.Connection.Profile[0].RiseMetres = &rise }))
	if climb <= flat || !slices.Equal(grades, []float64{rise / d, 0, 0, -rise / d}) {
		t.Fatalf("flat %v, ascent %v, grades %v", flat, climb, grades)
	}
	for _, tc := range []struct {
		name     string
		change   func(*AccessValidation)
		fallback bool
	}{
		{"unavailable", func(*AccessValidation) {}, true},
		{"disconnected", func(v *AccessValidation) { v.Class = AccessExcluded; v.Terrain.ConnectedPath = false }, false},
		{"unknown connectivity", func(v *AccessValidation) { v.Terrain.ConnectedPath = false }, false},
		{"no path", func(v *AccessValidation) { v.Connection = nil }, false},
		{"wrong endpoint", func(v *AccessValidation) { v.Connection.To = home }, false},
		{"unconfirmed", func(v *AccessValidation) { v.Connection.ProfileUnavailable = false }, false},
		{"malformed", func(v *AccessValidation) {
			v.Terrain.CompleteProfile = true
			v.Connection.ProfileUnavailable = false
			v.Connection.Profile = []WalkSegment{{Metres: math.NaN(), RiseMetres: new(float64)}}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := classify(func(v *AccessValidation) {
				v.Connection.Profile = nil
				v.Connection.ProfileUnavailable = true
				v.Terrain.CompleteProfile = false
				tc.change(v)
			})
			if _, ok := c.Estimate(); ok || c.Class() == AccessParkAndWalk {
				t.Fatal("priced unsupported walk")
			}
			got, ok := c.FallbackWalk()
			want, _ := walkDuration((d + d) / model.ConfiguredMPS)
			if ok != tc.fallback || ok && (got != want || c.Class() != AccessUncertain || c.confidence != checks.Labels.Uncertain) {
				t.Fatalf("fallback %v %v", got, ok)
			}
		})
	}
}

func TestWalkingRejectsInvalidProfile(t *testing.T) {
	t.Parallel()
	m := fixtureWalking(t)
	d := testDirectTolerance(t).metres
	for _, v := range []float64{0, -d, math.NaN(), math.Inf(1), math.MaxFloat64} {
		if _, ok := m.roundTrip([]WalkSegment{{Metres: v, RiseMetres: new(float64)}}); ok {
			t.Fatalf("accepted distance %v", v)
		}
	}
	if _, ok := m.roundTrip([]WalkSegment{{Metres: d, RiseMetres: new(math.Inf(1))}}); ok {
		t.Fatal("infinite grade")
	}
	m.SegmentMPS = func(float64, float64, string) float64 { return math.NaN() }
	if _, ok := m.roundTrip([]WalkSegment{{Metres: d, RiseMetres: new(float64)}}); ok {
		t.Fatal("NaN speed")
	}
}
