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
	road.ordinary = &warnedDrive{load: AccessLoad{ID: 1, SHA256: testExtract}, route: selectionCopy(road)}
	visit := func(index int, way int64) Stop {
		s := Stop{At: x, routeVertex: &index, network: &DrivingStop{At: x, WayID: way}}
		if index >= 3 {
			s.verified = &warnedVisit{drive: road.ordinary, visit: offerVisit{1, index - 3}, network: s.network}
		}
		return s
	}
	first, second, last := visit(1, 11), visit(4, 12), visit(6, 12)
	middle := visit(5, 12)
	middle.At, middle.network.At = c, c
	for name, stops := range map[string][]Stop{
		"legacy unbound":                 {{At: x}, {At: x, network: last.network}},
		"wrong coordinate":               {visit(5, 12)},
		"negative index":                 {visit(-1, 11)},
		"past end":                       {visit(8, 12)},
		"borrow earlier way":             {visit(4, 11)},
		"borrow warned way":              {visit(1, 12)},
		"missing network":                {{At: x, routeVertex: second.routeVertex}},
		"reversed same way":              {last, second},
		"return before intervening stop": {last, middle},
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
		"intervening stop":           {second, middle, last},
		"legacy clean":               {{At: x}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkOnRoute(road, stops); err != nil {
				t.Fatal(err)
			}
		})
	}
}
