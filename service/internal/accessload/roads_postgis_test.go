//go:build postgis

package accessload

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestStoppingPublication(t *testing.T) {
	pool := migratedScratch(t, "turfgps_stopping_publication")
	ctx := t.Context()
	store, err := accessstore.New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	const path = "../valhalla/testdata/goteborg-inom-vallgraven.osm.pbf"
	checkRuns := func(id int64) {
		t.Helper()
		var valid bool
		err := pool.QueryRow(ctx, `SELECT count(*)=1 AND bool_and(load_id=$1 AND revision='RD-106'
   AND part_rows=(SELECT count(*) FROM public.area_run_part WHERE load_id=$1)
   AND unknown_rows=(SELECT count(*) FROM public.area_run_unknown WHERE load_id=$1))
   FROM public.area_run_publication`, id).Scan(&valid)
		if err != nil || !valid {
			t.Fatalf("area run publication for %d: %v, %v", id, valid, err)
		}
	}
	publish := func() planner.AccessLoad {
		t.Helper()
		rec, err := LoadFile(ctx, pool, path, &SkipMargin{Origin: "fixture"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		load, err := store.CurrentLoad(ctx)
		if err != nil || load.ID != rec.ID || load.SHA256 != rec.SHA256 || rec.StoppingWays == 0 || rec.PedestrianWays <= rec.StoppingWays {
			t.Fatalf("publication %+v, %+v, %v", load, rec, err)
		}
		checkRuns(rec.ID)
		return load
	}
	first := publish()
	// A degree east at 60 N followed by a degree north. Distinct axes
	// and lengths catch swapped coordinates, planar units and lost order.
	a, b, c := planner.Point{Latitude: 60}, planner.Point{Latitude: 60, Longitude: 1}, planner.Point{Latitude: 61, Longitude: 1}
	spans := []planner.WalkSpan{{WayID: 1, From: a, To: b}, {WayID: 1, From: b, To: c}}
	d, err := store.WalkingDistances(ctx, first, spans)
	if err != nil || len(d) != 2 || !(d[0] > 55799 && d[0] < 55800 && d[1] > 111420 && d[1] < 111421) {
		t.Fatalf("spheroid metres %v %v", d, err)
	}
	var ramp, ordinary int64
	if err := pool.QueryRow(ctx, `SELECT min(s.way_id) FILTER (WHERE tags->>'highway'='trunk_link'),
 min(s.way_id) FILTER (WHERE tags->>'highway'='residential')
 FROM public.stopping_way s LEFT JOIN public.access_way a USING (way_id)
 WHERE a.way_id IS NULL AND s.load_id=$1 AND tags ? 'maxspeed'`, first.ID).Scan(&ramp, &ordinary); err != nil {
		t.Fatal(err)
	}
	check := func(load planner.AccessLoad) {
		t.Helper()
		// Independent examples from the committed Göteborg PBF. The
		// subtype, car access and parking restrictions are separate facts.
		for id, fields := range map[int64]map[string]string{
			107135256: {"service": "parking_aisle", "access": "no", "motor_vehicle": "designated"},
			8110834:   {"access": "no"},
			366853915: {"parking:both": "no"},
			48425048:  {"access": "yes"},
		} {
			w, err := store.StoppingWay(ctx, load, id)
			if err != nil || w.ID != id || w.Tags["highway"] != "service" || !w.LevelTagsComplete {
				t.Fatalf("service way %d: %+v %v", id, w, err)
			}
			want := planner.NoRestrictionRecorded
			if id == 8110834 {
				want = planner.RestrictionRecorded
			}
			if w.ServiceRestriction != want {
				t.Fatalf("service way %d: got restriction %v want %v", id, w.ServiceRestriction, want)
			}
			for key, want := range fields {
				if got := w.Tags[key]; got != want {
					t.Fatalf("way %d %s=%q, want %q", id, key, got, want)
				}
			}
		}
		for id, admit := range map[int64]bool{ramp: false, ordinary: true} {
			w, err := store.StoppingWay(ctx, load, id)
			r := planner.StoppingRoadFromWay(w.Way, planner.Roadside)
			if err != nil || w.LevelTagsComplete || r.WayID != id || r.ClassAdmitted != admit || r.EstablishedLimitKPH == "" {
				t.Fatalf("road %d: %+v %v", id, r, err)
			}
		}
	}
	const pathA, pathB, private, missing = 246569602, 976609118, 9000000000000001362, 9223372036854775807
	walk := planner.PedestrianPath{Edges: []planner.Edge{{WayID: pathA}, {WayID: pathB}, {WayID: private}, {WayID: pathA}, {WayID: missing}}}
	checkWalk := func(load planner.AccessLoad) {
		t.Helper()
		const bridge = 44500665
		raw, err := store.PedestrianWays(ctx, load, []int64{pathB, bridge})
		if err != nil {
			t.Fatal(err)
		}
		if tags := raw.Ways[bridge].Tags; tags["bridge"] != "yes" || tags["bridge:name"] != "Brunnsparksbron" ||
			tags["layer"] != "1" || tags["highway"] != "footway" || tags["surface"] != "wood" {
			t.Fatalf("load %d Brunnsparksbron evidence %v", load.ID, tags)
		}
		tags := raw.Ways[pathB].Tags
		if tags["surface"] != "paving_stones" || tags["footway:surface"] != "paving_stones" || tags["cycleway:surface"] != "paving_stones" {
			t.Fatalf("missing surface qualifiers: %v", tags)
		}
		got, err := walk.CheckWays(ctx, load, store)
		if err != nil || len(got) != 5 ||
			got[0] != (planner.PedestrianWay{WayID: pathA, Checked: true, PlainSurfaceTag: "asphalt"}) ||
			got[1] != (planner.PedestrianWay{WayID: pathB, Checked: true}) ||
			got[2] != (planner.PedestrianWay{WayID: private, Checked: true, AccessRestricted: true}) ||
			got[3] != got[0] || got[4] != (planner.PedestrianWay{WayID: missing}) {
			t.Fatalf("pedestrian evidence %+v %v", got, err)
		}
	}
	check(first)
	checkWalk(first)
	if _, err := store.PedestrianWays(ctx, planner.AccessLoad{ID: first.ID, SHA256: strings.Repeat("0", 64)}, []int64{pathA}); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("pedestrian digest: %v", err)
	}
	w, err := store.StoppingWay(ctx, first, 9223372036854775807)
	if err != nil || w.LevelTagsComplete || w.ID != 9223372036854775807 || len(w.Tags) != 0 {
		t.Fatalf("missing way %+v %v", w, err)
	}
	if _, err := store.StoppingWay(ctx, planner.AccessLoad{ID: first.ID, SHA256: strings.Repeat("0", 64)}, ordinary); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("wrong digest: %v", err)
	}
	// Fail each insert after retirement. All old evidence must survive.
	for _, table := range []string{"public.area_run_publication", "public.stopping_way", "public.pedestrian_way"} {
		if _, err := pool.Exec(ctx, `ALTER TABLE `+table+` ADD CONSTRAINT fail_reload CHECK (load_id=`+fmt.Sprint(first.ID)+`)`); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadFile(ctx, pool, path, &SkipMargin{Origin: "fixture"}, nil); err == nil || !strings.Contains(err.Error(), "fail_reload") {
			t.Fatalf("expected %s insert refusal: %v", table, err)
		}
		checkRuns(first.ID)
		check(first)
		checkWalk(first)
		if _, err := pool.Exec(ctx, `ALTER TABLE `+table+` DROP CONSTRAINT fail_reload`); err != nil {
			t.Fatal(err)
		}
	}
	second := publish()
	if second.ID == first.ID || second.SHA256 != first.SHA256 {
		t.Fatal("missing same-file reload")
	}
	if _, err := store.StoppingWay(ctx, first, ordinary); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("stale publication: %v", err)
	}
	check(second)
	checkWalk(second)
	if _, err := store.WalkingDistances(ctx, first, spans); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("stale distance lookup: %v", err)
	}
	if _, err := store.PedestrianWays(ctx, first, []int64{pathA}); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("stale pedestrian publication: %v", err)
	}
	// Revision 1 supports the service access check only. Neither an
	// older nor an unknown revision proves absent vertical tags.
	for revision, want := range map[int]planner.StopRestriction{1: planner.NoRestrictionRecorded, 3: 0} {
		if _, err := pool.Exec(ctx, `UPDATE public.osm_extract_load SET service_tags_revision=$1 WHERE current`, revision); err != nil {
			t.Fatal(err)
		}
		way, err := store.StoppingWay(ctx, second, 48425048)
		if err != nil || way.LevelTagsComplete || way.ServiceRestriction != want {
			t.Fatalf("revision %d: %+v %v", revision, way, err)
		}
	}
	// A legacy, same-file publication has no proof that qualifiers survived.
	if _, err := pool.Exec(ctx, `UPDATE public.osm_extract_load SET service_tags_revision=NULL WHERE current`); err != nil {
		t.Fatal(err)
	}
	legacy, err := store.StoppingWay(ctx, second, 48425048)
	if err != nil || legacy.LevelTagsComplete || legacy.ServiceRestriction != 0 {
		t.Fatalf("legacy service evidence %+v %v", legacy, err)
	}
	// An access-only publication of the same PBF has no walking evidence.
	ex, err := ReadFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := Load(ctx, pool, ex, &SkipMargin{Origin: "fixture"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	load := planner.AccessLoad{ID: rec.ID, SHA256: rec.SHA256}
	batch, err := store.PedestrianWays(ctx, load, []int64{pathA, private})
	if err != nil || batch.Load != load || len(batch.Ways) != 0 {
		t.Fatalf("expected no pedestrian evidence %+v %v", batch, err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM public.pedestrian_way)
  + (SELECT count(*) FROM public.area_run_publication)
  + (SELECT count(*) FROM public.area_run_part)
  + (SELECT count(*) FROM public.area_run_unknown)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale rows %d %v", count, err)
	}
}

func TestSiteServicePublication(t *testing.T) {
	ctx := t.Context()
	pool := migratedScratch(t, "turfgps_site_service")
	store, err := accessstore.New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	// With an outline, even an explicit yes on the service way cannot
	// lift the restriction. Without one the same raw tags reopen it.
	e := constructed{
		nodes: []osmNode{{id: 1, lat: 57, lon: 11}, {id: 2, lat: 57, lon: 11.001}},
		ways: []osmWay{{id: 3, nodes: []int64{1, 2}, tags: map[string]string{
			"highway": "service", "maxspeed": "30", "access": "yes",
		}}},
		rels: []osmRelation{{id: 4, ways: []int64{3}, perimeter: 3,
			tags: map[string]string{"type": "site", "access": "private"}}},
	}
	path := e.write(t)
	pub := func(path string, want planner.StopRestriction) {
		t.Helper()
		rec, err := LoadFile(ctx, pool, path, &SkipMargin{Origin: "fixture"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		load, err := store.CurrentLoad(ctx)
		if err != nil || load.ID != rec.ID || rec.SiteMemberRows != 1 {
			t.Fatalf("site publication %+v, %+v, %v", load, rec, err)
		}
		way, err := store.StoppingWay(ctx, load, 3)
		if err != nil || way.Tags["access"] != "yes" || way.ServiceRestriction != want {
			t.Fatalf("service way %+v, %v, want restriction %v", way, err, want)
		}
	}
	pub(path, planner.RestrictionRecorded)
	if _, err := pool.Exec(ctx, `UPDATE public.osm_extract_load SET site_member_rows=NULL WHERE current`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CurrentLoad(ctx); !errors.Is(err, accessstore.ErrClassification) {
		t.Fatalf("legacy publication: %v", err)
	}
	var jump *SkipJumpError
	if _, err := LoadFile(ctx, pool, path, nil, nil); !errors.As(err, &jump) || !jump.PredecessorCurrent {
		t.Fatalf("unguarded legacy reload: %v", err)
	}
	pub(path, planner.RestrictionRecorded)
	if _, err := pool.Exec(ctx, `DELETE FROM public.access_site_member`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CurrentLoad(ctx); err == nil || !strings.Contains(err.Error(), "access_site_member") {
		t.Fatalf("lost membership: %v", err)
	}
	e.rels[0].perimeter = 0
	pub(e.write(t), planner.NoRestrictionRecorded)
}
