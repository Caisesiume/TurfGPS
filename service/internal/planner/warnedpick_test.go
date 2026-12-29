package planner

import "testing"

func TestWarnedPickUsesDiscoveredVisit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		warned int
		want   AccessClass
	}{
		{"cannot borrow earlier warning", 0, AccessExcluded},
		{"cannot inherit earlier exclusion", 1, AccessParkAndWalk},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := discoveryFixture(t, 1)
			later := b.road.Route.Legs[0]
			way := later.Edges[0].WayID
			source := b.planner.markings.(roadSample)
			source.AccessMarkings = &tableFake{areas: map[int64]bool{way: true}}
			b.planner.markings = source

			// The same way visits shops twice. Only the return leg's
			// corridor reaches the walking zone.
			start, end := later.Shape[0], later.Shape[len(later.Shape)-1]
			out := []Point{end, shops, start}
			earlier := Leg{Shape: out, Edges: []Edge{{WayID: way, Shape: out}}}
			b.road.Route.Locations = []Point{end, start, end}
			b.road.Route.Legs = []Leg{earlier, later}
			b.road.halfWidths = []float64{0, b.road.halfWidths[0]}
			warned := &b.road.Route.Legs[tc.warned]
			warned.Warned = true
			warned.Marked = []Marked{{OSMID: 777}}
			b.road.Route.ordinary = &warnedDrive{load: b.load, route: selectionCopy(b.road.Route)}

			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatal(got, err)
			}
			c := got[0].Candidate()
			if c.routeIndex != len(out)+2 || c.Class() != tc.want {
				t.Fatalf("visit %d class %v, want visit %d class %v", c.routeIndex, c.Class(), len(out)+2, tc.want)
			}
			if tc.want == AccessParkAndWalk {
				stops, err := b.admittedStops(got)
				if err != nil || len(stops) != 1 {
					t.Fatal(stops, err)
				}
				if err := checkOnRoute(b.road.Route, stops); err != nil {
					t.Fatal(err)
				}
			}
			offer, err := b.CheckReviewAccess(t.Context(), got[0], ReviewReplacement)
			if err != nil || (offer == OfferEligible) != (tc.want == AccessParkAndWalk) {
				t.Fatalf("review offer %v, error %v", offer, err)
			}
		})
	}
}
