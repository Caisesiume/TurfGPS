package planner

import (
	"context"
	"errors"
	"math"
	"math/big"
	"slices"
	"testing"
	"time"
)

// The last affordable tick is derived from the active policy, including
// when the deployment is stricter than the maximum.
func offerFixture(t *testing.T, factor string) (Request, Option, time.Duration) {
	t.Helper()
	req := Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "137")}
	multiplier := testMultiplier(t, factor)
	b, err := newTimeBudget(req.AdditionalTimeLimit, multiplier)
	if err != nil {
		t.Fatal(err)
	}
	last := new(big.Int).Quo(b.ceiling.Num(), b.ceiling.Denom())
	return req, WithCeilingMultiplier(multiplier), time.Duration(last.Int64())
}

func offerRoads() routeBatch {
	return routeBatch{&network{}, func(from, to Point) []Route {
		return []Route{
			{Edges: lineOf(from, to, []int64{7}), Duration: time.Hour},
			{Edges: lineOf(from, to, []int64{8}), Duration: time.Hour},
		}
	}}
}

func captureOnRoad(first, second time.Duration) OnRouteStops {
	return func(_ context.Context, base Journey) ([]Stop, error) {
		zone := base.Legs[0].Edges[0].WayID
		cost := first
		if zone == 8 {
			cost = second
		}
		return []Stop{{At: shops, Zone: int32(zone), Time: cost}}, nil
	}
}

// FR-017. Distinct roads and captures, no stretch available. The ordinary
// routes tie. When present, the preferred capture costs more, so neither
// alternative beats the other. No classification or ranking is required.
func TestRecommendWithoutOtherKinds(t *testing.T) {
	t.Parallel()
	req, opt, limit := offerFixture(t, "1")
	attribute := int16(21)
	prefs := AttributePreferences{attribute: math.Pi}
	for _, tc := range []struct {
		name       string
		secondType *int16
		secondCost time.Duration
	}{
		{"ordinary only", nil, time.Second},
		{"ordinary and preferred", &attribute, limit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := plannerOn(t, offerRoads(), &tableFake{}, opt)
			value := prefs.ZoneValue(map[int32]*int16{7: nil, 8: tc.secondType}, math.Ln2)
			got, err := p.Recommend(t.Context(), req, captureOnRoad(time.Second, tc.secondCost), value)
			if err != nil {
				t.Fatal(err)
			}
			for _, zone := range []int32{7, 8} {
				if !slices.ContainsFunc(got, func(a Alternative) bool {
					return slices.Equal(a.Captured(), []int32{zone})
				}) {
					t.Errorf("missing route capturing zone %d", zone)
				}
			}
		})
	}
}

// FR-010. At equal checked cost the preferred capture is worth just
// more than all the ordinary captures together. Only membership matters.
func TestRecommendKeepsValueOverCount(t *testing.T) {
	t.Parallel()
	req, opt, cost := offerFixture(t, "1")
	attribute := int16(21)
	ordinary := []int32{8, 9}
	types := map[int32]*int16{7: &attribute}
	var combined float64
	for _, id := range ordinary {
		types[id] = nil
		combined += math.Ln2
	}
	prefs := AttributePreferences{attribute: math.Nextafter(combined, math.Inf(1))}
	value := prefs.ZoneValue(types, math.Ln2)
	selectStops := func(_ context.Context, road Journey) ([]Stop, error) {
		if road.Legs[0].Edges[0].WayID == 7 {
			return []Stop{{At: shops, Zone: 7, Time: cost}}, nil
		}
		return []Stop{{At: shops, Zone: ordinary[0], additional: &walkCaptures{ids: ordinary[1:]}, Time: cost}}, nil
	}
	for _, reverse := range []bool{false, true} {
		roads := offerRoads()
		if reverse {
			options := roads.options
			roads.options = func(from, to Point) []Route {
				routes := options(from, to)
				slices.Reverse(routes)
				return routes
			}
		}
		p := plannerOn(t, roads, &tableFake{}, opt)
		scored := make(map[int32]bool)
		offered, err := p.Recommend(t.Context(), req, selectStops, func(id int32) (float64, error) {
			scored[id] = true
			return value(id)
		})
		if err != nil {
			t.Fatal(err)
		}
		for id := range types {
			if !scored[id] {
				t.Fatalf("capture %d never entered the comparison", id)
			}
		}
		if !slices.ContainsFunc(offered, func(a Alternative) bool {
			return slices.Equal(a.Captured(), []int32{7})
		}) {
			t.Fatalf("preferred capture missing (reversed roads %v)", reverse)
		}
	}
}

