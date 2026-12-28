//go:build postgis

package accessload

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The square 1-4 contains 5-6. Both 7-8 and 9-10 are outside it.
func publication303(access string, ways ...int64) constructed {
	return constructed{
		nodes: []osmNode{
			{id: 1, lon: 11.70, lat: 57.10}, {id: 2, lon: 11.71, lat: 57.10},
			{id: 3, lon: 11.71, lat: 57.11}, {id: 4, lon: 11.70, lat: 57.11},
			{id: 5, lon: 11.702, lat: 57.105}, {id: 6, lon: 11.707, lat: 57.105},
			{id: 7, lon: 11.712, lat: 57.105}, {id: 8, lon: 11.717, lat: 57.105},
			{id: 9, lon: 11.712, lat: 57.107}, {id: 10, lon: 11.717, lat: 57.107},
		},
		ways: []osmWay{{id: 101, nodes: []int64{5, 6}, tags: map[string]string{"highway": "service"}}},
		rels: []osmRelation{{id: 3030, tags: map[string]string{"type": "site", "access": access}, ways: ways}},
	}
}

// AC24. A trigger silently drops the built line, without raising a SQL error.
func TestSiteLostKeylessMember(t *testing.T) {
	ctx := t.Context()
	ex, err := ReadFile(publication303("private", 101).write(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Ways) != 1 || ex.Ways[0].ID != 101 || len(ex.Ways[0].Lons) != 2 || len(ex.Ways[0].Lats) != 2 {
		t.Fatalf("want the complete line for site 3030 way 101, got %+v", ex.Ways)
	}
	pool := migratedScratch(t, "turfgps_site_loss_303")
	prev := seed303(t, pool)
	if _, err := pool.Exec(ctx, `
CREATE FUNCTION suppress_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RETURN NULL;
END $$;
CREATE TRIGGER suppress_member BEFORE INSERT ON public.access_way
FOR EACH ROW WHEN (NEW.way_id = 101) EXECUTE FUNCTION suppress_member()`); err != nil {
		t.Fatal(err)
	}
	h := &recording{}
	_, err = Load(ctx, pool, ex, &anyJump, slog.New(h))
	if err == nil || !strings.Contains(err.Error(), "site 3030") || !strings.Contains(err.Error(), "w/101") {
		t.Errorf("want loss naming site 3030 and way 101, got %v", err)
	}
	if len(h.records) != 0 {
		t.Errorf("unexpected skips: %+v", h.records)
	}
	intact303(t, pool, prev)
}

func seed303(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	e := publication303("customers", 202)
	e.ways[0].id = 202
	e.rels[0].id = 4040
	rec, err := LoadFile(t.Context(), pool, e.write(t), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	intact303(t, pool, rec.ID)
	return rec.ID
}

func intact303(t *testing.T, pool *pgxpool.Pool, id int64) {
	t.Helper()
	var ok bool
	err := pool.QueryRow(t.Context(), `
SELECT (SELECT count(*) FROM public.osm_extract_load) = 1
 AND EXISTS (SELECT FROM public.osm_extract_load WHERE id=$1 AND current)
 AND (SELECT count(*) FROM public.access_way) = 1
 AND EXISTS (SELECT FROM public.access_way WHERE way_id=202 AND marked AND access='customers')
 AND (SELECT count(*) FROM public.access_site_member) = 1
 AND EXISTS (SELECT FROM public.access_site_member WHERE site_id=4040 AND osm_type='w' AND osm_id=202)`, id).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("expected previous publication %d intact, got %t, %v", id, ok, err)
	}
}

// Check the generated marking and its source on the actual published row.
func check303(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	var ok bool
	if err := pool.QueryRow(t.Context(), query, args...).Scan(&ok); err != nil || !ok {
		t.Errorf("failed assertion %s %v: %v", query, args, err)
	}
}

func markedWay303(t *testing.T, pool *pgxpool.Pool, id int64, access string) {
	t.Helper()
	check303(t, pool, `SELECT marked AND access=$2 FROM public.access_way WHERE way_id=$1`, id, access)
}

func markedArea303(t *testing.T, pool *pgxpool.Pool, typ string, id int64, access string) {
	t.Helper()
	check303(t, pool, `SELECT marked AND access=$3 FROM public.access_area WHERE osm_type=$1 AND osm_id=$2`, typ, id, access)
}

func square303(id int64) osmWay {
	return osmWay{id: id, nodes: []int64{1, 2, 3, 4, 1}}
}

func TestSitePublication(t *testing.T) {
	pool := migratedScratch(t, "turfgps_site_publication_303")
	publish := func(t *testing.T, e constructed) {
		t.Helper()
		h := &recording{}
		rec, err := LoadFile(t.Context(), pool, e.write(t), &anyJump, slog.New(h))
		if err != nil || len(h.records) != 0 {
			t.Fatalf("load: %v, unexpected logs %+v", err, h.records)
		}
		check303(t, pool, `SELECT site_member_rows=$2 AND site_member_rows=(SELECT count(*) FROM public.access_site_member)
 AND areas_skipped+ways_skipped+site_members_skipped=0 FROM public.osm_extract_load WHERE current AND id=$1`, rec.ID, rec.SiteMemberRows)
	}

	t.Run("AC6 areas", func(t *testing.T) {
		e := publication303("customers", 102)
		e.ways = append(e.ways, square303(102), osmWay{id: 103, nodes: []int64{7, 8, 9, 7}})
		e.rels[0].relations = []int64{4040}
		e.rels = append(e.rels, osmRelation{id: 4040, tags: map[string]string{"type": "multipolygon"}, ways: []int64{103}})
		publish(t, e)
		markedArea303(t, pool, "w", 102, "customers")
		markedArea303(t, pool, "r", 4040, "customers")
	})

	t.Run("AC7 closed highway", func(t *testing.T) {
		e := publication303("customers", 101)
		e.ways[0].nodes = square303(101).nodes
		publish(t, e)
		markedWay303(t, pool, 101, "customers")
		check303(t, pool, "SELECT NOT EXISTS (SELECT FROM public.access_area)")
	})

	t.Run("AC9 no hull", func(t *testing.T) {
		e := publication303("private", 102, 103)
		e.ways = append(e.ways, osmWay{id: 102, nodes: []int64{1, 2, 3}}, osmWay{id: 103, nodes: []int64{3, 4, 1}})
		publish(t, e)
		markedWay303(t, pool, 102, "private")
		markedWay303(t, pool, 103, "private")
		check303(t, pool, `SELECT NOT EXISTS (SELECT FROM public.access_area)
 AND NOT EXISTS (SELECT FROM public.access_way WHERE way_id=101 AND marked)`)
	})

	for _, tc := range []struct {
		name, key string
		own       map[string]string
		marked    bool
	}{
		{"access", "access", map[string]string{"access": "yes"}, false},
		{"motorcar", "access", map[string]string{"motorcar": "yes"}, false},
		{"more specific site", "motorcar", map[string]string{"access": "yes"}, true},
		{"directional", "access", map[string]string{"motorcar:forward": "yes", "motorcar:backward": "yes"}, true},
	} {
		t.Run("AC11 "+tc.name, func(t *testing.T) {
			e := publication303("private", 101)
			e.rels[0].tags = map[string]string{"type": "site", tc.key: "private"}
			for k, v := range tc.own {
				e.ways[0].tags[k] = v
			}
			publish(t, e)
			check303(t, pool, `SELECT EXISTS (SELECT FROM public.access_way WHERE way_id=101 AND marked)=$1`, tc.marked)
			if tc.marked {
				check303(t, pool, `SELECT CASE WHEN $1::text='motorcar' THEN motorcar ELSE access END='private'
 FROM public.access_way WHERE way_id=101`, tc.key)
			}
		})
	}

	for _, kind := range []string{"site", "route"} {
		t.Run("AC13 "+kind, func(t *testing.T) {
			e := publication303("customers", 101)
			e.ways = append(e.ways, square303(102))
			e.rels[0].relations = []int64{4040}
			e.rels = append(e.rels, osmRelation{id: 4040, tags: map[string]string{"type": kind}, ways: []int64{102}})
			publish(t, e)
			markedWay303(t, pool, 101, "customers")
			check303(t, pool, `SELECT NOT EXISTS (SELECT FROM public.access_way WHERE way_id=102 AND marked)
 AND NOT EXISTS (SELECT FROM public.access_area WHERE marked)`)
		})
	}

	for _, closed := range []bool{true, false} {
		t.Run(fmt.Sprintf("AC17 closed=%t", closed), func(t *testing.T) {
			e := publication303("private", 101, 102)
			e.rels[0].perimeter = 102
			e.ways[0].tags["access"] = "yes"
			outline := square303(102)
			outline.tags = map[string]string{"access": "yes"}
			if !closed {
				outline.nodes = []int64{1, 2}
			}
			e.ways = append(e.ways, outline)
			if closed {
				e.rels[0].ways = append(e.rels[0].ways, 103, 104)
				e.ways = append(e.ways, osmWay{id: 103, nodes: []int64{7, 8}, tags: map[string]string{"access": "yes"}},
					osmWay{id: 104, nodes: []int64{9, 10}, tags: map[string]string{"motorcar": "yes"}})
			}
			publish(t, e)
			for _, id := range e.rels[0].ways {
				markedWay303(t, pool, id, "private")
			}
			check303(t, pool, "SELECT bool_and(has_perimeter) FROM public.access_site_member")
			if closed {
				markedArea303(t, pool, "w", 102, "private")
				check303(t, pool, `SELECT count(*)=3 AND bool_and(ST_Within(w.geom::geometry,a.geom::geometry)=(w.way_id=101))
 FROM public.access_way w CROSS JOIN public.access_area a WHERE w.way_id IN (101,103,104) AND a.osm_id=102`)
			}
		})
	}

	for _, tc := range []struct {
		typ     string
		id      int64
		allowed bool
	}{
		{"n", 5, false}, {"n", 5, true}, {"w", 102, false}, {"w", 102, true}, {"r", 4040, false},
	} {
		t.Run(fmt.Sprintf("AC18-19 parking %s allowed=%t", tc.typ, tc.allowed), func(t *testing.T) {
			e := publication303("customers")
			tags := map[string]string{"amenity": "parking"}
			if tc.allowed {
				tags["access"] = "yes"
			}
			switch tc.typ {
			case "n":
				e.nodes[4].tags = tags
				e.rels[0].nodes = []int64{5}
			case "w":
				w := square303(102)
				w.tags = tags
				e.ways = append(e.ways, w)
				e.rels[0].ways = []int64{102}
			case "r":
				e.ways = append(e.ways, square303(102))
				tags["type"] = "multipolygon"
				e.rels[0].relations = []int64{4040}
				e.rels = append(e.rels, osmRelation{id: 4040, tags: tags, ways: []int64{102}})
			}
			publish(t, e)
			check303(t, pool, `SELECT parking AND NOT has_perimeter AND site_keys[4]='customers'
 AND (member_keys[4] IS NOT DISTINCT FROM NULLIF($3::text, ''))
 FROM public.access_site_member WHERE site_id=3030 AND osm_type=$1 AND osm_id=$2`, tc.typ, tc.id, tags["access"])
			if tc.typ == "n" {
				check303(t, pool, `SELECT NOT EXISTS (SELECT FROM public.access_barrier WHERE node_id=5)
 AND NOT EXISTS (SELECT FROM public.access_way WHERE marked)
 AND NOT EXISTS (SELECT FROM public.access_area WHERE marked)
 AND NOT EXISTS (SELECT FROM public.access_crossings(ARRAY[101::bigint], ARRAY[1,1],
     ARRAY[11.702,11.707]::float8[], ARRAY[57.105,57.105]::float8[], 0))`)
			} else if tc.allowed {
				check303(t, pool, "SELECT NOT EXISTS (SELECT FROM public.access_area WHERE marked)")
			} else {
				markedArea303(t, pool, tc.typ, tc.id, "customers")
			}
		})
	}

	t.Run("all twelve raw keys", func(t *testing.T) {
		e := publication303("private", 101)
		var site, own []string
		for i, k := range Keys {
			site = append(site, fmt.Sprintf("site-%d", i))
			own = append(own, fmt.Sprintf("own-%d", i))
			e.rels[0].tags[k] = site[i]
			e.ways[0].tags[k] = own[i]
		}
		publish(t, e)
		check303(t, pool, `SELECT site_keys=$1::text[] AND member_keys=$2::text[]
 FROM public.access_site_member WHERE site_id=3030 AND osm_type='w' AND osm_id=101`, site, own)
	})
}

func TestSiteSkipPublication(t *testing.T) {
	pool := migratedScratch(t, "turfgps_site_skips_303")

	for _, tc := range []struct {
		name     string
		reason   SkipReason
		access   string
		member   int64
		retained bool
	}{
		{"AC20 missing way", SkipMissingWay, "customers", 102, false},
		{"AC20 missing node", SkipMissingNode, "customers", 102, false},
		{"AC20 unmatched ends", SkipRingNotClosed, "customers", 4040, false},
		{"AC21 AC22 perimeter", SkipDegenerateRing, "private", 102, true},
		{"AC22 no perimeter", SkipDegenerateRing, "customers", 102, true},
		{"AC23 missing relation", SkipMissingRelation, "private", 4040, false},
		{"undrawn area", SkipNotDrawn, "customers", 102, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := publication303(tc.access, 101)
			if tc.member == 4040 {
				e.rels[0].relations = []int64{4040}
			} else {
				e.rels[0].ways = append(e.rels[0].ways, 102)
			}
			switch tc.reason {
			case SkipMissingNode:
				e.ways = append(e.ways, osmWay{id: 102, nodes: []int64{1, 999}})
			case SkipRingNotClosed:
				e.ways = append(e.ways, osmWay{id: 102, nodes: []int64{1, 2, 3}})
				e.rels = append(e.rels, osmRelation{id: 4040, tags: map[string]string{"type": "multipolygon"}, ways: []int64{102}})
			case SkipDegenerateRing:
				e.ways = append(e.ways, osmWay{id: 102, nodes: []int64{1, 2, 1}})
				if tc.access == "private" {
					e.rels[0].perimeter = 102
					e.ways[0].tags["access"] = "yes"
				}
			case SkipNotDrawn:
				e.nodes = append(e.nodes, osmNode{id: 11, lon: 11.705, lat: 57.10})
				e.ways = append(e.ways, osmWay{id: 102, nodes: []int64{1, 11, 2, 1}})
			}
			h := &recording{}
			log := slog.New(h)
			rec, err := LoadFile(t.Context(), pool, e.write(t), &anyJump, log)
			if err != nil {
				t.Fatal(err)
			}
			warning303(t, h, tc.member, tc.reason)

			bucket := rec.AreasSkipped
			switch tc.reason {
			case SkipMissingWay, SkipMissingRelation:
				bucket = rec.SiteMembersSkipped
			case SkipMissingNode:
				bucket = rec.WaysSkipped
			}
			if total(rec.WaysSkipped)+total(rec.AreasSkipped)+total(rec.SiteMembersSkipped) != 1 || bucket[tc.reason] != 1 {
				t.Errorf("want one %s skip, got %+v", tc.reason, rec)
			}
			check303(t, pool, `SELECT ways_skipped=$2 AND areas_skipped=$3 AND site_members_skipped=$4
 AND site_member_rows=$5 AND site_member_rows=(SELECT count(*) FROM public.access_site_member)
 FROM public.osm_extract_load WHERE current AND id=$1`, rec.ID, total(rec.WaysSkipped), total(rec.AreasSkipped), total(rec.SiteMembersSkipped), rec.SiteMemberRows)
			markedWay303(t, pool, 101, tc.access)
			check303(t, pool, "SELECT NOT EXISTS (SELECT FROM public.access_area)")
			if tc.retained {
				markedWay303(t, pool, 102, tc.access)
				check303(t, pool, `SELECT count(*)=2 AND bool_and(has_perimeter=$1) FROM public.access_site_member`, e.rels[0].perimeter != 0)
			} else {
				check303(t, pool, `SELECT NOT EXISTS (SELECT FROM public.access_way WHERE way_id<>101)
 AND (SELECT count(*)=1 AND bool_and(osm_type='w' AND osm_id=101) FROM public.access_site_member)`)
			}
		})
	}
}

