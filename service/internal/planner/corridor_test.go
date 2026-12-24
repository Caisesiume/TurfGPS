package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

type corridorCopy struct {
	ZoneCopy
	shapes [][]corridor.Point
	widths []float64
	failAt int
}

var errCorridorRead = errors.New("zone query failed")

func (c *corridorCopy) ZonesInCorridor(_ context.Context, shape []corridor.Point, width float64) ([]corridor.Zone, error) {
	c.shapes = append(c.shapes, shape)
	c.widths = append(c.widths, width)
	if len(c.widths) == c.failAt {
		return nil, errCorridorRead
	}
	return []corridor.Zone{{ID: 7}, {ID: int32(20 + len(c.widths))}}, nil
}

func corridorPlanner(t *testing.T, engine RoutingProvider) (*Planner, *corridorCopy) {
	t.Helper()
	cfg, err := ParseCorridor("16", "840", "4", "test measurements")
	if err != nil {
		t.Fatal(err)
	}
	p := plannerOn(t, engine, &tableFake{}, WithCorridor(cfg))
	store := &corridorCopy{ZoneCopy: copyHeld}
	p.zones = store
	return p, store
}

func TestCorridorsUseFastestCheckedRoad(t *testing.T) {
	t.Parallel()
	// The quickest engine answer is second. The first uses up the allowance.
	p, store := corridorPlanner(t, baselineBatch())
	req := Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "180.125")}
	got, err := p.Corridors(t.Context(), req)
	want := []float64{16, 720.5, 240.5}
	if err != nil || len(got) != len(want) || !slices.Equal(store.widths, want) {
		t.Fatalf("queried %v, want %v: %v", store.widths, want, err)
	}
	for i, set := range got {
		leg := set.Route.Legs[0]
		if leg.Edges[0].WayID != int64(i+1) || !set.Route.ZoneDataStale ||
			len(set.Zones) != 2 || set.Zones[1].ID != int32(21+i) ||
			!slices.Equal(set.HalfWidthsMetres, want[i:i+1]) {
			t.Fatalf("route %d lost checked evidence or zones: %+v", i, set)
		}
		if len(store.shapes[i]) != len(leg.Shape) {
			t.Fatal("lost route vertices")
		}
		for k, pt := range leg.Shape {
			if store.shapes[i][k] != corridor.Point(pt) {
				t.Fatalf("wrong shape for road %d", i)
			}
		}
	}
}

func TestCorridorsShareSpareTimeAcrossCheckedLegs(t *testing.T) {
	t.Parallel()
	engine := routeBatch{&network{}, func(from, to Point) []Route {
		if from == shops {
			return []Route{{Edges: lineOf(from, to, []int64{8}), Duration: 90 * time.Second}}
		}
		return []Route{
			{Edges: lineOf(from, to, []int64{6}), Duration: 30 * time.Second},
			{Edges: lineOf(from, to, []int64{7}), Duration: 90 * time.Second},
		}
	}}
	p, store := corridorPlanner(t, engine)
	req := Request{Origin: home, Intermediates: []Point{shops}, Destination: home, AdditionalTimeLimit: testLimit(t, "120")}
	got, err := p.Corridors(t.Context(), req)
	want := []float64{120, 360, 120, 120}
	if err != nil || len(got) != 2 || !slices.Equal(store.widths, want) {
		t.Fatalf("queried %v, want %v: %v", store.widths, want, err)
	}
	for i, set := range got {
		if !slices.Equal(set.HalfWidthsMetres, want[2*i:2*i+2]) || len(set.Zones) != 3 {
			t.Fatalf("route %d: want union across both legs, got %+v", i, set)
		}
	}
}

func TestCorridorsBoundExactAllowance(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		seconds string
		want    float64
	}{
		{"0." + strings.Repeat("0", 420) + "9", 16},
		{"17.999999999999999999999999", math.Nextafter(72, 0)},
		{"18", 72},
		{"18.000000000000000000000001", 72},
		{strings.Repeat("9", 420), 840},
	} {
		p, store := corridorPlanner(t, baselineBatch())
		_, err := p.Corridors(t.Context(), Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, tc.seconds)})
		if err != nil || len(store.widths) != 3 || store.widths[1] != tc.want {
			t.Errorf("%s seconds: queried %v, want %v on fastest route: %v", tc.seconds, store.widths, tc.want, err)
		}
	}
}

func TestCorridorsFailWithoutPartialResults(t *testing.T) {
	t.Parallel()
	req := Request{Origin: home, Destination: shops}
	p, store := corridorPlanner(t, baselineBatch())
	if got, err := p.Corridors(t.Context(), req); err == nil || got != nil || len(store.widths) != 0 {
		t.Fatal("accepted absent limit")
	}
	req.AdditionalTimeLimit = testLimit(t, "53")
	if got, err := plannerOn(t, baselineBatch(), &tableFake{}).Corridors(t.Context(), req); err == nil || got != nil {
		t.Fatal("accepted absent policy")
	}
	store.failAt = 2
	if got, err := p.Corridors(t.Context(), req); !errors.Is(err, errCorridorRead) || got != nil {
		t.Fatalf("partial results: %v, %v", got, err)
	}
	p, store = corridorPlanner(t, routeBatch{&network{}, func(from, to Point) []Route {
		return []Route{{Edges: lineOf(from, to, []int64{7}), Duration: math.MaxInt64}}
	}})
	req.Intermediates = []Point{shops}
	req.Destination = home
	if got, err := p.Corridors(t.Context(), req); !errors.Is(err, ErrDurationOverflow) || got != nil || len(store.widths) != 0 {
		t.Fatalf("overflow: %v, %v", got, err)
	}
}

func TestCorridorPolicyKeepsExactGrowthAndOrigin(t *testing.T) {
	t.Parallel()
	cfg, err := ParseCorridor("8", "143.999999999999999999", "3.999999999999999999", " test record ")
	if err != nil || cfg.origin != "test record" {
		t.Fatalf("policy: %+v, %v", cfg, err)
	}
	spare := positiveDecimal("18")
	if got := cfg.halfWidth(spare, 0, 0); got != 8 {
		t.Errorf("zero duration: %v", got)
	}
	if got := cfg.halfWidth(spare, time.Minute, time.Minute); got != math.Nextafter(72, 0) {
		t.Errorf("rounded growth up: %v", got)
	}
	if got := cfg.halfWidth(positiveDecimal("72"), time.Minute, time.Minute); got != math.Nextafter(144, 0) {
		t.Errorf("rounded cap up: %v", got)
	}
}
