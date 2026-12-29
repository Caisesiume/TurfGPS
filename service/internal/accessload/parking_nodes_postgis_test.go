//go:build postgis

package accessload

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const parkingID276 int64 = 1<<53 + 1

func parkingFixture276() constructed {
	// The site names w7 but not n7. Its permissive node shares the
	// coordinates of n6, which is on a different road.
	e := publication303("private", 7, 103)
	e.nodes[5].lat, e.nodes[5].lon = 57.1051234, 11.7074321
	e.nodes[6].tags = map[string]string{"amenity": "parking"}
	e.nodes[7].tags = map[string]string{"amenity": "parking", "access": "customers"}
	e.nodes = append(e.nodes, osmNode{id: parkingID276, lat: e.nodes[5].lat, lon: e.nodes[5].lon,
		tags: map[string]string{"amenity": "parking", "access": "permissive"}})
	e.rels[0].nodes = []int64{parkingID276}
	e.ways = []osmWay{
		{id: 7, nodes: []int64{1, 2, 3, 4, 1}, tags: map[string]string{"amenity": "parking"}},
		{id: 101, nodes: []int64{5, parkingID276, 7, 8}, tags: map[string]string{"highway": "service", "maxspeed": "30"}},
		{id: 102, nodes: []int64{5, 6}, tags: map[string]string{"highway": "service", "maxspeed": "30"}},
		{id: 103, nodes: []int64{7, 9}, tags: map[string]string{"highway": "service", "maxspeed": "30"}},
		{id: 104, nodes: []int64{7, 10}, tags: map[string]string{"highway": "service"}},
		{id: 105, nodes: []int64{7, 5}, tags: map[string]string{"highway": "residential", "maxspeed": "30", "stopping": "no"}},
	}
	return e
}

func TestParkingSitePBF276(t *testing.T) {
	var stops roadBatch
	ex, err := readFile(parkingFixture276().write(t), nil, stops.rememberParking, stops.add)
	if err != nil {
		t.Fatal(err)
	}
	want := []parkingNode{
		{ID: parkingID276, Latitude: 57.1051234, Longitude: 11.7074321},
		{ID: 7, Latitude: 57.105, Longitude: 11.712},
		{ID: 8, Latitude: 57.105, Longitude: 11.717, Restricted: true},
	}
	if len(stops.rows) != 5 || stops.rows[0][0] != int64(101) || !slices.Equal(stops.rows[0][2].([]parkingNode), want) ||
		stops.rows[1][0] != int64(102) || len(stops.rows[1][2].([]parkingNode)) != 0 ||
		stops.rows[3][0] != int64(104) || !slices.Equal(stops.rows[3][2].([]parkingNode), want[1:2]) {
		t.Fatalf("shared parking nodes: %+v", stops.rows)
	}
	if len(ex.SiteMembers) != 3 || !siteMember303(t, ex, 3030, 'n', parkingID276).Parking ||
		!siteMember303(t, ex, 3030, 'w', 7).Parking || siteMember303(t, ex, 3030, 'w', 103).Parking {
		t.Fatalf("typed membership: %+v", ex.SiteMembers)
	}
}