func warning303(t *testing.T, h *recording, member int64, reason SkipReason) {
	t.Helper()
	if len(h.records) != 1 || h.records[0].level != slog.LevelWarn {
		t.Fatalf("want one warning, got %+v", h.records)
	}
	a := h.records[0].attrs
	if a["reason"].String() != string(reason) || a["site_id"].Any() != int64(3030) ||
		a["osm_id"].Any() != member {
		t.Errorf("want site 3030 member %d reason %s: %v", member, reason, a)
	}
}

func TestSiteSkipGuard(t *testing.T) {
	pool := migratedScratch(t, "turfgps_site_guard_303")
	ctx := t.Context()
	prev := seed303(t, pool)
	e := publication303("private", 101, 102)
	path := e.write(t)
	zero := &SkipMargin{Origin: "test: no increase"}
	_, err := LoadFile(ctx, pool, path, zero, nil)
	var jump *SkipJumpError
	if !errors.As(err, &jump) || jump.Predecessor != prev || jump.PredecessorSkipped != 0 || jump.Skipped != 1 {
		t.Fatalf("expected refusal for one missing member over zero: %v", err)
	}
	intact303(t, pool, prev)
	rec, err := LoadFile(ctx, pool, path, &SkipMargin{Count: 1, Origin: "test: exactly one"}, nil)
	if err != nil || rec.SiteMembersSkipped[SkipMissingWay] != 1 {
		t.Fatalf("expected one skipped site member: %+v, %v", rec, err)
	}
	check303(t, pool, `SELECT site_members_skipped=1 AND ways_skipped+areas_skipped=0 FROM public.osm_extract_load WHERE current AND id=$1`, rec.ID)
	// The predecessor's member skips also count, including after clearing current.
	if _, err := pool.Exec(ctx, "UPDATE public.osm_extract_load SET current=false WHERE current"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(ctx, pool, path, zero, nil); err != nil {
		t.Fatalf("same one skip over predecessor: %v", err)
	}
}
