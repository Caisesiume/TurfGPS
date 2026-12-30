package accessload

import (
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func parkingFile300() constructed {
	return constructed{
		nodes: []osmNode{{id: 1}, {id: 2, lon: 8}, {id: 3, lon: 8, lat: 8}, {id: 4, lat: 8}},
		ways: []osmWay{
			{id: 10, nodes: []int64{1, 2, 3}},
			{id: 11, nodes: []int64{1, 4, 3}},
			{id: 12, nodes: []int64{1, 2, 3, 4, 1}, tags: map[string]string{"amenity": "parking", "area": "yes", "parking": "surface"}},
			{id: 13, nodes: []int64{1, 2}, tags: map[string]string{"highway": "service"}},
		},
		rels: []osmRelation{{id: 12, ways: []int64{10, 11}, tags: map[string]string{"type": "multipolygon", "amenity": "parking"}}},
	}
}

func TestParkingAreasIndependent(t *testing.T) {
	t.Parallel()
	ex := readSite(t, parkingFile300())
	if len(ex.parkingAreas) != 2 || len(ex.Ways)+len(ex.Areas)+len(ex.Junctions) != 0 || ex.AreaFeatures+ex.WayFeatures != 0 {
		t.Fatalf("unexpected evidence %+v", ex)
	}
	for i, a := range ex.parkingAreas {
		if a.id != 12 || a.kind != "wr"[i] {
			t.Fatalf("typed identity %+v", a)
		}
		checkParkingCoverage(t, a.wkt, 2, 3, true)
	}
}

func TestParkingAreasWithheld(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*constructed){
		"marked": func(e *constructed) {
			e.ways[2].tags["access"] = "private"
			e.rels[0].tags["vehicle:forward"] = "private"
		},
		"level":             func(e *constructed) { e.ways[2].tags["layer"] = "0"; e.rels[0].tags["level"] = "1" },
		"unsupported":       func(e *constructed) { e.ways[2].tags["parking"] = "underground"; e.rels[0].tags["type"] = "boundary" },
		"missing":           func(e *constructed) { e.ways[2].nodes[2] = 99; e.rels[0].ways = append(e.rels[0].ways, 99) },
		"open":              func(e *constructed) { e.ways[2].nodes = e.ways[2].nodes[:4]; e.ways[1].nodes = []int64{1, 4} },
		"unsupported role":  func(e *constructed) { e.rels[0].ways = []int64{12}; e.rels[0].perimeter = 12 },
		"restricted member": func(e *constructed) { e.rels[0].ways = []int64{12}; e.ways[2].tags["access"] = "customers" },
		"duplicate identities": func(e *constructed) {
			e.ways = append(e.ways, e.ways[2])
			e.rels = append(e.rels, e.rels[0])
		},
		"unsupported parking parent before members": func(e *constructed) {
			e.rels = append([]osmRelation{{id: 9, tags: map[string]string{"type": "unknown", "amenity": "parking"}, ways: []int64{12}, relations: []int64{12}}}, e.rels...)
		},
		"parking parent without type after members": func(e *constructed) {
			e.rels = append(e.rels, osmRelation{id: 14, tags: map[string]string{"amenity": "parking"}, ways: []int64{12}, relations: []int64{12}})
		},
		"site before relation": func(e *constructed) {
			e.rels = append([]osmRelation{{id: 9, tags: map[string]string{"type": "site"}, ways: []int64{12}, relations: []int64{12}}}, e.rels...)
		},
		"site": func(e *constructed) {
			e.rels = append(e.rels, osmRelation{id: 14, tags: map[string]string{"type": "site", "access": "private"}, ways: []int64{12, 10}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := parkingFile300()
			change(&e)
			ex := readSite(t, e)
			if len(ex.parkingAreas) != 0 || len(ex.Skipped)+len(ex.SkippedWays) != 0 {
				t.Fatalf("unexpected evidence %+v", ex)
			}
			if name == "marked" && (len(ex.Areas) != 2 || ex.Areas[0].parkingWKT == "" || ex.Areas[1].parkingWKT == "") {
				t.Fatal("lost 0015 notice evidence")
			}
		})
	}
}

func TestParkingAreasHole(t *testing.T) {
	t.Parallel()
	reader := newParkingReader()
	rels := parkingRelations{&relationsPass{}, reader}
	ways := parkingWays{&waysPass{}, reader}
	outer := osmpbf.Way{ID: 1, Tags: map[string]string{"amenity": "parking"}, Nodes: []int64{1, 2, 3, 4, 1}}
	inner := osmpbf.Way{ID: 2, Nodes: []int64{5, 6, 7, 5}}
	for _, w := range []osmpbf.Way{outer, inner} {
		if err := rels.Way(w); err != nil {
			t.Fatal(err)
		}
	}
	r := osmpbf.Relation{ID: 3, Tags: map[string]string{"type": "multipolygon", "amenity": "parking"}, Members: []osmpbf.Member{
		{Type: osmpbf.MemberWay, Ref: 1, Role: "outer"},
		{Type: osmpbf.MemberWay, Ref: 2, Role: "inner"},
	}}
	if err := rels.Relation(r); err != nil {
		t.Fatal(err)
	}
	for _, w := range []osmpbf.Way{outer, inner} {
		if err := ways.Way(w); err != nil {
			t.Fatal(err)
		}
	}
	if err := ways.Relation(r); err != nil {
		t.Fatal(err)
	}
	points := reader.points(&nodesPass{})
	for i, c := range [][2]float64{{0, 0}, {8, 0}, {8, 8}, {0, 8}, {1, 1}, {5, 1}, {1, 5}, {20, 20}} {
		if err := points.Node(osmpbf.Node{ID: int64(i + 1), Longitude: c[0], Latitude: c[1]}); err != nil {
			t.Fatal(err)
		}
	}
	areas := reader.outlines(points.coords)
	if len(points.coords) != 7 || len(areas) != 1 || areas[0].kind != 'r' {
		t.Fatalf("coords %v areas %+v", points.coords, areas)
	}
	checkParkingCoverage(t, areas[0].wkt, 2, 2, false)
	checkParkingCoverage(t, areas[0].wkt, 6, 6, true)
}
