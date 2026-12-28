//go:build valhalla

package accessstore_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #293 AC3 and AC4. Case 0 has a public bypass, so neither the aisle nor
// a stop in it can be justified by an unavoidable warned connection.
func TestGeographicAreaRuns(t *testing.T) {
	fx := setUp(t)
	ac := ac1Area
	fx.areaPremise(t, ac, true)
	_, id := ac.feature()
	park := premise(t, fx.opl.ways, "way", id, map[string]string{"amenity": "parking"})
	b := fx.ring(t, park.nodes)
	way := func(k int) int64 { return areaWay(ac.c, k) }
	node := func(k int) int64 { return areaNode(ac.c, k) }
	fx.isolated(t, way(1), way(2), way(3), way(4), way(5), way(6), way(7), way(8), way(11))
	fx.on(t, way(2), node(2), node(3))
	fx.on(t, way(3), node(3), node(4), node(5))
	fx.on(t, way(4), node(5), node(6))
	for k := 2; k <= 4; k++ {
		premise(t, fx.opl.ways, "way", way(k), map[string]string{"highway": "residential"})
	}
	// Both exits cut single segments. The straight aisle has no other branch.
	lat := areaLat(ac.c)
	var lon [7]float64
	for k := 2; k <= 6; k++ {
		n := fx.opl.nodes[node(k)]
		lon[k] = n.lon
		if n.lat != lat || n.lon <= lon[k-1] {
			t.Fatalf("expected straight eastbound geometry at node %d", node(k))
		}
	}
	if !(lon[2] < b.west && b.west < lon[3] && lon[5] < b.east && b.east < lon[6]) {
		t.Fatalf("expected midsegment boundaries: %v, %v", lon, b)
	}
	// Use the precision of the decoded route so a placed stop has no artificial gap.
	point := func(x float64) planner.Point { return planner.Point{Latitude: lat, Longitude: math.Round(x*1e6) / 1e6} }

	for _, tc := range []struct {
		name                 string
		at, near, far        planner.Point
		cut, other           float64
		exit, outer, farExit int64
	}{
		{"west", point((lon[3] + lon[4]) / 2), ac.from(), ac.to(), b.west, b.east, way(2), way(1), way(4)},
		{"east", point((lon[4] + lon[5]) / 2), ac.to(), ac.from(), b.east, b.west, way(4), way(5), way(2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			at, near := tc.at, tc.near
			least := fx.distance(t, at, point(tc.cut))
			if !b.holds(at.Longitude, lat) || least >= fx.distance(t, at, point(tc.other)) {
				t.Fatal("expected a unique nearest boundary from inside the aisle")
			}

			// Measure the real outward trace against the independent OPL boundary.
			// Counting to the next OSM node would add half a segment.
			raw, err := fx.routing.Route(ctx, at, near, nil)
			want := []int64{ac.inside(), tc.exit, tc.outer}
			if err != nil || !slices.Equal(slices.Compact(wayIDs(raw.Edges)), want) {
				t.Fatalf("expected nearest exit via %v, got %v (%v)", want, wayIDs(raw.Edges), err)
			}
			hits, err := fx.store.Crossings(ctx, raw.Edges)
			if err != nil || len(hits) == 0 {
				t.Fatalf("area crossings %v (%v)", hits, err)
			}
			for _, h := range hits {
				if h.Kind != "area" || h.OSMType != "w" || h.OSMID != id {
					t.Fatalf("unexpected crossing %+v", h)
				}
			}
			m, err := fx.store.AreaRun(ctx, raw.Edges, hits)
			if err != nil || m.Exit != 0 || !(math.Abs(m.Marked-least) < 0.2 && math.Abs(m.Least-least) < 0.2) || !slices.Equal(slices.Compact(m.Ways), want[:2]) || len(m.Admitted) != len(hits) {
				t.Fatalf("want run to interior cut %.2f m accounting for %v, got %+v (%v)", least, hits, m, err)
			}

			p, _ := fx.avoiding(t)
			// A placed stop is not a mandatory intermediate for the
			// return-to-origin rule. Finish elsewhere on the same approach.
			junction := lon[2]
			if near.Longitude > tc.cut {
				junction = lon[6]
			}
			finish := point((junction + near.Longitude) / 2)
			for _, visit := range []struct {
				name string
				req  planner.Request
			}{
				{"origin", planner.Request{Origin: at, Destination: near}},
				{"destination", planner.Request{Origin: near, Destination: at}},
				{"intermediate", planner.Request{Origin: near, Intermediates: []planner.Point{at}, Destination: near}},
				{"placed stop", planner.Request{Origin: near, PlacedStops: []planner.PlacedStop{{At: at, AccessConfirmedAt: &at}}, Destination: finish}},
			} {
				t.Run(visit.name, func(t *testing.T) {
					j, err := p.Plan(t.Context(), visit.req)
					count := 1 + len(visit.req.Intermediates) + len(visit.req.PlacedStops)
					if err != nil || len(j.Legs) != count {
						t.Fatalf("want %d legs, got %d (%v)", count, len(j.Legs), err)
					}
					for i, leg := range j.Legs {
						ids := slices.Compact(wayIDs(leg.Edges))
						if len(leg.Shape) == 0 {
							t.Fatal("empty leg")
						}
						end := leg.Shape[0]
						if i == 0 && visit.req.Origin != at {
							slices.Reverse(ids)
							end = leg.Shape[len(leg.Shape)-1]
						}
						if leg.Warned || !slices.Equal(ids, want) || fx.distance(t, end, at) > 1 {
							t.Fatalf("want unwarned run at %v via %v, got %v via %v warned=%v", at, want, end, ids, leg.Warned)
						}
					}
				})
			}

			t.Run("longer first answer", func(t *testing.T) {
				// Isolate the first answer. A retry could legitimately take the bypass.
				first, err := planner.New(fx.routing, heldCopy{}, fx.store, tilesFrom(fx.tiles), planner.AvoidUpTo(0), planner.EndsWithin(endsAnywhere))
				if err != nil {
					t.Fatal(err)
				}
				j, err := first.Plan(t.Context(), planner.Request{Origin: at, Destination: tc.far})
				var refusal *planner.CrossingError
				if j.Legs != nil || !errors.As(err, &refusal) || !slices.Contains(wayIDs(refusal.Edges), ac.inside()) || !slices.Contains(wayIDs(refusal.Edges), tc.farExit) || slices.Contains(wayIDs(refusal.Edges), tc.exit) {
					t.Fatalf("expected refusal through farther boundary, got %v (%v)", j.Legs, err)
				}
			})

			t.Run("system stop", func(t *testing.T) {
				outside := planner.LegEnd{At: near, EnteredByUser: true}
				stop := planner.LegEnd{At: at}
				refusedStop(t, p, outside, stop)
				refusedStop(t, p, stop, outside)
				// Even stopping short on the clear side leaves a gap through the area.
				// Cross the junction so the engine has a nondegenerate
				// trace, yet stay on the unrestricted side of the cut.
				clear := point((tc.cut + junction) / 2)
				if leg, err := p.PlanLeg(t.Context(), outside, planner.LegEnd{At: clear}); err != nil || leg.Warned || len(leg.Shape) == 0 || leg.Shape[len(leg.Shape)-1] != clear {
					t.Fatalf("expected a clear route to the near side at %v, got %v (%v)", clear, leg.Shape, err)
				}
				refusedStop(t, fx.displaced(t, at, clear), outside, stop)
			})
		})
	}
}
