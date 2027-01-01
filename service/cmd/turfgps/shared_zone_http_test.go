package main

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type sharedZoneMap struct{ reportMap }

func (sharedZoneMap) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	return []corridor.Zone{
		{ID: 7, Name: "Garden", Latitude: 59.000081, Longitude: 17.999982, TypeID: new(int16(3))},
		{ID: 8, Name: "Gate", Latitude: 59.000094, Longitude: 18.000021, TypeID: new(int16(6))},
	}, nil
}

func TestSharedZoneRouteInfo(t *testing.T) {
	in := reportInputsWithMap(t, sharedZoneMap{})
	// Exercise an explicit between-zone validator with non-nested walks.
	in.Between = func(_ context.Context, a, b corridor.Zone) (planner.WalkingLeg, error) {
		return planner.WalkingLeg{
			From: planner.Point{Latitude: a.Latitude, Longitude: a.Longitude},
			To:   planner.Point{Latitude: b.Latitude, Longitude: b.Longitude},
			Terrain: planner.TerrainEvidence{
				MappedTerrain: true, KnownSurface: true, KnownBarriers: true, ClearStructures: true,
				KnownLevels: true, ConnectedPath: true, CompleteProfile: true, RoutedDistance: true,
			},
			ReturnVerified: true, BarrierFree: true, LevelsCompatible: true,
			Ways:    []planner.PedestrianWay{{WayID: 2, Checked: true}},
			Profile: []planner.WalkSegment{{Metres: 4, RiseMetres: new(float64)}},
		}, nil
	}
	open := openRecommendations(func(context.Context, planner.Request) (recommendationInputs, error) { return in, nil })
	h := httpapi.NewHandler(nil, httpapi.WithPlanTimeout(time.Second), httpapi.WithRecommendations(open), httpapi.WithReviewLifetime(time.Minute))
	const search = `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},"additional_time_seconds":300}`
	got := reviewPost(t, h, 1)("/recommendations", search, http.StatusOK)
	stops := got.Routes[0]
	if len(stops) != 1 || stops[0].Zone != 7 || !slices.Equal(stops[0].AdditionalZones, []int32{8}) {
		t.Fatalf("want one walk 7 -> 8: %v", stops)
	}
	car := planner.Point{Latitude: 59, Longitude: 18}
	want := []reviewZone{{nil, nil, 7, "Garden", 59.000081, 17.999982, car}, {nil, nil, 8, "Gate", 59.000094, 18.000021, car}}
	if zones := got.RouteInfo[0].Map.Zones; !slices.Equal(zones, want) {
		t.Fatalf("routeInfo[0].map.zones = %v, want %v", zones, want)
	}
}
