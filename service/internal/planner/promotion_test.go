package planner

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

type promotionCopy struct {
	ZoneCopy
	sets  [][]corridor.Zone
	calls int
}

func (c *promotionCopy) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	set := c.sets[c.calls]
	c.calls++
	return set, nil
}

func promotionFixture(t *testing.T, sets ...[]corridor.Zone) (*Planner, Request) {
	t.Helper()
	p, _ := corridorPlanner(t, baselineBatch())
	p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: sets}
	req := Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "137")}
	return p, req
}

func setTestCap(t *testing.T, p *Planner, n int) {
	t.Helper()
	if err := WithPromotionCap(n, "fixture size")(p); err != nil {
		t.Fatal(err)
	}
}

func TestPromoteCapsEachCheckedRoad(t *testing.T) {
	t.Parallel()
	kind := int16(9)
	zones := []corridor.Zone{{ID: 7}, {ID: 8}, {ID: 9, TypeID: &kind}, {ID: 11}}
	p, req := promotionFixture(t, zones, zones, zones)
	want := []int32{11, 9}
	setTestCap(t, p, len(want))
	calls := 0
	got, err := p.Promote(t.Context(), req, func(_ context.Context, route Journey, available []corridor.Zone, n int) ([]int32, error) {
		calls++
		if n != len(want) || len(available) != len(zones) {
			t.Fatal("shared cap or truncated input")
		}
		// A ranker can reorder its scratch space. It cannot change evidence.
		route.Legs[0].Shape[0] = Point{}
		*available[2].TypeID = 0
		available[3].ID = 0
		return want, nil
	})
	if err != nil || len(got) != len(p.zones.(*promotionCopy).sets) || calls != len(got) {
		t.Fatalf("routes %d, selections %d, err %v", len(got), calls, err)
	}
	for i, a := range got {
		if !a.CapBound || len(a.Zones) != len(want) || a.Route.Legs[0].Edges[0].WayID != int64(i+1) || a.Route.Legs[0].Shape[0] != home {
			t.Fatalf("route %d lost evidence or per-route bound: %+v", i, a)
		}
		for k, z := range a.Zones {
			if z.ID != want[k] {
				t.Errorf("route %d candidate %d is %d", i, k, z.ID)
			}
		}
		if *a.Zones[1].TypeID != 9 {
			t.Fatal("selector changed zone metadata")
		}
	}
}

func TestPromoteRecordsOnlyBindingRoutes(t *testing.T) {
	t.Parallel()
	zones := []corridor.Zone{{ID: 3}, {ID: 5}, {ID: 7}}
	for n := 1; n <= len(zones); n++ {
		p, req := promotionFixture(t, zones, zones[:n], zones[:n-1])
		setTestCap(t, p, n)
		calls := 0
		got, err := p.Promote(t.Context(), req, func(_ context.Context, _ Journey, set []corridor.Zone, count int) ([]int32, error) {
			calls++
			ids := make([]int32, count)
			for i := range ids {
				ids[i] = set[i].ID
			}
			return ids, nil
		})
		if err != nil || len(got) != 3 || calls != min(1, len(zones)-n) {
			t.Fatalf("limit %d: calls %d, err %v", n, calls, err)
		}
		for i, set := range p.zones.(*promotionCopy).sets {
			if got[i].CapBound != (len(set) > n) || !slices.Equal(got[i].Zones, set[:min(n, len(set))]) {
				t.Errorf("wrong promotion on route %d at cap %d: %+v", i, n, got[i])
			}
		}
	}
}

func TestPromoteRejectsInvalidSelectionsWithoutPartialResults(t *testing.T) {
	t.Parallel()
	zones := []corridor.Zone{{ID: 7}, {ID: 8}, {ID: 11}}
	failure := errors.New("ranking failed")
	for _, tc := range []struct {
		name string
		ids  []int32
		err  error
	}{
		{"short", []int32{7}, nil}, {"long", []int32{7, 8, 11}, nil},
		{"duplicate", []int32{7, 7}, nil}, {"outside", []int32{7, 99}, nil},
		{"failure", nil, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, req := promotionFixture(t, zones[:1], zones, zones)
			setTestCap(t, p, len(zones)-1)
			got, err := p.Promote(t.Context(), req, func(context.Context, Journey, []corridor.Zone, int) ([]int32, error) { return tc.ids, tc.err })
			if got != nil || err == nil || (tc.err != nil && !errors.Is(err, tc.err)) {
				t.Fatalf("partial result %+v, %v", got, err)
			}
		})
	}
}

func TestPromoteCancelDuringSelection(t *testing.T) {
	t.Parallel()
	zones := []corridor.Zone{{ID: 7}, {ID: 8}}
	p, req := promotionFixture(t, zones[:1], zones, zones)
	setTestCap(t, p, len(zones)-1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got, err := p.Promote(ctx, req, func(context.Context, Journey, []corridor.Zone, int) ([]int32, error) {
		cancel()
		return []int32{7}, nil
	})
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("returned a partial result on cancellation: %+v, %v", got, err)
	}
}

func TestPromoteNeverAssumesCapOrRank(t *testing.T) {
	t.Parallel()
	zones := []corridor.Zone{{ID: 7}, {ID: 8}}
	p, req := promotionFixture(t, zones, zones, zones)
	if got, err := p.Promote(t.Context(), req, nil); got != nil || err == nil || p.zones.(*promotionCopy).calls != 0 {
		t.Fatal("missing policy did not stop lookup")
	}
	setTestCap(t, p, len(zones)-1)
	if got, err := p.Promote(t.Context(), req, nil); got != nil || err == nil {
		t.Fatal("assumed ranking")
	}
	p, req = promotionFixture(t, zones, zones, zones)
	setTestCap(t, p, len(zones))
	if got, err := p.Promote(t.Context(), req, nil); err != nil || len(got) != 3 {
		t.Fatal("unnecessary ranking required")
	}
}
