package planner

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

func TestBudgetLegs(t *testing.T) {
	a, b, c, x, y := Point{Latitude: 1}, Point{Latitude: 2}, Point{Latitude: 3}, Point{Latitude: 4}, Point{Latitude: 5}
	leg := func(d time.Duration, way int64, shape ...Point) Leg {
		return Leg{Shape: shape, Duration: d, Edges: []Edge{{WayID: way, Shape: shape}}}
	}
	// The placement and mandatory destination coincide but are distinct visits.
	j := Journey{Locations: []Point{a, b, b, c}, placed: []bool{false, true, false, false},
		Legs: []Leg{leg(time.Minute, 11, a, x, b), leg(time.Second, 11, b, y, b), leg(time.Hour, 12, b, x, c)}}
	zero, first, arrival, departure, second := 0, 1, 5, 6, 7
	for _, tc := range []struct {
		name  string
		stops []Stop
		want  []int
	}{
		{"empty selection", nil, nil},
		{"unindexed return", []Stop{{At: x}}, []int{0}},
		{"shared waypoint", []Stop{{At: y}, {At: b}}, []int{0, 0}},
		{"indexed waypoint", []Stop{{At: b, routeVertex: &arrival}, {At: b, routeVertex: &departure}}, []int{0, 1}},
		{"indexed return", []Stop{{At: a, routeVertex: &zero}, {At: x, routeVertex: &second}, {At: x, routeVertex: &second}}, []int{0, 1, 1}},
		{"visit order", []Stop{{At: x}, {At: y}, {At: x}}, []int{0, 0, 1}},
		{"shared vertex", []Stop{{At: y}, {At: y}}, []int{0, 0}},
		{"checked way", []Stop{{At: x, network: &DrivingStop{At: x, WayID: 12}}}, []int{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			durations, got, err := budgetLegs(j, tc.stops)
			if err != nil || !slices.Equal(durations, []time.Duration{time.Minute + time.Second, time.Hour}) || !slices.Equal(got, tc.want) {
				t.Fatalf("durations %v, stop legs %v, error %v", durations, got, err)
			}
		})
	}
	for name, stops := range map[string][]Stop{
		"wrong zero":        {{At: x, routeVertex: &zero}},
		"wrong indexed way": {{At: x, routeVertex: &first, network: &DrivingStop{At: x, WayID: 12}}},
		"reversed indices":  {{At: x, routeVertex: &second}, {At: x, routeVertex: &first}},
		"wrong way":         {{At: x, network: &DrivingStop{At: x, WayID: 13}}},
		"out of order":      {{At: c}, {At: y}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := budgetLegs(j, stops); !errors.Is(err, ErrStopNotOnRoute) {
				t.Fatalf("expected unresolvable visit, got %v", err)
			}
		})
	}
}

func TestBudgetLegsInvalidJourney(t *testing.T) {
	j := Journey{Locations: []Point{home, shops, home}, Legs: []Leg{{Duration: math.MaxInt64}, {Duration: 1}}, placed: []bool{false, true, false}}
	if _, _, err := budgetLegs(j, nil); !errors.Is(err, ErrDurationOverflow) {
		t.Fatalf("overflow: %v", err)
	}
	j.Legs[0].Duration = -1
	if _, _, err := budgetLegs(j, nil); err == nil {
		t.Fatal("accepted negative duration")
	}
	j.Legs[0].Duration = 0
	for _, mask := range [][]bool{{false}, {true, false, false}, {false, false, true}} {
		j.placed = mask
		if _, _, err := budgetLegs(j, nil); err == nil {
			t.Fatalf("accepted placement mask %v", mask)
		}
	}
	j.placed = nil
	j.Legs = j.Legs[:1]
	if _, _, err := budgetLegs(j, nil); err == nil {
		t.Fatal("accepted missing route leg")
	}
}