// #50 AC1, AC2. The most valuable capture is a tick too expensive.
// It must never enter a comparison with an affordable capture.
func TestRecommendCeilingBeforeValue(t *testing.T) {
	t.Parallel()
	for _, factor := range []string{"0.99", "1", MaxCeilingMultiplier} {
		req, opt, last := offerFixture(t, factor)
		p := plannerOn(t, offerRoads(), &tableFake{}, opt)
		rare := int16(9)
		value := AttributePreferences{rare: 99}.ZoneValue(map[int32]*int16{7: &rare, 8: nil}, 1)
		var priced []int32
		got, err := p.Recommend(t.Context(), req, captureOnRoad(last+time.Nanosecond, last), func(zone int32) (float64, error) {
			priced = append(priced, zone)
			return value(zone)
		})
		if err != nil || len(got) != 1 || !slices.Equal(got[0].Captured(), []int32{8}) || got[0].Stops[0].Time != last {
			t.Fatalf("want only the affordable route at the boundary, got %+v, %v", got, err)
		}
		if !slices.Contains(priced, int32(8)) || slices.Contains(priced, int32(7)) {
			t.Errorf("scored zones %v", priced)
		}
	}
}

// #50 AC3. No fallback even when nothing else survives.
func TestRecommendEmptyWhenAllExceed(t *testing.T) {
	t.Parallel()
	req, opt, last := offerFixture(t, MaxCeilingMultiplier)
	p := plannerOn(t, offerRoads(), &tableFake{}, opt)
	got, err := p.Recommend(t.Context(), req, captureOnRoad(last+time.Nanosecond, last+time.Second), func(int32) (float64, error) {
		t.Fatal("priced an ineligible capture")
		return 0, nil
	})
	if err != nil || len(got) != 0 {
		t.Fatalf("expected empty recommendations, got %+v, %v", got, err)
	}
}

// #50 AC4. One checked road stays available. A faster answer for the other
// crosses a marking. The accepted reroute alone spends the remaining time.
func TestRecommendUsesAvoidedAnswer(t *testing.T) {
	t.Parallel()
	req, opt, last := offerFixture(t, MaxCeilingMultiplier)
	direct := time.Hour
	retry := &avoidedScript{answers: []timedWays{{ways: []int64{1, 4, 3}, took: direct + last}}}
	roads := routeBatch{retry, func(from, to Point) []Route {
		return []Route{
			{Edges: lineOf(from, to, []int64{1, 2, 3}), Duration: direct},
			{Edges: lineOf(from, to, []int64{1, markedWay, 3}), Duration: direct},
		}
	}}
	p := plannerOn(t, roads, &tableFake{marked: map[int64]bool{markedWay: true}}, AvoidUpTo(1), opt)
	var seen []int64
	got, err := p.Recommend(t.Context(), req, func(_ context.Context, base Journey) ([]Stop, error) {
		leg := base.Legs[0]
		way := leg.Edges[1].WayID
		seen = append(seen, way)
		if way == 4 && leg.Duration != direct+last {
			t.Error("wrong time for avoided leg")
		}
		return []Stop{{At: shops, Zone: int32(way), Time: time.Nanosecond}}, nil
	}, func(id int32) (float64, error) { return float64(id), nil })
	if err != nil || retry.n != 1 || !slices.Equal(seen, []int64{2, 4}) || len(got) != 1 || !slices.Equal(got[0].Captured(), []int32{2}) {
		t.Fatalf("checked %v, retries %d, offered %+v, err %v", seen, retry.n, got, err)
	}
}

func TestRecommendComparesAffordableWholeCosts(t *testing.T) {
	t.Parallel()
	req, opt, _ := offerFixture(t, MaxCeilingMultiplier)
	p := plannerOn(t, baselineBatch(), &tableFake{}, opt)
	// The cheaper stop on the slower road still costs more overall.
	got, err := p.Recommend(t.Context(), req, func(_ context.Context, j Journey) ([]Stop, error) {
		way := j.Legs[0].Edges[0].WayID
		d := time.Second
		if way == 2 {
			d++
		}
		return []Stop{{At: shops, Zone: int32(way), Time: d}}, nil
	}, func(int32) (float64, error) { return 1, nil })
	if err != nil || len(got) != 1 || !slices.Equal(got[0].Captured(), []int32{2}) {
		t.Fatalf("want only the fastest road with equal value, got %+v, %v", got, err)
	}
}

func TestRecommendPreservesFastestReferenceAndRejectsErrors(t *testing.T) {
	t.Parallel()
	req, opt, last := offerFixture(t, MaxCeilingMultiplier)
	p := plannerOn(t, baselineBatch(), &tableFake{}, opt)
	// The fastest road's own stops exceed the ceiling. Removing it must
	// never restart the budget on either slower road.
	got, err := p.Recommend(t.Context(), req, func(_ context.Context, j Journey) ([]Stop, error) {
		cost := last
		if j.Legs[0].Edges[0].WayID == 2 {
			cost++
		}
		return []Stop{{At: shops, Zone: 7, Time: cost}}, nil
	}, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("reference changed: %+v, %v", got, err)
	}
	failed := errors.New("no zone data")
	p = plannerOn(t, offerRoads(), &tableFake{}, opt)
	got, err = p.Recommend(t.Context(), req, captureOnRoad(last, last), func(id int32) (float64, error) {
		if id == 8 {
			return 0, failed
		}
		return 1, nil
	})
	if !errors.Is(err, failed) || got != nil {
		t.Fatalf("partial result: %+v, %v", got, err)
	}
}
