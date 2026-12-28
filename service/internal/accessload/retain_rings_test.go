package accessload

import (
	"log/slog"
	"reflect"
	"slices"
	"testing"
)

func TestRetainClosedRings(t *testing.T) {
	t.Parallel()
	const c = 71
	for _, tc := range []struct {
		name, kind    string
		members, want []int
		reason        SkipReason
	}{
		{"missing first", "multipolygon", []int{9, 3}, []int{3}, SkipMissingWay},
		{"reversed pair and attached branch", "boundary", []int{4, 2, 1}, []int{2, 1}, SkipRingNotClosed},
		{"bridge between rings and dangling tail", "multipolygon", []int{3, 4, 5, 6}, []int{3, 5}, SkipRingNotClosed},
		{"inner ring and missing node", "boundary", []int{7, 3, 5}, []int{3, 5}, SkipMissingNode},
		{"short member", "multipolygon", []int{8, 3}, []int{3}, SkipDegenerateRing},
		{"direct ways beside subrelation", "boundary", []int{3}, []int{3}, SkipRelationMember},
		{"no cycle", "multipolygon", []int{1, 4, 6}, nil, SkipRingNotClosed},
		{"old style", "multipolygon", []int{1, 5}, nil, SkipOldStyleMarkedMember},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tags := map[string]string{"type": tc.kind, "access": "private", "vehicle": "no"}
			if tc.reason == SkipOldStyleMarkedMember {
				tags = map[string]string{"type": tc.kind}
			}
			e := ringCase(c, tags, tc.members, map[int]map[string]string{1: {"access": "private"}})
			slices.Reverse(e.ways[1].nodes)
			if tc.reason == SkipRelationMember {
				e.rels[0].relations = []int64{rel301(c + 1)}
			}
			for i, pt := range [][2]float64{{.0002, .0002}, {.0002, .0008}, {.0008, .0005}, {.002, .002}} {
				e.nodes = append(e.nodes, osmNode{id: node301(c, i+5), lat: e.nodes[0].lat + pt[0], lon: e.nodes[0].lon + pt[1]})
			}
			for i, ns := range [][]int{{1, 5}, {5, 6, 7, 5}, {5, 8}, {1, 99, 1}, {1}} {
				w := osmWay{id: way301(c, i+4)}
				for _, n := range ns {
					w.nodes = append(w.nodes, node301(c, n))
				}
				e.ways = append(e.ways, w)
			}
			ex, logs, err := readLogged(e.write(t))
			if err != nil {
				t.Fatal(err)
			}
			if len(logs) != 1 || logs[0].attrs["osm_id"].Int64() != rel301(c) || logs[0].attrs["reason"].String() != string(tc.reason) || total(ex.Skipped) != 1 || ex.Skipped[tc.reason] != 1 {
				t.Fatalf("warnings %+v counts %v", logs, ex.Skipped)
			}
			holdMarked(t, tc.name, ex, way301(c, 1), "access", "private")
			if len(tc.want) == 0 {
				if len(ex.Areas) != 0 || ex.AreaFeatures != 0 {
					t.Fatalf("unexpected areas %+v", ex.Areas)
				}
				return
			}
			if len(ex.Areas) != 1 || ex.AreaFeatures != 1 {
				t.Fatalf("want one retained relation, got %d", len(ex.Areas))
			}
			a := ex.Areas[0]
			v, _ := valuesOf(tags)
			if a.Type != 'r' || a.ID != rel301(c) || a.Kind != tc.kind || !reflect.DeepEqual(a.Values, v) || len(a.Lines) != len(tc.want) {
				t.Fatalf("wrong retained area %+v", a)
			}
			for i, k := range tc.want {
				if a.Lines[i].Way != way301(c, k) {
					t.Fatalf("wrong member order %+v", a.Lines)
				}
			}
			// Even if polygonization yields no face, the original skip alone counts.
			h := &recording{}
			if err := skipUndrawn(slog.New(h), ex.Areas, []skipped{{'r', a.ID}}, ex.Skipped); err != nil || len(h.records) != 0 || total(ex.Skipped) != 1 {
				t.Fatalf("second skip %v %+v %v", err, h.records, ex.Skipped)
			}
		})
	}
}

func TestRetainedRingsLongBranch(t *testing.T) {
	t.Parallel()
	// A long path connects two triangles. No vertex has degree one, so
	// peeling loose ends would still leave every bridge in the drawing.
	const n int64 = 20000
	p := nodesPass{coords: map[int64][2]float64{}}
	members := map[int64][]int64{}
	r := areaRelation{id: 1, kind: "multipolygon"}
	r.values, _ = valuesOf(map[string]string{"access": "private"})
	for i := int64(1); i <= n; i++ {
		p.coords[i] = [2]float64{float64(i) / 1e5, float64(i % 2)}
		if i < n {
			members[i] = []int64{i, i + 1}
			r.ways = append(r.ways, i)
		}
	}
	members[n] = []int64{1, 3}
	members[n+1] = []int64{n, n - 2}
	r.ways = append(r.ways, n, n+1)
	a := p.retainedArea(r, members)
	var got []int64
	for _, line := range a.Lines {
		got = append(got, line.Way)
	}
	if !slices.Equal(got, []int64{1, 2, n - 2, n - 1, n, n + 1}) {
		t.Fatalf("expected just the two triangles, got %d lines", len(got))
	}
}
