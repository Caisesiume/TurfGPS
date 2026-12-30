//go:build postgis

package accessstore

import (
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestParkingTracePostGIS(t *testing.T) {
	ctx := t.Context()
	pool := warnedTraceDatabase(t)
	_, err := pool.Exec(ctx, `
CREATE TEMP TABLE run_node(id bigint PRIMARY KEY, lon double precision, lat double precision) ON COMMIT DROP;
CREATE TEMP TABLE run_road(id bigint PRIMARY KEY, nodes bigint[]) ON COMMIT DROP;
INSERT INTO run_node VALUES (1,0,0),(2,1,0);
INSERT INTO run_road VALUES (7,'{1,2}');
INSERT INTO public.access_way(way_id,nodes,access,geom)
VALUES (7,'{1,2}','private','SRID=4326;LINESTRING(0 0,1 0)');
INSERT INTO public.osm_extract_load
 (extract_sha256,way_features,way_rows,barrier_features,barrier_rows,barrier_way_rows,
  way_exit_rows,area_features,area_rows,current,classification_revision,site_member_rows)
VALUES (repeat('a',64),1,1,0,0,0,0,0,0,true,'RD-088',0);
SELECT public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;
INSERT INTO public.parking_area(load_id,osm_type,osm_id,geom)
SELECT id,'r',41,ST_Multi(ST_GeomFromText(
 'POLYGON((0 -1,1 -1,1 1,0 1,0 -1),(.375 -.5,.375 .5,.625 .5,.625 -.5,.375 -.5))',4326))
FROM public.osm_extract_load WHERE current;
INSERT INTO public.parking_publication(load_id,area_rows)
SELECT id,1 FROM public.osm_extract_load WHERE current;`)
	if err != nil {
		t.Fatal(err)
	}
	store, err := New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	load, err := store.CurrentLoad(ctx)
	if err != nil {
		t.Fatal(err)
	}
	leg := func(a, b float64) planner.Leg {
		e := traceEdge(a, b)
		return planner.Leg{Warned: true, Marked: []planner.Marked{{Kind: "way", OSMType: "w", OSMID: 7, To: 1}}, Shape: e.Shape, Edges: []planner.Edge{e}}
	}
	base := leg(.125, .875)
	legs := []planner.Leg{leg(.125, .25), leg(.25, .5), leg(.5, .875)}
	got, err := store.ParkingTrace(ctx, load, base, legs)
	if err != nil {
		t.Fatal(err)
	}
	atoms := collectDrive(t, got, 0)
	if got.Load() != load || !slices.Equal(slices.Collect(got.AtStop(0)), []ParkingOutline{{"r", 41}}) || len(slices.Collect(got.AtStop(1))) != 0 || len(atoms) != 5 || atoms[0].To != .25 || atoms[2].To != .5 {
		t.Fatalf("unexpected partition %+v", got)
	}
	for i, a := range atoms {
		if (len(slices.Collect(a.Within())) > 0) != (i < 2 || i == 4) {
			t.Fatalf("hole at %d: %+v", i, a)
		}
	}
	// Both engine legs agree, and both project to the same source cut.
	// Neither proves the off-line position is that cut.
	legs[0].Shape[1].Latitude = config.NodeDisplacementDegrees / 2
	legs[1].Shape[0] = legs[0].Shape[1]
	traces, err := store.WarnedTrace(ctx, load, [][]planner.Edge{base.Edges, legs[0].Edges, legs[1].Edges, legs[2].Edges})
	if err != nil || traces[1][0].To != .25 || traces[2][0].From != .25 {
		t.Fatalf("projection premise: %v %v", traces, err)
	}
	if _, err := store.ParkingTrace(ctx, load, base, legs); !errors.Is(err, ErrUnchecked) {
		t.Fatalf("off-source stop: %v", err)
	}
}
