//go:build postgis

package zonestore

import (
	"context"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Keep the road fixed while the planner varies the actual Q1 radius.
// The existing Stockholm probes are about 500 and 1500 metres from it.
func TestPlannerCorridorMembership(t *testing.T) {
	pool := openScratch(t)
	loadZones(t, pool, onRoute, nearRoute, offRoute, onSwappedRoute)
	reader, err := NewReader(pool)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := planner.ParseCorridor("220", "1750", "8", "Stockholm query probes")
	if err != nil {
		t.Fatal(err)
	}
	road := probeRoad{}
	p, err := planner.New(road, reader, road, road, planner.EndsWithin(0), planner.WithCorridor(policy))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		seconds string
		width   float64
		zones   []corridor.Zone
	}{
		{"7", 220, []corridor.Zone{onRoute}},
		{"90", 720, []corridor.Zone{onRoute, nearRoute}},
		{"235", 1750, []corridor.Zone{onRoute, nearRoute, offRoute}},
	} {
		limit, err := planner.ParseTimeLimit(tc.seconds)
		if err != nil {
			t.Fatal(err)
		}
		req := planner.Request{Origin: planner.Point(route[0]), Destination: planner.Point(route[1]), AdditionalTimeLimit: limit}
		got, err := p.Corridors(t.Context(), req)
		if err != nil || len(got) != 1 || got[0].HalfWidthsMetres[0] != tc.width {
			t.Fatalf("%s seconds: got %+v, %v", tc.seconds, got, err)
		}
		assertZones(t, tc.seconds+" spare seconds", got[0].Zones, tc.zones...)
	}
}

type probeRoad struct{}

func (probeRoad) Route(_ context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	if len(avoid) > 0 {
		return planner.Route{}, planner.ErrNoRoute
	}
	edge := planner.Edge{WayID: 7, Shape: []planner.Point{from, to}}
	return planner.Route{Edges: []planner.Edge{edge}, Duration: 8 * time.Minute}, nil
}

func (probeRoad) ExtractSHA256(context.Context) (string, error) { return "probe", nil }
func (probeRoad) CurrentLoad(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: 7, SHA256: "probe"}, nil
}
func (probeRoad) Crossings(context.Context, []planner.Edge) ([]planner.Crossing, error) {
	return nil, nil
}
func (probeRoad) Run(context.Context, []planner.Edge) (planner.RunMeasure, error) {
	return planner.RunMeasure{}, planner.ErrNoLeastRun
}