func TestParkingNodePublication276(t *testing.T) {
	ctx := t.Context()
	pool := migratedScratch(t, "turfgps_parking_nodes_276")
	store, err := accessstore.New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := parkingFixture276()
	path := e.write(t)
	margin := &SkipMargin{Origin: "fixture"}
	publish := func(path string) planner.AccessLoad {
		t.Helper()
		rec, err := LoadFile(ctx, pool, path, margin, nil)
		if err != nil {
			t.Fatal(err)
		}
		load, err := store.CurrentLoad(ctx)
		if err != nil || load.ID != rec.ID || load.SHA256 != rec.SHA256 || rec.StoppingWays != 5 {
			t.Fatalf("publication %+v, %+v, %v", rec, load, err)
		}
		return load
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	check := func(load planner.AccessLoad, member bool) {
		t.Helper()
		for _, tc := range []struct {
			typ  string
			id   int64
			want bool
		}{
			{"n", parkingID276, member}, {"n", 7, false}, {"w", 7, true}, {"r", 7, false}, {"w", 103, false}, {"n", 8, false},
		} {
			got, err := store.ParkingSite(ctx, load, tc.typ, tc.id)
			if err != nil || got != tc.want {
				t.Errorf("%s/%d: got %t, %v, want %t", tc.typ, tc.id, got, err, tc.want)
			}
		}
		free := planner.ParkingNode{ID: 7, At: planner.Point{Latitude: 57.105, Longitude: 11.712}, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}
		restricted := free
		restricted.Restriction = planner.RestrictionRecorded
		for id, want := range map[int64][]planner.ParkingNode{
			101: {
				{ID: parkingID276, At: planner.Point{Latitude: 57.1051234, Longitude: 11.7074321}, Restriction: planner.NoRestrictionRecorded, SiteChecked: true, NamedByMarkedSite: member},
				free,
				{ID: 8, At: planner.Point{Latitude: 57.105, Longitude: 11.717}, Restriction: planner.RestrictionRecorded, SiteChecked: true},
			},
			102: {}, 103: {restricted}, 104: {free}, 105: {restricted},
		} {
			way, err := store.StoppingWay(ctx, load, id)
			if err != nil || way.ID != id || (way.ParkingNodes == nil) != (want == nil) || !slices.Equal(way.ParkingNodes, want) {
				t.Errorf("way %d: got %#v, %v, want %#v", id, way.ParkingNodes, err, want)
			}
		}
	}
	reject := func(load planner.AccessLoad) {
		t.Helper()
		if got, err := store.ParkingSite(ctx, load, "n", parkingID276); err == nil {
			t.Errorf("unchecked membership returned %t for %+v", got, load)
		}
		if way, err := store.StoppingWay(ctx, load, 101); err == nil {
			t.Errorf("unchecked way returned %+v for %+v", way, load)
		}
	}
	first := publish(path)
	check(first, true)
	reject(planner.AccessLoad{ID: first.ID, SHA256: strings.Repeat("0", 64)})

	// Change membership before forcing a late failure so mixed snapshots are observable.
	e.rels[0].nodes = nil
	changed := e.write(t)
	exec(fmt.Sprintf("ALTER TABLE public.stopping_way ADD CONSTRAINT fail_parking_reload CHECK (load_id=%d)", first.ID))
	if _, err := LoadFile(ctx, pool, changed, margin, nil); err == nil || !strings.Contains(err.Error(), "fail_parking_reload") {
		t.Fatalf("expected insert failure: %v", err)
	}
	check(first, true)
	exec("ALTER TABLE public.stopping_way DROP CONSTRAINT fail_parking_reload")
	second := publish(path)
	if second.ID == first.ID || second.SHA256 != first.SHA256 {
		t.Fatal("expected same-file reload")
	}
	reject(first)
	check(second, true)

	// Losing a restriction bit must not turn it into an implicit false.
	if _, err := pool.Exec(ctx, `UPDATE public.stopping_way SET parking_nodes=parking_nodes #- '{2,restricted}' WHERE way_id=101`); err == nil || !strings.Contains(err.Error(), "stopping_way_parking_nodes_check") {
		t.Fatalf("damaged node: %v", err)
	}
	exec("UPDATE public.stopping_way SET parking_nodes=NULL WHERE way_id=101")
	if way, err := store.StoppingWay(ctx, second, 101); err != nil || way.ParkingNodes != nil || way.ID != 101 || way.Tags["highway"] != "service" {
		t.Fatalf("legacy way: %+v, %v", way, err)
	}
	exec("UPDATE public.osm_extract_load SET site_member_rows=NULL WHERE current")
	reject(second)
	third := publish(changed)
	check(third, false)
	reject(second)
	fourth := publish(path)
	exec("DELETE FROM public.access_site_member WHERE osm_type='n'")
	reject(fourth)
}
