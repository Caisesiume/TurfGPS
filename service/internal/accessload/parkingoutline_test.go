package accessload

import (
	"strings"
	"testing"

	"github.com/peterstace/simplefeatures/geom"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestParkingOutlineOwnTags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		tags map[string]string
		want bool
	}{
		{"inherited", map[string]string{"amenity": "parking"}, false},
		{"other amenity", map[string]string{"amenity": "school", "access": "private"}, false},
		{"specific override", map[string]string{"amenity": "parking", "access": "customers", "motorcar": "yes"}, false},
		{"directional", map[string]string{"amenity": "parking", "access": "yes", "vehicle:forward": "private"}, true},
		{"customers", map[string]string{"amenity": "parking", "access": "customers"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := siteCase("private", way303+2)
			e.ways[2].tags = tc.tags
			e.rels[0].relations = []int64{siteID303 + 1}
			tags := map[string]string{"type": "multipolygon"}
			for k, v := range tc.tags {
				tags[k] = v
			}
			e.rels = append(e.rels, osmRelation{id: siteID303 + 1, tags: tags, ways: []int64{way303, way303 + 1}})
			ex := readSite(t, e)
			if len(ex.Areas) != 2 {
				t.Fatalf("areas: %d", len(ex.Areas))
			}
			for _, a := range ex.Areas {
				if a.parkingRestricted != tc.want || (a.parkingWKT != "") != tc.want {
					t.Errorf("%c: restricted=%v outline=%q", a.Type, a.parkingRestricted, a.parkingWKT)
				}
				if tc.name == "inherited" && !siteMarked(a.Values) {
					t.Error("lost site restriction")
				}
				if tc.want {
					checkParkingCoverage(t, a.parkingWKT, 11.002, 57.002, true)
				}
			}
		})
	}
}

func checkParkingCoverage(t *testing.T, wkt string, x, y float64, want bool) {
	t.Helper()
	g, err := geom.UnmarshalWKT(wkt)
	if err != nil || !strings.HasPrefix(wkt, "MULTIPOLYGON") || geom.Intersects(g, geom.NewPointXY(x, y).AsGeometry()) != want {
		t.Fatalf("unexpected coverage at %v,%v for %q: %v", x, y, wkt, err)
	}
}

func TestParkingOutlineUnsupportedKeepsExclusion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		kind    string
		partial bool
	}{
		{"missing way", "multipolygon", true},
		{"nested relation", "multipolygon", true},
		{"unsupported role", "multipolygon", false},
		{"boundary", "boundary", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := ringCase(278, map[string]string{"type": tc.kind, "amenity": "parking", "access": "private"}, []int{1, 2}, nil)
			r := &e.rels[0]
			switch tc.name {
			case "missing way":
				r.ways = append(r.ways, way301(278, 4))
			case "nested relation":
				r.relations = []int64{r.id + 1}
			case "unsupported role":
				r.perimeter = r.ways[0]
			}
			ex, _, err := readLogged(e.write(t))
			if err != nil || len(ex.Areas) != 1 || ex.AreaFeatures != 1 {
				t.Fatalf("expected one retained area: %v, %v", ex, err)
			}
			a := ex.Areas[0]
			if !a.parkingRestricted || a.parkingWKT != "" || a.partial != tc.partial || !siteMarked(a.Values) || len(a.Lines) != 2 {
				t.Fatalf("unexpected parking evidence or changed exclusion: %+v", a)
			}
		})
	}
}

