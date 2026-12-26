package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-048 / #382. Neither shared walks nor repeated visits change attribution.
func TestStretchGain(t *testing.T) {
	t.Parallel()
	first := Alternative{Stops: []Stop{{Zone: 7}}}
	second := Alternative{Stops: []Stop{{Zone: 8}}}
	both := Alternative{Stops: []Stop{{Zone: 8, additional: &walkCaptures{ids: []int32{7}}}}}
	combo := Alternative{Stretch: true, Stops: both.Stops}
	extra := Alternative{Stretch: true, Stops: []Stop{{Zone: 7, additional: &walkCaptures{ids: []int32{10, 9}}}, {Zone: 10}, {Zone: 11}}}
	for _, tc := range []struct {
		offers []Alternative
		want   []int32
	}{
		{[]Alternative{extra, first, second}, []int32{10, 9}},
		{[]Alternative{combo, first, second}, []int32{8, 7}},
		{[]Alternative{combo, both}, nil},
		{[]Alternative{combo}, nil},
	} {
		explainStretch(tc.offers, map[int32]bool{7: true, 8: true, 9: true, 10: true, 11: false})
		if got := tc.offers[0].Gain; !slices.Equal(got, tc.want) {
			t.Fatalf("gain %v, want %v", got, tc.want)
		}
	}
}

// FR-047. The first road is over the ceiling. Of the two survivors
// one exactly meets the request, the other only exceeds it because
// of the road deviation. Neither order nor stop time identifies it.
func TestStretchDisclosureFollowsSurvivingRoad(t *testing.T) {
	t.Parallel()
	req, opt, ceiling := offerFixture(t, MaxCeilingMultiplier)
	_, _, limit := offerFixture(t, "1")
	if ceiling <= limit {
		t.Skip("configured policy has no stretch band")
	}
	for _, reverse := range []bool{false, true} {
		engine := routeBatch{&network{}, func(from, to Point) []Route {
			roads := []Route{
				{Edges: lineOf(from, to, []int64{9}), Duration: limit},
				{Edges: lineOf(from, to, []int64{7}), Duration: limit},
				{Edges: lineOf(from, to, []int64{8}), Duration: ceiling},
			}
			if reverse {
				roads[1], roads[2] = roads[2], roads[1]
			}
			return roads
		}}
		p, _ := corridorPlanner(t, engine)
		setTestCap(t, p, 3)
		if err := opt(p); err != nil {
			t.Fatal(err)
		}
		all := []corridor.Zone{{ID: 7}, {ID: 8}, {ID: 9}}
		p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{all, all, all}}
		evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
			id := int32(b.road.Route.Legs[0].Edges[0].WayID)
			cost := limit
			if id == 9 {
				cost = ceiling + limit
			}
			return admittedFixture(b, []Stop{{At: shops, Zone: id, Time: cost}}), nil
		}
		var out bytes.Buffer
		err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(id int32) (float64, error) { return float64(id), nil }, RecommendationView{Show: WriteStopNotices(&out)})
		if err != nil {
			t.Fatal(err)
		}
		var report struct {
			Routes    [][]struct{ Zone int32 }
			RouteInfo []struct {
				AdditionalTimeSeconds string
				Stretch               *bool
				Gain                  []int32
			}
		}
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Routes) != 2 || len(report.RouteInfo) != len(report.Routes) {
			t.Fatalf("missing route information: %s", &out)
		}
		for i, visits := range report.Routes {
			stretch := report.RouteInfo[i].Stretch
			wantTime := limit
			var want []int32
			if len(visits) > 0 && visits[0].Zone == 8 {
				want = []int32{8}
				wantTime = ceiling
			}
			seconds, ok := new(big.Rat).SetString(report.RouteInfo[i].AdditionalTimeSeconds)
			if !ok || seconds.Cmp(big.NewRat(int64(wantTime), int64(time.Second))) != 0 {
				t.Fatalf("wrong journey total: %s", &out)
			}
			if !slices.Equal(report.RouteInfo[i].Gain, want) {
				t.Fatalf("incorrect stretch gain: %s", &out)
			}
			if len(visits) != 1 || visits[0].Zone == 9 || stretch == nil || *stretch != (visits[0].Zone == 8) {
				t.Fatalf("incorrect stretch disclosure: %s", &out)
			}
		}
	}
}
