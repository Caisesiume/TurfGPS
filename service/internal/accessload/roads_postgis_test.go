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
	publish := func() planner.AccessLoad {
		t.Helper()
		rec, err := LoadFile(ctx, pool, path, &SkipMargin{Origin: "fixture"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		load, err := store.CurrentLoad(ctx)
		if err != nil || load.ID != rec.ID || load.SHA256 != rec.SHA256 || rec.StoppingWays == 0 {
			t.Fatalf("publication %+v, %+v, %v", load, rec, err)
		}
		return load
	}
	first := publish()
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
	check(first)
	w, err := store.StoppingWay(ctx, first, 9223372036854775807)
	if err != nil || w.LevelTagsComplete || w.ID != 9223372036854775807 || len(w.Tags) != 0 {
		t.Fatalf("missing way %+v %v", w, err)
	}
	if _, err := store.StoppingWay(ctx, planner.AccessLoad{ID: first.ID, SHA256: strings.Repeat("0", 64)}, ordinary); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("wrong digest: %v", err)
	}
	// Fail after retirement and before commit. Both old roads must survive.
	if _, err := pool.Exec(ctx, `ALTER TABLE public.stopping_way ADD CONSTRAINT fail_reload CHECK (load_id=`+fmt.Sprint(first.ID)+`)`); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(ctx, pool, path, &SkipMargin{Origin: "fixture"}, nil); err == nil || !strings.Contains(err.Error(), "fail_reload") {
		t.Fatalf("expected insert refusal: %v", err)
	}
	check(first)
	if _, err := pool.Exec(ctx, `ALTER TABLE public.stopping_way DROP CONSTRAINT fail_reload`); err != nil {
		t.Fatal(err)
	}
	second := publish()
	if second.ID == first.ID || second.SHA256 != first.SHA256 {
		t.Fatal("missing same-file reload")
	}
	if _, err := store.StoppingWay(ctx, first, ordinary); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
		t.Fatalf("stale publication: %v", err)
	}
	check(second)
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
}
