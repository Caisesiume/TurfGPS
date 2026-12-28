//go:build postgis

package accessload

import (
	"log/slog"
	"maps"
	"testing"
)

// The first road lies inside ringCase's square. The second lies inside the
// triangle one would invent by joining the unmatched ends of way 4.
func partialAreaExtract(tags map[string]string, members []int, oldStyle bool) constructed {
	e := ringCase(0, tags, members, nil)
	e.nodes = append(e.nodes,
		osmNode{id: node301(0, 5), lon: 11.702, lat: 57.100},
		osmNode{id: node301(0, 6), lon: 11.703, lat: 57.100},
		osmNode{id: node301(0, 7), lon: 11.703, lat: 57.101},
		osmNode{id: node301(0, 8), lon: 11.7003, lat: 57.1002},
		osmNode{id: node301(0, 9), lon: 11.7007, lat: 57.1002},
		osmNode{id: node301(0, 10), lon: 11.7023, lat: 57.1002},
		osmNode{id: node301(0, 11), lon: 11.7027, lat: 57.1002},
	)
	open := map[string]string{"note": note301}
	if oldStyle {
		open["access"] = "private"
	}
	road := map[string]string{"note": note301, "highway": "service", "maxspeed": "30"}
	e.ways = append(e.ways,
		osmWay{id: way301(0, 4), nodes: []int64{node301(0, 5), node301(0, 6), node301(0, 7)}, tags: open},
		osmWay{id: way301(0, 5), nodes: []int64{node301(0, 8), node301(0, 9)}, tags: road},
		osmWay{id: way301(0, 6), nodes: []int64{node301(0, 10), node301(0, 11)}, tags: road},
	)
	return e
}

// FR-146 (#310 AC1, AC3). A partial area can be both drawn and counted
// among the skips. Check the publication and the actual crossing lookup.
func TestPartialAreaPublication(t *testing.T) {
	pool := migratedScratch(t, "turfgps_partial_area_310")
	private := map[string]string{"type": "multipolygon", "access": "private"}
	directional := map[string]string{"type": "boundary", "vehicle:forward": "yes", "motorcar:backward": "no"}
	allowed := map[string]string{"type": "multipolygon", "access": "private", "motorcar": "yes"}
	old := map[string]string{"type": "multipolygon"}
	id := rel301(0)

	for _, tc := range []struct {
		name    string
		tags    map[string]string
		members []int
		reason  SkipReason
		member  int64
		areas   int64
		marked  bool
	}{
		{"closed way after missing way", private, []int{7, 3}, SkipMissingWay, way301(0, 7), 1, true},
		{"two halves and open chain", private, []int{1, 4, 2}, SkipRingNotClosed, 0, 1, true},
		{"directional boundary", directional, []int{3, 7}, SkipMissingWay, way301(0, 7), 1, true},
		{"permitted motorcar", allowed, []int{3, 7}, SkipMissingWay, way301(0, 7), 1, false},
		{"open chain alone", private, []int{4}, SkipRingNotClosed, 0, 0, false},
		{"only open member marked", old, []int{1, 2, 4}, SkipOldStyleMarkedMember, way301(0, 4), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			oldStyle := tc.reason == SkipOldStyleMarkedMember
			path := partialAreaExtract(tc.tags, tc.members, oldStyle).write(t)
			h := &recording{}
			rec, err := LoadFile(ctx, pool, path, &SkipMargin{Origin: "test: equal skip counts"}, slog.New(h))
			if err != nil {
				t.Fatal(err)
			}
			if len(h.records) != 1 || h.records[0].level != slog.LevelWarn {
				t.Fatalf("want one warning, got %+v", h.records)
			}
			for key, want := range map[string]any{
				"osm_type": "relation", "osm_id": id, "type": tc.tags["type"],
				"reason": string(tc.reason), "member": tc.member,
			} {
				if got := h.records[0].attrs[key].Any(); got != want {
					t.Errorf("warning %s = %v, want %v", key, got, want)
				}
			}
			if !maps.Equal(rec.AreasSkipped, map[SkipReason]int64{tc.reason: 1}) || len(rec.WaysSkipped) != 0 ||
				rec.AreaFeatures != tc.areas || rec.AreaRows != tc.areas {
				t.Errorf("want %d areas and one %s skip, got %+v", tc.areas, tc.reason, rec)
			}

			var features, rows, skipped, waysSkipped, stored int64
			err = pool.QueryRow(ctx, `
SELECT area_features, area_rows, areas_skipped, ways_skipped, (SELECT count(*) FROM public.access_area)
FROM public.osm_extract_load WHERE current AND id = $1`, rec.ID).Scan(&features, &rows, &skipped, &waysSkipped, &stored)
			if err != nil {
				t.Fatal(err)
			}
			if features != tc.areas || rows != tc.areas || stored != tc.areas || skipped != 1 || waysSkipped != 0 {
				t.Errorf("features/rows/stored = %d/%d/%d, want %d each; area/way skips = %d/%d, want 1/0",
					features, rows, stored, tc.areas, skipped, waysSkipped)
			}
			if tc.areas == 1 {
				var marked, square bool
				var values []*string
				err = pool.QueryRow(ctx, `
SELECT marked, ST_Equals(ST_SnapToGrid(geom::geometry, 0.0000001),
                         ST_SnapToGrid(ST_MakeEnvelope(11.700, 57.100, 11.701, 57.101, 4326), 0.0000001)),
       ARRAY[motorcar, motor_vehicle, vehicle, access,
                     motorcar_forward, motor_vehicle_forward, vehicle_forward, access_forward,
                     motorcar_backward, motor_vehicle_backward, vehicle_backward, access_backward]
FROM public.access_area WHERE osm_type = 'r' AND osm_id = $1`, id).Scan(&marked, &square, &values)
				if err != nil {
					t.Fatalf("relation %d: %v", id, err)
				}
				if !square {
					t.Errorf("relation %d should enclose exactly the square", id)
				}
				if marked != tc.marked {
					t.Errorf("relation marked = %t, want %t", marked, tc.marked)
				}
				for i, key := range Keys {
					want, present := tc.tags[key]
					if got := values[i]; (got != nil) != present || got != nil && *got != want {
						t.Errorf("%s = %v, want %q (present %t)", key, deref(got), want, present)
					}
				}
			}
			if oldStyle {
				var kept bool
				err = pool.QueryRow(ctx, `SELECT marked AND access = 'private' FROM public.access_way WHERE way_id = $1`, tc.member).Scan(&kept)
				if err != nil || !kept {
					t.Errorf("open member %d lost its private marking: %v", tc.member, err)
				}
			}

			var hits, inside int
			err = pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE edge_index = 1 AND kind = 'area' AND osm_type = 'r' AND osm_id = $3)
FROM public.access_crossings(ARRAY[$1::bigint,$2::bigint], ARRAY[1,1,2,2],
     ARRAY[11.7003,11.7007,11.7023,11.7027]::float8[], ARRAY[57.1002,57.1002,57.1002,57.1002]::float8[], 0)`,
				way301(0, 5), way301(0, 6), id).Scan(&hits, &inside)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if tc.marked {
				want = 1
			}
			if hits != want || inside != want {
				t.Errorf("crossings total/inside from relation %d = %d/%d, want %d each", id, hits, inside, want)
			}
		})
	}
}
