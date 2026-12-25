//go:build valhalla

package accessstore_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #292 AC1 and AC6. The same marked car park has a public route around
// it. Case 16 has none. Both now have a private spur on the west end.
func TestAreaDetours(t *testing.T) {
	fx := setUp(t)
	for _, ac := range []areaCase{ac1Area, ac5Area} {
		t.Run(ac.name, func(t *testing.T) {
			fx.areaPremise(t, ac, true)
			spur := areaWay(ac.c, 11)
			tip := areaNode(ac.c, 50)
			west := areaNode(ac.c, 1)
			fx.on(t, spur, west, tip)
			premise(t, fx.opl.ways, "way", spur, map[string]string{"access": "private"})
			a, b := fx.opl.nodes[west], fx.opl.nodes[tip]
			if a.lon != b.lon || a.lat >= b.lat {
				t.Fatal("the private approach must lead south to the west entrance")
			}
			home := planner.Point{Latitude: (a.lat + b.lat) / 2, Longitude: a.lon}
			for _, tc := range []struct {
				name         string
				from, to     planner.Point
				run, arrival bool
			}{
				{"AC1 outside", ac.from(), ac.to(), false, false},
				{"AC6 leaving", home, ac.to(), true, false},
				{"AC6 reaching", ac.to(), home, true, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					raw, err := fx.routing.Route(t.Context(), tc.from, tc.to, nil)
					if err != nil || !slices.Contains(wayIDs(raw.Edges), ac.inside()) || slices.Contains(wayIDs(raw.Edges), spur) != tc.run {
						t.Fatalf("expected shortcut, got %v (%v)", wayIDs(raw.Edges), err)
					}
					p, routing := fx.avoiding(t)
					j, err := p.Plan(t.Context(), planner.Request{Origin: tc.from, Destination: tc.to})
					if len(routing.avoids) < 2 || len(routing.avoids[1]) == 0 {
						t.Fatalf("no detour requested: %v, %v", routing.avoids, err)
					}
					if !ac.detour {
						if !errors.Is(err, planner.ErrCrossesMarking) || j.Legs != nil {
							t.Fatalf("served despite no detour: %v, %v", j.Legs, err)
						}
						return
					}
					if err != nil || len(j.Legs) != 1 {
						t.Fatalf("no detour: %v, exclusions %v", err, routing.avoids)
					}
					leg := j.Legs[0]
					ids := wayIDs(leg.Edges)
					if leg.Warned || slices.Contains(ids, ac.inside()) || !slices.Contains(ids, areaWay(ac.c, 7)) {
						t.Fatalf("want public bypass, got %v, warned=%v", ids, leg.Warned)
					}
					if tc.run {
						fx.atLocation(t, leg, home, tc.arrival, []int64{spur})
					} else if cs, err := fx.store.Crossings(t.Context(), leg.Edges); err != nil || len(cs) > 0 {
						t.Fatalf("expected clear bypass: %v %v", cs, err)
					}
				})
			}
		})
	}
}
