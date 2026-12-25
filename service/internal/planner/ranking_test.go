package planner

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// Synthetic preferences. Real weights are supplied by the deployment.
func fixtureRanking(t *testing.T, order []int16) AttributeRanking {
	t.Helper()
	weights := make([]float64, len(order))
	for i := range weights {
		weights[i] = float64(len(order)-i) + 1
	}
	r, err := NewAttributeRanking(order, weights, 1, "synthetic descending weights")
	if err != nil {
		t.Fatal(err)
	}
	clear(weights)
	return r
}

func TestRankedPresentation(t *testing.T) {
	t.Parallel()
	req, opt, limit := offerFixture(t, "1")
	bridge, holy := int16(8), int16(9)
	all := []corridor.Zone{{ID: 7, TypeID: &bridge}, {ID: 8, TypeID: &holy}}
	evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
		zone := int32(b.road.Route.Legs[0].Edges[0].WayID)
		return admittedFixture(b, []Stop{{At: shops, Zone: zone, Time: limit}}), nil
	}
	order := []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3}
	first := fixtureRanking(t, order)
	order[0], order[1] = order[1], order[0]
	second := fixtureRanking(t, order)
	clear(order)
	for _, tc := range []struct {
		rank AttributeRanking
		want int32
	}{{first, 7}, {second, 8}, {first, 7}} {
		p, _ := corridorPlanner(t, offerRoads())
		if err := opt(p); err != nil {
			t.Fatal(err)
		}
		setTestCap(t, p, len(all))
		p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{all, all}}
		var got []int32
		view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
			for _, offer := range offers {
				for _, s := range offer.Stops {
					got = append(got, s.ZoneIDs()...)
				}
			}
			return nil
		}}
		if err := p.PresentRankedRecommendations(t.Context(), req, nil, evaluate, tc.rank, view); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []int32{tc.want}) {
			t.Fatalf("offered %v, want zone %d", got, tc.want)
		}
	}
}

func TestRankingRejectsInvalidInputs(t *testing.T) {
	t.Parallel()
	order := []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3}
	weights := make([]float64, len(order))
	for i := range weights {
		weights[i] = float64(len(order)-i) + 1
	}
	reject := func(ids []int16, w []float64, base float64, origin string) {
		t.Helper()
		if _, err := NewAttributeRanking(ids, w, base, origin); err == nil {
			t.Fatal("invalid ranking accepted")
		}
	}
	reject(order[1:], weights[1:], 1, "test")
	reject(order, weights[1:], 1, "test")
	reject(order, weights, 1, " ")
	reject(order, weights, 0, "test")
	reject(order, weights, math.NaN(), "test")
	reject(order, weights, math.Inf(1), "test")
	for _, bad := range []float64{math.NaN(), math.Inf(1), 0, -1, weights[0], weights[0] + 1, 1} {
		w := slices.Clone(weights)
		w[1] = bad
		reject(order, w, 1, "test")
	}
	for _, bad := range []int16{order[0], -1, 0, 1234} {
		ids := slices.Clone(order)
		ids[1] = bad
		reject(ids, weights, 1, "test")
	}
}

func TestRankingUsesPromotedMetadata(t *testing.T) {
	t.Parallel()
	r := fixtureRanking(t, []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3})
	bridge, unknown := int16(8), int16(1234)
	repo := &promotionCopy{sets: [][]corridor.Zone{
		{{ID: 1}, {ID: 2, TypeID: &bridge}, {ID: 3, TypeID: &unknown}, {ID: 4}, {ID: 5, TypeID: &bridge}},
		{{ID: 4, TypeID: &bridge}, {ID: 5, TypeID: &unknown}},
		{{ID: 4}, {ID: 5, TypeID: &bridge}},
	}}
	source := &rankedCopy{repo: repo, types: make(map[int32]*int16), conflicts: make(map[int32]bool)}
	for range repo.sets {
		if _, err := source.ZonesInCorridor(t.Context(), nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	value := r.preferences.ZoneValue(source.types, r.ordinary)
	bridge = 9
	for _, id := range []int32{3, 4, 5, 6} {
		if _, err := value(id); err == nil {
			t.Errorf("scored missing, conflicting or unknown zone %d", id)
		}
	}
	shared := Alternative{Stops: []Stop{{Zone: 1, additional: &walkCaptures{ids: []int32{2}}}}}
	got, err := shared.TurfValue(value)
	if err != nil || got != r.ordinary+r.preferences[8] {
		t.Fatalf("shared value %v, %v", got, err)
	}
}

func TestRankedPresentationConflictingLegs(t *testing.T) {
	t.Parallel()
	req, opt, limit := offerFixture(t, "1")
	req.Intermediates = []Point{shops}
	req.Destination = home
	rank := fixtureRanking(t, []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3})
	bridge, holy := int16(8), int16(9)
	for _, tc := range []struct {
		first, second      *int16
		unscored, conflict bool
	}{
		{nil, &bridge, false, true}, {&bridge, nil, false, true}, {&holy, &bridge, false, true},
		{nil, nil, false, false}, {&bridge, new(bridge), false, false}, {nil, &bridge, true, false},
	} {
		engine := routeBatch{&network{}, func(from, to Point) []Route {
			return []Route{{Edges: lineOf(from, to, []int64{7}), Duration: limit}}
		}}
		p, _ := corridorPlanner(t, engine)
		setTestCap(t, p, 1)
		if err := opt(p); err != nil {
			t.Fatal(err)
		}
		p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{
			{{ID: 7, TypeID: tc.first}}, {{ID: 7, TypeID: tc.second}},
		}}
		evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
			if tc.unscored {
				return nil, nil
			}
			return admittedFixture(b, []Stop{{At: shops, Zone: 7, Time: limit}}), nil
		}
		shown := false
		view := RecommendationView{Show: func(context.Context, []PresentedAlternative, string) error { shown = true; return nil }}
		err := p.PresentRankedRecommendations(t.Context(), req, nil, evaluate, rank, view)
		if (err != nil) != tc.conflict || shown == tc.conflict {
			t.Errorf("%+v: shown=%t error=%v", tc, shown, err)
		}
	}
}
