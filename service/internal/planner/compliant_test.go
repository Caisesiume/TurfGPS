package planner

import (
	"context"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-018. Only the stretch captures an attributed zone. Include distinct
// ordinary captures at the same cost so rescuing just the first fit cannot
// mask removal on value alone. The presentation order is immaterial.
func TestPresentKeepsOrdinaryRoutesAgainstRicherStretch(t *testing.T) {
	t.Parallel()
	req, opt, stretch := offerFixture(t, MaxCeilingMultiplier)
	_, _, limit := offerFixture(t, "1")
	if stretch <= limit {
		t.Skip("configured policy has no stretch band")
	}
	rare := int16(9)
	value := AttributePreferences{rare: 99}.ZoneValue(map[int32]*int16{7: nil, 8: nil, 9: &rare}, 1)
	for _, ids := range [][]int32{{9, 7}, {7, 9, 8}, {8, 7, 9}} {
		engine := routeBatch{&network{}, func(from, to Point) []Route {
			var roads []Route
			for _, id := range ids {
				roads = append(roads, Route{Edges: lineOf(from, to, []int64{int64(id)}), Duration: limit})
			}
			return roads
		}}
		p, _ := corridorPlanner(t, engine)
		setTestCap(t, p, len(ids))
		if err := opt(p); err != nil {
			t.Fatal(err)
		}
		var all []corridor.Zone
		for _, id := range ids {
			all = append(all, corridor.Zone{ID: id})
		}
		zones := &promotionCopy{ZoneCopy: copyHeld}
		for range ids {
			zones.sets = append(zones.sets, all)
		}
		p.zones = zones
		evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
			id := int32(b.road.Route.Legs[0].Edges[0].WayID)
			cost := limit
			if id == 9 {
				cost = stretch
			}
			return admittedFixture(b, []Stop{{At: shops, Zone: id, Time: cost}}), nil
		}
		var seen []int32
		show := func(_ context.Context, offers []PresentedAlternative, _ string) error {
			for _, a := range offers {
				if len(a.Stops) != 1 {
					t.Fatalf("unexpected captures %v", a.Stops)
				}
				id := a.Stops[0].Zone
				if a.Stretch != (id == 9) {
					t.Fatalf("incorrect limit status for zone %d", id)
				}
				seen = append(seen, id)
			}
			return nil
		}
		if err := p.PresentRecommendations(t.Context(), req, nil, evaluate, value, RecommendationView{Show: show}); err != nil {
			t.Fatal(err)
		}
		slices.Sort(seen)
		want := slices.Sorted(slices.Values(ids))
		if !slices.Equal(seen, want) {
			t.Fatalf("presented %v, want %v", seen, want)
		}
	}
}
