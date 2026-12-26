package planner

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestRouteProximity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		legs    []Leg
		target  Point
		degrees float64
	}{
		{"later segment of later leg", []Leg{{Shape: []Point{{20, 0}, {20, 1}}}, {Shape: []Point{{5, 2}, {0, 2}, {0, 6}}}}, Point{1, 4}, 1},
		{"no bridge between legs", []Leg{{Shape: []Point{{0, -4}, {0, -2}}}, {Shape: []Point{{0, 2}, {0, 4}}}}, Point{}, 2},
		{"past end", []Leg{{Shape: []Point{{0, 1}, {0, 2}}}}, Point{0, 3}, 1},
		{"opposite arc", []Leg{{Shape: []Point{{0, -10}, {0, 10}}}}, Point{0, 180}, 170},
		{"antimeridian", []Leg{{Shape: []Point{{0, -179}, {0, 179}}}}, Point{0.25, 180}, 0.25},
		{"north pole", []Leg{{Shape: []Point{{89, 30}, {89, -150}}}}, Point{90, 70}, 0},
		{"repeated vertex", []Leg{{Shape: []Point{{0, 2}, {0, 2}}}}, Point{}, 2},
		{"singleton", []Leg{{Shape: []Point{{-90, 0}}}}, Point{-89, 70}, 1},
		{"antipodal endpoints", []Leg{{Shape: []Point{{0, 0}, {0, 180}}}}, Point{0, 30}, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := routeProximity(t.Context(), Journey{Legs: tc.legs}, tc.target)
			want := endDistance(Point{}, Point{Longitude: tc.degrees})
			if err != nil || math.IsNaN(got) || math.Abs(got-want) > 1e-6 {
				t.Fatalf("got %g m, %v, want %g m", got, err, want)
			}
		})
	}
}

func TestRouteProximityCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := routeProximity(ctx, Journey{Legs: []Leg{{Shape: []Point{{}, {0, 1}}}}}, Point{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}

func TestRouteProximityEmptyShape(t *testing.T) {
	if _, err := routeProximity(t.Context(), Journey{Legs: []Leg{{}}}, Point{}); err == nil {
		t.Fatal("expected an error for missing route geometry")
	}
}
