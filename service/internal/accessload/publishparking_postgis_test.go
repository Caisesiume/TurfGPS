//go:build postgis

package accessload

import (
	"strings"
	"testing"
)

func TestParkingAreaPublication300(t *testing.T) {
	ctx := t.Context()
	pool := migratedScratch(t, "turfgps_parking_publication_300")
	margin := &SkipMargin{Origin: "fixture"}
	path := parkingFile300().write(t)
	publish := func(path string) Record {
		t.Helper()
		rec, err := LoadFile(ctx, pool, path, margin, nil)
		if err != nil {
			t.Fatal(err)
		}
		if rec.AreaRows != 0 || rec.SiteMemberRows != 0 || total(rec.AreasSkipped)+total(rec.WaysSkipped)+total(rec.SiteMembersSkipped) != 0 {
			t.Fatalf("independent boundaries affected access: %+v", rec)
		}
		return rec
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	check := func(rec Record, count int64, sealed bool) {
		t.Helper()
		var current, footprints, publication bool
		err := pool.QueryRow(ctx, `
 SELECT EXISTS (SELECT FROM public.osm_extract_load WHERE current AND id=$1
                  AND extract_sha256=$2 AND classification_revision='RD-088' AND site_member_rows=0),
        (SELECT count(*)=$3 AND count(DISTINCT osm_type)=$3 AND count(*) FILTER (
           WHERE load_id=$1 AND osm_id=12 AND ST_Equals(geom, ST_MakeEnvelope(0,0,8,8,4326))
        )=$3 FROM public.parking_area),
        (SELECT CASE WHEN $4 THEN count(*)=1 AND bool_and(load_id=$1 AND area_rows=$3)
                     ELSE count(*)=0 END FROM public.parking_publication)`,
			rec.ID, rec.SHA256, count, sealed).Scan(&current, &footprints, &publication)
		if err != nil || !current || !footprints || !publication {
			t.Fatalf("load %d, want %d outlines sealed=%t: current=%t footprints=%t publication=%t err=%v",
				rec.ID, count, sealed, current, footprints, publication, err)
		}
	}

	first := publish(path)
	check(first, 2, true)
	// A valid but shifted polygon preserves both keys and the count. The
	// attempted replacement must roll back, including retirement and TRUNCATE.
	exec(`CREATE FUNCTION public.shift_parking_300() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
  NEW.geom := ST_Translate(NEW.geom,1,0);
  RETURN NEW;
 END $$;
 CREATE TRIGGER shift_parking_300 BEFORE INSERT ON public.parking_area
 FOR EACH ROW EXECUTE FUNCTION public.shift_parking_300()`)
	if _, err := LoadFile(ctx, pool, path, margin, nil); err == nil || !strings.Contains(err.Error(), "stored parking areas differ") {
		t.Fatalf("expected changed geometry to abort publication, got %v", err)
	}
	check(first, 2, true)
	exec("DROP TRIGGER shift_parking_300 ON public.parking_area")
	exec("UPDATE public.parking_area SET geom=geom WHERE osm_type='w'")
	check(first, 2, false)
	check(publish(path), 2, true)

	// Even a complete in-memory extract with the same digest cannot seal.
	ex, err := ReadFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := Load(ctx, pool, ex, margin, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(rec, 0, false)
	check(publish(path), 2, true)
	empty := parkingFile300()
	empty.rels = nil
	empty.ways = empty.ways[3:]
	check(publish(empty.write(t)), 0, true)
}
