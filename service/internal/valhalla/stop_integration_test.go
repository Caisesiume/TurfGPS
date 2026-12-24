//go:build valhalla

package valhalla

import (
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Case 15 is an isolated road. The feature here is a test input for
// correlation only. This test makes no claim that stopping is permitted.
func TestDrivingStopOnPinnedTiles(t *testing.T) {
	client, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	const way = 9000000000000001302
	pos := planner.StoppingPosition{
		Feature: planner.StopFeature{Kind: planner.MappedPermission, OSMType: "w", OSMID: way, Restriction: planner.NoRestrictionRecorded},
		At:      planner.Point{Latitude: 57.1400109, Longitude: 11.7045},
	}
	stop, err := client.ResolveDrivingStop(t.Context(), pos)
	if err != nil || stop == nil || stop.WayID != way || stop.At == pos.At {
		t.Fatalf("car correlation: %+v, %v", stop, err)
	}
	in, err := client.Route(t.Context(), planner.Point{Latitude: 57.14, Longitude: 11.701}, stop.At, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := client.Route(t.Context(), stop.At, planner.Point{Latitude: 57.14, Longitude: 11.708}, nil)
	if err != nil {
		t.Fatal(err)
	}
	last, first := in.Edges[len(in.Edges)-1], out.Edges[0]
	if last.WayID != way || first.WayID != way || last.Shape[len(last.Shape)-1] != stop.At || first.Shape[0] != stop.At {
		t.Fatalf("resolved %+v disagrees with arrival %+v or departure %+v", stop, last, first)
	}
	pos.Feature.OSMID++
	if got, err := client.ResolveDrivingStop(t.Context(), pos); err != nil || got != nil {
		t.Fatalf("borrowed adjacent way: %+v %v", got, err)
	}
}
