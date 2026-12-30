//go:build postgis

package accessstore

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #300 AC13–17. These intersections say nothing about legal turns or reachability.
func TestParkingFootprintsPostGIS(t *testing.T) {
	ctx := t.Context()
	pool := warnedTraceDatabase(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// An unrelated access area splits segment 1 into three published parts.
	// Segment 0 touches the corner (2,-2), 1 crosses the hole, 3 runs along the rim.
	exec(`
CREATE TEMP TABLE run_node(id bigint PRIMARY KEY, lon double precision, lat double precision) ON COMMIT DROP;
CREATE TEMP TABLE run_road(id bigint PRIMARY KEY, nodes bigint[]) ON COMMIT DROP;
INSERT INTO run_node VALUES (1,4,-4),(2,0,0),(3,16,0),(4,16,-2),(5,0,-2);
INSERT INTO run_road VALUES (7,'{1,2,3,4,5}');
INSERT INTO run_node VALUES (11,179.999,1.5),(12,-179.999,1.5),(13,-90,1.5),(14,90,1.5);
INSERT INTO run_road VALUES (11,'{11,12}'),(13,'{13,14}');
INSERT INTO public.access_way(way_id,nodes,access,geom)
VALUES (7,'{1,2,3,4,5}','private','SRID=4326;LINESTRING(4 -4,0 0,16 0,16 -2,0 -2)'),
 (11,'{11,12}','private','SRID=4326;LINESTRING(179.999 1.5,-179.999 1.5)'),
 (13,'{13,14}','private','SRID=4326;LINESTRING(-90 1.5,90 1.5)');
INSERT INTO public.access_area(osm_type,osm_id,access,geom)
VALUES ('w',99,'private',ST_Multi(ST_MakeEnvelope(8,-.5,9,.5,4326)));
INSERT INTO public.osm_extract_load
 (extract_sha256,way_features,way_rows,barrier_features,barrier_rows,barrier_way_rows,
  way_exit_rows,area_features,area_rows,current,classification_revision,site_member_rows)
VALUES (repeat('a',64),3,3,0,0,0,0,1,1,true,'RD-088',0);
SELECT public.publish_area_runs(id) FROM public.osm_extract_load WHERE current;
INSERT INTO public.parking_area(load_id,osm_type,osm_id,geom)
SELECT l.id,p.kind,p.id,ST_Multi(ST_GeomFromText(p.shape,4326))
FROM public.osm_extract_load l CROSS JOIN (VALUES
 ('w',41,'POLYGON((3 -1,5 -1,5 1,3 1,3 -1))'),
 ('r',41,'POLYGON((2 -2,14 -2,14 2,2 2,2 -2),(6 -1,6 1,10 1,10 -1,6 -1))'),
 ('w',12,'POLYGON((1 -1,7 -1,7 3,1 3,1 -1))'),
 ('w',51,'POLYGON((11 -1,13 -1,13 1,11 1,11 -1))')
) p(kind,id,shape) WHERE l.current;
INSERT INTO public.parking_publication(load_id,area_rows)
SELECT load_id,count(*) FROM public.parking_area GROUP BY load_id;`)
	store, err := New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	load, err := store.CurrentLoad(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stop := planner.Point{Longitude: 4, Latitude: .5}
	fraction := func(x float64) float64 { return x / 16 }
	forward := planner.SourceSpan{WayID: 7, Segment: 1, A: 2, B: 3, From: fraction(4), To: fraction(13)}
	reverse := forward
	reverse.From, reverse.To = fraction(12), fraction(1)
	check := func(name string, at planner.Point, spans []planner.SourceSpan, want ...ParkingFootprint) {
		t.Helper()
		got, err := store.ParkingFootprints(ctx, load, at, spans)
		if err != nil || !slices.EqualFunc(got, want, func(a, b ParkingFootprint) bool {
			return a.OSMType == b.OSMType && a.OSMID == b.OSMID && slices.Equal(a.Parts, b.Parts)
		}) {
			t.Errorf("%s: got %+v, %v, want %+v", name, got, err, want)
		}
	}
	outer := ParkingFootprint{OSMType: "r", OSMID: 41}
	overlap := ParkingFootprint{OSMType: "w", OSMID: 12}
	nested := ParkingFootprint{OSMType: "w", OSMID: 41}
	covering := []ParkingFootprint{outer, overlap, nested}
	check("covering only", stop, nil, covering...)
	check("hole", planner.Point{Longitude: 8}, nil)
	check("hole rim", planner.Point{Longitude: 10}, nil)
	check("outer rim", planner.Point{Longitude: 14}, nil)
	check("boundary of only one outline", planner.Point{Longitude: 3}, nil, outer, overlap)
	check("outside", planner.Point{Longitude: 14.000001}, nil)
	// A stop belonging only to the relation isolates point contacts.
	single := planner.Point{Longitude: 11, Latitude: 1.5}
	tangent := planner.SourceSpan{WayID: 7, Segment: 0, A: 1, B: 2, To: 1}
	contact := forward
	contact.From, contact.To = 0, fraction(2)
	check("tangent and endpoint", single, []planner.SourceSpan{tangent, contact}, outer)
	// w51 intersects the drive but does not contain this stop. The hole of
	// r41 splits both passes, even where another feature covers part of it.
	outer.Parts = []ParkingPart{{0, fraction(4), fraction(6)}, {0, fraction(10), fraction(13)}, {1, fraction(12), fraction(10)}, {1, fraction(6), fraction(2)}}
	overlap.Parts = []ParkingPart{{0, fraction(4), fraction(7)}, {1, fraction(7), fraction(1)}}
	nested.Parts = []ParkingPart{{0, fraction(4), fraction(5)}, {1, fraction(5), fraction(3)}}
	check("independent intervals", stop, []planner.SourceSpan{forward, reverse}, outer, overlap, nested)

	refuse := func(name string, candidate planner.AccessLoad, at planner.Point, spans ...planner.SourceSpan) {
		t.Helper()
		got, err := store.ParkingFootprints(ctx, candidate, at, spans)
		if !errors.Is(err, ErrUnchecked) || len(got) != 0 {
			t.Errorf("%s: got %+v, %v, want rejection without partial evidence", name, got, err)
		}
	}
	rim := planner.SourceSpan{WayID: 7, Segment: 3, A: 4, B: 5, To: 1}
	// Both roads must be published before the planar lookup can reject
	// their false intersection with the lot near longitude 4.
	var wrapped int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.area_run_part
WHERE way_id IN (11,13) AND part=1 AND highway`).Scan(&wrapped); err != nil || wrapped != 2 {
		t.Fatalf("expected both ambiguous source roads, got %d: %v", wrapped, err)
	}
	for _, way := range []int64{11, 13} {
		ambiguous := planner.SourceSpan{WayID: way, A: way, B: way + 1, To: 1}
		refuse("ambiguous longitude", load, stop, forward, ambiguous)
		ambiguous.From, ambiguous.To = 1, 0
		refuse("reverse ambiguous longitude", load, stop, ambiguous)
	}
	refuse("boundary run", load, single, forward, rim)
	rim.To = fraction(2)
	check("boundary beyond cut", single, []planner.SourceSpan{rim}, covering[0])
	refuse("missing source outside outlines", load, planner.Point{Longitude: 17}, planner.SourceSpan{WayID: 8, A: 2, B: 3, To: 1})
	refuse("nonfinite stop", load, planner.Point{Longitude: math.NaN()})
	refuse("invalid latitude", load, planner.Point{Latitude: 91})
	for name, change := range map[string]func(*planner.SourceSpan){
		"missing way":       func(s *planner.SourceSpan) { s.WayID++ },
		"wrong ordinal":     func(s *planner.SourceSpan) { s.Segment = 0 },
		"wrong node":        func(s *planner.SourceSpan) { s.B++ },
		"reversed identity": func(s *planner.SourceSpan) { s.A, s.B = s.B, s.A },
		"empty cut":         func(s *planner.SourceSpan) { s.To = s.From },
		"negative cut":      func(s *planner.SourceSpan) { s.From = -.01 },
		"past end":          func(s *planner.SourceSpan) { s.To = 1.01 },
		"NaN":               func(s *planner.SourceSpan) { s.From = math.NaN() },
		"infinite":          func(s *planner.SourceSpan) { s.To = math.Inf(1) },
	} {
		bad := forward
		change(&bad)
		refuse(name, load, stop, forward, bad)
	}
	stale := load
	stale.ID++
	refuse("stale load", stale, stop)
	stale = load
	stale.SHA256 = strings.Repeat("b", 64)
	refuse("wrong digest", stale, stop, forward)

	// The same source segment crosses the interior from x=4 to 6,
	// then follows the boundary to x=9. Only the driven overlap matters.
	exec(`
INSERT INTO public.parking_area(load_id,osm_type,osm_id,geom)
SELECT id,'r',52,ST_GeomFromText('MULTIPOLYGON(((4 -1,6 -1,6 0,9 0,9 4,4 4,4 -1)))',4326)
FROM public.osm_extract_load WHERE current;
INSERT INTO public.parking_area(load_id,osm_type,osm_id,geom)
SELECT id,'r',53,ST_GeomFromText('MULTIPOLYGON(((1 -1,3 -1,3 4,1 4,1 -1)),((11 -1,14 -1,14 4,11 4,11 -1)))',4326)
FROM public.osm_extract_load WHERE current;
INSERT INTO public.parking_publication(load_id,area_rows)
SELECT load_id,count(*) FROM public.parking_area GROUP BY load_id;`)
	mixed := planner.Point{Longitude: 5, Latitude: 3.5}
	refuse("interior then boundary", load, mixed, forward)
	refuse("boundary then interior", load, mixed, reverse)
	cut := forward
	cut.To = fraction(6)
	check("cut at boundary", mixed, []planner.SourceSpan{cut}, ParkingFootprint{
		OSMType: "r", OSMID: 52, Parts: []ParkingPart{{0, fraction(4), fraction(6)}},
	})
	// One identity, two components. Do not bridge the gap or infer reachability.
	whole := forward
	whole.From, whole.To = 0, 1
	check("disconnected components", planner.Point{Longitude: 2, Latitude: 3.5}, []planner.SourceSpan{whole, reverse}, ParkingFootprint{
		OSMType: "r", OSMID: 53, Parts: []ParkingPart{
			{0, fraction(1), fraction(3)}, {0, fraction(11), fraction(14)},
			{1, fraction(12), fraction(11)}, {1, fraction(3), fraction(1)},
		},
	})

	exec("UPDATE public.area_run_part SET metres=metres WHERE way_id=7")
	refuse("revoked source seal", load, stop, forward)
	check("outline without source spans", stop, nil, covering...)
	exec("UPDATE public.osm_extract_load SET site_member_rows=1 WHERE current")
	refuse("mismatched site evidence", load, stop)
	exec("UPDATE public.osm_extract_load SET site_member_rows=NULL WHERE current")
	refuse("missing site evidence", load, stop)
	exec("UPDATE public.osm_extract_load SET site_member_rows=0, classification_revision=NULL WHERE current")
	refuse("unclassified load", load, stop)
	exec("UPDATE public.osm_extract_load SET classification_revision='RD-088' WHERE current")
	check("restored load", stop, nil, covering...)
	exec("UPDATE public.parking_area SET geom=geom WHERE osm_type='w' AND osm_id=51")
	refuse("revoked parking seal", load, stop)

	exec("TRUNCATE public.parking_area")
	refuse("absent publication on empty table", load, stop)
	exec(`INSERT INTO public.parking_publication(load_id,area_rows)
SELECT id,0 FROM public.osm_extract_load WHERE current`)
	check("sealed empty", stop, nil)
	refuse("empty does not excuse revoked source", load, stop, forward)

	// One hit in a grid of 4096 lots. Exercise the complete point-only
	// request, including publication checks, with normal planner settings.
	exec(`
INSERT INTO public.parking_area(load_id,osm_type,osm_id,geom)
SELECT id,'w',1+x+64*y,ST_Multi(ST_MakeEnvelope(
    15+x*.002,60+y*.002,15.001+x*.002,60.001+y*.002,4326))
FROM public.osm_extract_load CROSS JOIN generate_series(0,63) x
CROSS JOIN generate_series(0,63) y WHERE current;
INSERT INTO public.parking_publication(load_id,area_rows)
SELECT load_id,count(*) FROM public.parking_area GROUP BY load_id;
ANALYZE public.parking_area;`)
	probe := planner.Point{Longitude: 15.0005, Latitude: 60.0005}
	check("selective point", probe, nil, ParkingFootprint{OSMType: "w", OSMID: 1})
	var raw []byte
	if err := pool.QueryRow(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+footprintQuery,
		load.ID, load.SHA256, probe.Longitude, probe.Latitude, []int64{}, []int32{}, []int64{}, []int64{}, []bool{}).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	checkFootprintPlan(t, raw)

	// The request relies on the seal. A wrong count must either fail at
	// publication or leave no usable evidence, even outside all outlines.
	if _, err := pool.Exec(ctx, "UPDATE public.parking_publication SET area_rows=area_rows+1"); err == nil {
		refuse("inconsistent updated count", load, stop)
	}
	exec("DELETE FROM public.parking_publication")
	if _, err := pool.Exec(ctx, `INSERT INTO public.parking_publication(load_id,area_rows)
SELECT id,0 FROM public.osm_extract_load WHERE current`); err == nil {
		refuse("false empty seal", load, probe)
	}
}

// A separate count can scan the entire primary index even when the spatial
// join uses GiST. Inspect every parking_area scan, including init plans.
func checkFootprintPlan(t *testing.T, raw []byte) {
	t.Helper()
	type node struct {
		Relation string  `json:"Relation Name"`
		Index    string  `json:"Index Name"`
		Rows     float64 `json:"Actual Rows"`
		Loops    int     `json:"Actual Loops"`
		Plans    []node
	}
	var plans []struct{ Plan node }
	if err := json.Unmarshal(raw, &plans); err != nil || len(plans) != 1 {
		t.Fatalf("reading footprint plan: %v: %s", err, raw)
	}
	scans := 0
	gist := false
	var visit func(node)
	visit = func(n node) {
		if n.Relation == "parking_area" {
			scans++
		}
		if n.Index == "parking_area_geom_gist" && n.Loops == 1 && n.Rows == 1 {
			gist = true
		}
		for _, child := range n.Plans {
			visit(child)
		}
	}
	visit(plans[0].Plan)
	if scans != 1 || !gist || plans[0].Plan.Rows != 1 {
		t.Fatalf("expected one selective parking_area scan via GiST: %s", raw)
	}
	t.Logf("footprint query plan: %s", raw)
}