func TestParkingOutlineRings(t *testing.T) {
	t.Parallel()
	p := nodesPass{coords: map[int64][2]float64{
		1: {0, 0}, 2: {8, 0}, 3: {8, 8}, 4: {0, 8},
		5: {1, 1}, 6: {1, 7}, 7: {7, 7}, 8: {7, 1},
		9: {2, 2}, 10: {3, 2}, 11: {3, 3}, 12: {2, 3},
		13: {10, 0}, 14: {12, 0}, 15: {12, 2}, 16: {10, 2},
		17: {179, 1}, 18: {-179, 1}, 19: {179, 2}, 20: {0, 0},
	}}
	outer := []int64{1, 2, 3, 4, 1}
	hole := []int64{5, 6, 7, 8, 5}
	island := []int64{9, 10, 11, 12, 9}
	separate := []int64{13, 14, 15, 16, 13}

	rels := relationsPass{members: map[int64]bool{}}
	r := osmpbf.Relation{ID: 1, Tags: map[string]string{"type": "multipolygon", "amenity": "parking", "access": "customers"}}
	parts := [][]int64{{5, 6, 7}, island, {3, 4, 1}, separate, {5, 8, 7}, {3, 2, 1}}
	for i, role := range []string{"inner", "outer", "outer", "outer", "inner", "outer"} {
		r.Members = append(r.Members, osmpbf.Member{Type: osmpbf.MemberWay, Ref: int64(i + 1), Role: role})
	}
	if err := rels.Relation(r); err != nil || len(rels.areas) != 1 {
		t.Fatalf("read relation: %v", err)
	}
	wkt := p.parkingOutline(parts, rels.areas[0].parkingRoles)
	checkParkingCoverage(t, wkt, 0.5, 0.5, true)
	checkParkingCoverage(t, wkt, 1, 2, true)
	checkParkingCoverage(t, wkt, 1.5, 2, false)
	checkParkingCoverage(t, wkt, 2.5, 2.5, true)
	checkParkingCoverage(t, wkt, 9, 1, false)
	checkParkingCoverage(t, wkt, 11, 1, true)

	for _, tc := range []struct {
		name  string
		parts [][]int64
		roles string
	}{
		{"no role", [][]int64{outer}, ""},
		{"unknown role", [][]int64{outer}, "perimeter"},
		{"mixed roles", [][]int64{{1, 2, 3}, {3, 4, 1}}, "outer inner"},
		{"orphan hole", [][]int64{outer, separate}, "outer inner"},
		{"nested outer", [][]int64{outer, hole}, "outer outer"},
		{"crossing", [][]int64{outer, {5, 13, 14, 5}}, "outer outer"},
		{"touching", [][]int64{outer, {1, 5, 6, 1}}, "outer inner"},
		{"branch", [][]int64{outer, outer}, "outer outer"},
		{"self crossing", [][]int64{{1, 3, 2, 4, 1}}, "outer"},
		{"different closing id", [][]int64{{1, 2, 3, 4, 20}}, "outer"},
		{"missing node", [][]int64{{1, 2, 21, 1}}, "outer"},
		{"dateline", [][]int64{{17, 18, 19, 17}}, "outer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.parkingOutline(tc.parts, strings.Split(tc.roles, " ")); got != "" {
				t.Fatalf("unsupported outline %q", got)
			}
		})
	}
}

func TestParkingOutlineCandidatePairs(t *testing.T) {
	t.Parallel()
	var rings []parkingRing
	for i := range 256 {
		x := float64(i) - 128
		rings = append(rings, parkingRing{geom.NewPolygonXY([]float64{x, 0, x + 0.5, 0, x + 0.5, 1, x, 1, x, 0}), "outer"})
	}
	// A hole in ring 128 and a triangle touching ring 129 at one vertex.
	rings = append(rings,
		parkingRing{geom.NewPolygonXY([]float64{0.1, 0.1, 0.4, 0.1, 0.1, 0.4, 0.1, 0.1}), "inner"},
		parkingRing{geom.NewPolygonXY([]float64{1.5, 1, 1.8, 1, 1.5, 2, 1.5, 1}), "outer"},
	)
	var checks, nested, touching int
	ok := checkParkingPairs(rings, func(i, j int) bool {
		checks++
		switch [2]int{i, j} {
		case [2]int{128, 256}:
			nested++
		case [2]int{129, 257}:
			touching++
		}
		return true
	})
	if !ok || checks != 2 || nested != 1 || touching != 1 {
		t.Fatalf("geometry checks = %d, nested = %d, touching = %d", checks, nested, touching)
	}
}

func TestParkingOutlineDisjointWithOverlappingBounds(t *testing.T) {
	t.Parallel()
	rings := []parkingRing{
		{geom.NewPolygonXY([]float64{0, 0, 3, 0, 0, 3, 0, 0}), "outer"},
		{geom.NewPolygonXY([]float64{3, 3, 1, 3, 3, 1, 3, 3}), "outer"},
	}
	wkt := parkingMultiPolygon(rings)
	checkParkingCoverage(t, wkt, 1, 1, true)
	checkParkingCoverage(t, wkt, 1.75, 1.75, false)
	checkParkingCoverage(t, wkt, 2.5, 2.5, true)
}
