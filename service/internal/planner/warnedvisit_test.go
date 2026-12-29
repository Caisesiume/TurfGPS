package planner

import (
	"errors"
	"testing"
)

func TestWarnedVisitBinding(t *testing.T) {
	a, x, b, c := Point{Latitude: 1}, Point{Latitude: 2}, Point{Latitude: 3}, Point{Latitude: 4}
	leg := func(way int64, shape ...Point) Leg {
		return Leg{Shape: shape, Edges: []Edge{{WayID: way, Shape: shape}}}
	}
	road := Journey{Locations: []Point{a, b, c}, Legs: []Leg{leg(11, a, x, b), leg(12, b, x, c, x, c)}}
	road.Legs[1].Warned = true
	road.Legs[1].Marked = []Marked{{OSMID: 50}}
	visit := func(index int, way int64) Stop {
		return Stop{At: x, routeVertex: &index, network: &DrivingStop{At: x, WayID: way}}
	}
	first, second, last := visit(1, 11), visit(4, 12), visit(6, 12)
	for name, stops := range map[string][]Stop{
		"wrong coordinate":               {visit(5, 12)},
		"negative index":                 {visit(-1, 11)},
		"past end":                       {visit(8, 12)},
		"borrow earlier way":             {visit(4, 11)},
		"borrow warned way":              {visit(1, 12)},
		"missing network":                {{At: x, routeVertex: second.routeVertex}},
		"reversed same way":              {last, second},
		"return before intervening stop": {last, {At: c, routeVertex: new(5), network: &DrivingStop{At: c, WayID: 12}}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkOnRoute(road, stops); !errors.Is(err, ErrStopNotOnRoute) {
				t.Fatalf("want ErrStopNotOnRoute, got %v", err)
			}
		})
	}
	for name, stops := range map[string][]Stop{
		"shared and repeated visits": {first, second, second, last},
		"filtered return":            {last},
		"legacy unbound":             {{At: x}, {At: x, network: last.network}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkOnRoute(road, stops); err != nil {
				t.Fatal(err)
			}
		})
	}
}
