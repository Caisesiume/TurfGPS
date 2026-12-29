package accessload

import (
	"encoding/binary"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// #301's cases are constructed extracts, written by each test into its own
// directory and read by ReadFile, the loader's first act, as `turfgps
// load-access-markings` reads the file it is given. They are never merged into
// the committed extract: each test counts the warnings its own case logs
// (`internal/valhalla/testdata/README.md`). They follow the rules of
// the synthetic cases there: every id is 9×10¹⁸ or above, in a range named for
// the story — nodes 9×10¹⁸ + 301,000 + 100c + k, ways 9×10¹⁸ + 30,100 + 20c + k,
// relations 9×10¹⁸ + 3,010 + c — and every way carries the note below. A
// relation carries one only where its case allows: AC1's carries `type` alone.

const note301 = "synthetic, not from OpenStreetMap: TurfGPS #301 test case"

func node301(c, k int) int64 { return synthetic + 301_000 + int64(c)*100 + int64(k) }
func way301(c, k int) int64  { return synthetic + 30_100 + int64(c)*20 + int64(k) }
func rel301(c int) int64     { return synthetic + 3_010 + int64(c) }

// A protocol-buffer encoder for constructed extracts, the reader's inverse, as
// `internal/osmpbf`'s own tests build theirs.

func pbVarint(v uint64) []byte {
	var b []byte
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}

	return append(b, byte(v))
}

func pbZig(v int64) uint64 { return uint64((v << 1) ^ (v >> 63)) }

func pbUint(num int, v uint64) []byte { return append(pbVarint(uint64(num<<3)), pbVarint(v)...) }

func pbBytes(num int, b []byte) []byte {
	return append(append(pbVarint(uint64(num<<3|2)), pbVarint(uint64(len(b)))...), b...)
}

func pbPacked(num int, vs ...uint64) []byte {
	var b []byte
	for _, v := range vs {
		b = append(b, pbVarint(v)...)
	}

	return pbBytes(num, b)
}

func pbFrame(typ string, data []byte) []byte {
	blob := pbBytes(1, data)
	header := append(pbBytes(1, []byte(typ)), pbUint(3, uint64(len(blob)))...)

	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(header)))

	return append(append(size[:], header...), blob...)
}

type osmNode struct {
	id       int64
	lat, lon float64
	tags     map[string]string
}

type osmWay struct {
	id    int64
	nodes []int64
	tags  map[string]string
}

type osmRelation struct {
	id        int64
	tags      map[string]string
	extraTags [][2]string // ordered repeats that a map cannot represent
	nodes     []int64
	ways      []int64
	perimeter int64 // ID in ways with role perimeter
	relations []int64
}

// constructed is an extract built in a test: its nodes, ways and relations,
// written in that order, as a sorted file holds them.
type constructed struct {
	nodes []osmNode
	ways  []osmWay
	rels  []osmRelation
}

// write writes the extract as an .osm.pbf file of one header block and one
// data block, and returns its path.
func (e constructed) write(t *testing.T) string {
	t.Helper()

	strs := []string{""}
	index := map[string]uint64{"": 0}

	str := func(s string) uint64 {
		if i, ok := index[s]; ok {
			return i
		}

		index[s] = uint64(len(strs))
		strs = append(strs, s)

		return index[s]
	}

	tagFields := func(tags map[string]string, extra ...[2]string) []byte {
		var keys, vals []uint64

		for _, k := range slices.Sorted(maps.Keys(tags)) {
			keys, vals = append(keys, str(k)), append(vals, str(tags[k]))
		}
		for _, pair := range extra {
			keys, vals = append(keys, str(pair[0])), append(vals, str(pair[1]))
		}

		return append(pbPacked(2, keys...), pbPacked(3, vals...)...)
	}

	var nodes, ways, rels []byte

	for _, n := range e.nodes {
		msg := pbUint(1, pbZig(n.id))
		if len(n.tags) != 0 {
			msg = append(msg, tagFields(n.tags)...)
		}

		msg = append(msg, pbUint(8, pbZig(int64(math.Round(n.lat*1e7))))...)
		nodes = append(nodes, pbBytes(1, append(msg, pbUint(9, pbZig(int64(math.Round(n.lon*1e7))))...))...)
	}

	for _, w := range e.ways {
		var refs []uint64

		var prev int64
		for _, n := range w.nodes {
			refs, prev = append(refs, pbZig(n-prev)), n
		}

		msg := append(append(pbUint(1, uint64(w.id)), tagFields(w.tags)...), pbPacked(8, refs...)...)
		ways = append(ways, pbBytes(3, msg)...)
	}

	for _, r := range e.rels {
		var roles, refs, types []uint64

		var prev int64
		for _, n := range r.nodes {
			roles, refs, types, prev = append(roles, str("")), append(refs, pbZig(n-prev)), append(types, 0), n
		}

		for _, w := range r.ways {
			role := "outer"
			if w == r.perimeter {
				role = "perimeter"
			} else if r.tags["type"] == "site" {
				role = ""
			}

			roles, refs, types, prev = append(roles, str(role)), append(refs, pbZig(w-prev)), append(types, 1), w
		}

		for _, m := range r.relations {
			roles, refs, types, prev = append(roles, str("")), append(refs, pbZig(m-prev)), append(types, 2), m
		}

		msg := append(pbUint(1, uint64(r.id)), tagFields(r.tags, r.extraTags...)...)
		msg = append(append(append(msg, pbPacked(8, roles...)...), pbPacked(9, refs...)...), pbPacked(10, types...)...)
		rels = append(rels, pbBytes(4, msg)...)
	}

	var table []byte
	for _, s := range strs {
		table = append(table, pbBytes(1, []byte(s))...)
	}

	block := pbBytes(1, table)
	for _, g := range [][]byte{nodes, ways, rels} {
		if len(g) != 0 {
			block = append(block, pbBytes(2, g)...)
		}
	}

	file := append(pbFrame("OSMHeader", pbBytes(4, []byte("OsmSchema-V0.6"))), pbFrame("OSMData", block)...)

	path := filepath.Join(t.TempDir(), "constructed.osm.pbf")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// ringCase is case c: four nodes at the corners of a square, two open ways
// that together close it — way 1 through nodes 1, 2, 3 and way 2 through 3, 4,
// 1 — and a closed way 3 round all four, and the relation, naming the ways
// members names. Each way's tags are the note and those given.
func ringCase(c int, rel map[string]string, members []int, wayTags map[int]map[string]string) constructed {
	lat := 57.100 + 0.002*float64(c)

	e := constructed{nodes: []osmNode{
		{id: node301(c, 1), lat: lat, lon: 11.700}, {id: node301(c, 2), lat: lat, lon: 11.701},
		{id: node301(c, 3), lat: lat + 0.001, lon: 11.701}, {id: node301(c, 4), lat: lat + 0.001, lon: 11.700},
	}}

	for k, nodes := range map[int][]int{1: {1, 2, 3}, 2: {3, 4, 1}, 3: {1, 2, 3, 4, 1}} {
		tags := map[string]string{"note": note301}
		for key, v := range wayTags[k] {
			tags[key] = v
		}

		w := osmWay{id: way301(c, k), tags: tags}
		for _, n := range nodes {
			w.nodes = append(w.nodes, node301(c, n))
		}

		e.ways = append(e.ways, w)
	}

	slices.SortFunc(e.ways, func(a, b osmWay) int { return int(a.id - b.id) })

	if rel != nil {
		r := osmRelation{id: rel301(c), tags: rel}
		for _, k := range members {
			r.ways = append(r.ways, way301(c, k))
		}

		e.rels = []osmRelation{r}
	}

	return e
}

// TestAnOldStyleAreaRelationIsSkippedWithAWarning holds #301's AC1 and AC2
// (`RD-087`, `RD-093`) as ADR-0009 now reads them: an area relation carrying no
// key that defines a feature, one of whose member ways carries an access key
// and is neither an area nor a road, is skipped with one warning naming the
// relation, the reason and the way, and the load continues, the way read into
// access_way with its own marking; the N1 cases are the sentinel's on PR #306.
// Case 20's two member ways both carry the marking, and the relation is still
// warned of once. AC2's third case, a marked open `highway=service` member,
// makes no warning since the Owner's decision on PR #306 and is held in
// TestAnOldStyleAreaRelationWhoseMarkedMembersAreRoadsIsRead. Each case's
// extract read without its relation is read with nothing logged, so the
// warning is the relation's and nothing else in the file's.
func TestAnOldStyleAreaRelationIsSkippedWithAWarning(t *testing.T) {
	t.Parallel()

	private := map[string]string{"access": "private"}

	for _, tc := range []struct {
		name string
		c    int
		rel  map[string]string
		way2 map[string]string
	}{
		{"AC1: a multipolygon carrying only type, its marked member no highway way",
			0, map[string]string{"type": "multipolygon"}, nil},
		{"AC2: a boundary carrying only type",
			1, map[string]string{"type": "boundary"}, nil},
		{"AC2: a multipolygon also carrying name, note, source:geometry and fixme",
			2, map[string]string{"type": "multipolygon", "name": "Kundparkering", "note": "outer ring tagged", "source:geometry": "survey", "fixme": "move tags to the relation"}, nil},
		// The sentinel's N1 on PR #306: a key that defines no feature hides
		// no marking.
		{"N1: a multipolygon also carrying area=yes",
			7, map[string]string{"type": "multipolygon", "area": "yes"}, nil},
		{"N1: a multipolygon also carrying layer=-1",
			8, map[string]string{"type": "multipolygon", "layer": "-1"}, nil},
		{"N1: a multipolygon also carrying alt_name",
			9, map[string]string{"type": "multipolygon", "alt_name": "Kundparkering"}, nil},
		{"N1: a multipolygon also carrying old_name",
			10, map[string]string{"type": "multipolygon", "old_name": "Kundparkering"}, nil},
		{"N1: a multipolygon also carrying wikidata",
			11, map[string]string{"type": "multipolygon", "wikidata": "Q1"}, nil},
		{"ADR-0009: a multipolygon carrying only type, both its member ways marked",
			20, map[string]string{"type": "multipolygon"}, private},
	} {
		e := ringCase(tc.c, tc.rel, []int{1, 2}, map[int]map[string]string{1: private, 2: tc.way2})

		alone := e
		alone.rels = nil

		premise, logged, err := readLogged(alone.write(t))
		if err != nil || len(logged) != 0 {
			t.Fatalf("%s: the premise does not hold: the extract without its relation is not read with nothing logged: %v, %+v", tc.name, err, logged)
		}

		if !slices.ContainsFunc(premise.Ways, func(w Way) bool { return w.ID == way301(tc.c, 1) }) {
			t.Fatalf("%s: the premise does not hold: way %d is not read as a way carrying an access key", tc.name, way301(tc.c, 1))
		}

		ex, logged, err := readLogged(e.write(t))
		holdSkipped(t, tc.name, ex, logged, err, skipWant{"relation", rel301(tc.c), SkipOldStyleMarkedMember, way301(tc.c, 1)})
		holdMarked(t, tc.name, ex, way301(tc.c, 1), "access", "private")
	}
}

// TestAnAreaRelationThatIsNotOldStyleIsRead holds #301's AC3: a relation
// describing a feature of its own is not old-style, so its marked open member
// is read as a way and the relation, carrying no access key, draws no area;
// and a relation whose only marked member is a closed way without a `highway`
// key reads, the closed way taken as an area of its own. Neither logs a
// warning.
func TestAnAreaRelationThatIsNotOldStyleIsRead(t *testing.T) {
	t.Parallel()

	t.Run("a multipolygon carrying landuse=residential", func(t *testing.T) {
		t.Parallel()

		e := ringCase(4, map[string]string{"type": "multipolygon", "landuse": "residential"}, []int{1, 2},
			map[int]map[string]string{1: {"highway": "service", "access": "private"}})

		ex, logged, err := readLogged(e.write(t))
		if err != nil || len(logged) != 0 {
			t.Fatalf("the extract is not read with nothing logged: %v, %+v", err, logged)
		}

		if !slices.ContainsFunc(ex.Ways, func(w Way) bool { return w.ID == way301(4, 1) }) {
			t.Errorf("way %d is not read among the ways carrying an access key, want it in access_way", way301(4, 1))
		}

		if slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == 'r' }) || ex.AreaFeatures != int64(len(ex.Areas)) {
			t.Errorf("the areas read are %+v from %d features, want no relation among them", ex.Areas, ex.AreaFeatures)
		}
	})

	t.Run("a multipolygon carrying area:highway, a top-level key of a dependent element", func(t *testing.T) {
		t.Parallel()

		e := ringCase(14, map[string]string{"type": "multipolygon", "area:highway": "pedestrian"}, []int{1, 2},
			map[int]map[string]string{1: {"highway": "residential", "vehicle": "no"}})

		ex, logged, err := readLogged(e.write(t))
		if err != nil || len(logged) != 0 {
			t.Fatalf("the extract is not read with nothing logged: %v, %+v", err, logged)
		}

		if !slices.ContainsFunc(ex.Ways, func(w Way) bool { return w.ID == way301(14, 1) }) {
			t.Errorf("way %d is not read among the ways carrying an access key, want it in access_way", way301(14, 1))
		}
	})

	t.Run("a multipolygon carrying only type, its marked member a closed way", func(t *testing.T) {
		t.Parallel()

		e := ringCase(5, map[string]string{"type": "multipolygon"}, []int{3},
			map[int]map[string]string{3: {"access": "private"}})

		ex, logged, err := readLogged(e.write(t))
		if err != nil || len(logged) != 0 {
			t.Fatalf("the extract is not read with nothing logged: %v, %+v", err, logged)
		}

		if !slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == 'w' && a.ID == way301(5, 3) }) {
			t.Errorf("the closed way %d is not read as an area, want it in access_area; the areas are %+v", way301(5, 3), ex.Areas)
		}

		if slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == 'r' }) || ex.AreaFeatures != int64(len(ex.Areas)) {
			t.Errorf("the areas read are %+v from %d features, want no relation among them", ex.Areas, ex.AreaFeatures)
		}
	})
}

// TestAnOldStyleAreaRelationWhoseMarkedMembersAreRoadsIsRead holds the
// Owner's decision on PR #306, which settles the developer's F1: a marked
// member way that is itself a road, carrying `highway`, keeps its marking as a
// road's, read into access_way where the route reads it, and does not make
// the relation old-style. Case 15 is relation 14945917's shape (Luleå,
// `name=Skoterförbudsområde`): a multipolygon carrying `snowmobile=no`, an
// access key outside the twelve, whose open outer ways are an ice road tagged
// `highway=pedestrian` and `motor_vehicle=no`. Case 3 is AC2's third case, an
// open `highway=service` member carrying `access=private`, which the decision
// reverses. In each the road is read marked, the relation draws no area, and
// nothing is logged.
func TestAnOldStyleAreaRelationWhoseMarkedMembersAreRoadsIsRead(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		c       int
		rel     map[string]string
		road    map[string]string
		key     string
		members []int
	}{
		{"F1: relation 14945917's shape, an ice road of highway=pedestrian and motor_vehicle=no",
			15, map[string]string{"type": "multipolygon", "name": "Skoterförbudsområde", "snowmobile": "no"},
			map[string]string{"highway": "pedestrian", "motor_vehicle": "no"}, "motor_vehicle", []int{1, 2}},
		{"AC2's third case: an open highway=service member carrying access=private",
			3, map[string]string{"type": "multipolygon"},
			map[string]string{"highway": "service", "access": "private"}, "access", []int{1}},
	} {
		wayTags := map[int]map[string]string{}
		for _, k := range tc.members {
			wayTags[k] = tc.road
		}

		e := ringCase(tc.c, tc.rel, []int{1, 2}, wayTags)

		ex, logged, err := readLogged(e.write(t))
		if err != nil || len(logged) != 0 {
			t.Errorf("%s: the extract is not read with nothing logged: %v, %+v", tc.name, err, logged)

			continue
		}

		for _, k := range tc.members {
			holdMarked(t, tc.name, ex, way301(tc.c, k), tc.key, tc.road[tc.key])
		}

		if slices.ContainsFunc(ex.Areas, func(a Area) bool { return a.Type == 'r' }) || ex.AreaFeatures != int64(len(ex.Areas)) {
			t.Errorf("%s: the areas read are %+v from %d features, want no relation among them", tc.name, ex.Areas, ex.AreaFeatures)
		}
	}
}

// TestARoadBesideAMarkedNonRoadMemberIsSkippedWithAWarning holds the other
// half of the Owner's decision on PR #306: only a marked member that is no
// road makes the check. Case 16's relation, carrying only `type`, names a road
// carrying `highway=pedestrian` and `motor_vehicle=no` and an open way carrying
// `access=private` and no `highway` key. The relation is skipped with one
// warning naming the open way, not the road, and both ways keep their own
// markings (ADR-0009). The same relation whose second way carries no key is
// read with nothing logged, so the warning is the non-road member's.
func TestARoadBesideAMarkedNonRoadMemberIsSkippedWithAWarning(t *testing.T) {
	t.Parallel()

	road := map[string]string{"highway": "pedestrian", "motor_vehicle": "no"}
	rel := map[string]string{"type": "multipolygon"}

	if _, logged, err := readLogged(ringCase(16, rel, []int{1, 2}, map[int]map[string]string{1: road}).write(t)); err != nil || len(logged) != 0 {
		t.Fatalf("the premise does not hold: the relation naming the road and an unmarked way is not read with nothing logged: %v, %+v", err, logged)
	}

	e := ringCase(16, rel, []int{1, 2}, map[int]map[string]string{1: road, 2: {"access": "private"}})

	ex, logged, err := readLogged(e.write(t))
	holdSkipped(t, "case 16", ex, logged, err, skipWant{"relation", rel301(16), SkipOldStyleMarkedMember, way301(16, 2)})
	holdMarked(t, "case 16", ex, way301(16, 1), "motor_vehicle", "no")
	holdMarked(t, "case 16", ex, way301(16, 2), "access", "private")
}

// TestAnOldStyleAreaRelationMissingAMemberIsSkippedWithAWarning holds #301's
// AC8 (`RD-093`, the lead's ruling on PR #306) as ADR-0009 now reads it: an
// old-style area relation naming a way the file does not hold, as one clipped
// at the extract's edge may, is skipped with one warning naming the relation
// and the way, since the missing way cannot be checked for a marking. Case 6's
// held way carries no key; case 17's is a road carrying `access=private`, whose
// marking is its own and which lifts no warning (`RD-093`, the second ladder
// edge). Case 21's held way carries `access=private` and no `highway` key, so
// the relation has two reasons and is still warned of once, by the first
// found. The same extract holding the way is read with nothing logged, but in
// case 21, so the warning is the missing way's.
func TestAnOldStyleAreaRelationMissingAMemberIsSkippedWithAWarning(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		c    int
		way1 map[string]string
		want SkipReason
	}{
		{"AC8: the held way carries no access key", 6, nil, SkipMissingWay},
		{"AC8: the held way is a road carrying access=private", 17, map[string]string{"highway": "service", "access": "private"}, SkipMissingWay},
		{"ADR-0009: the held way carries access=private and no highway key", 21, map[string]string{"access": "private"}, SkipOldStyleMarkedMember},
	} {
		whole := ringCase(tc.c, map[string]string{"type": "multipolygon"}, []int{1, 2}, map[int]map[string]string{1: tc.way1})

		if _, logged, err := readLogged(whole.write(t)); err != nil || (tc.want == SkipMissingWay && len(logged) != 0) {
			t.Fatalf("%s: the premise does not hold: the extract holding every member way is not read with nothing logged: %v, %+v", tc.name, err, logged)
		}

		clipped := whole
		clipped.ways = slices.DeleteFunc(slices.Clone(whole.ways), func(w osmWay) bool { return w.id == way301(tc.c, 2) })

		member := way301(tc.c, 2)
		if tc.want == SkipOldStyleMarkedMember {
			member = way301(tc.c, 1)
		}

		ex, logged, err := readLogged(clipped.write(t))
		holdSkipped(t, tc.name, ex, logged, err, skipWant{"relation", rel301(tc.c), tc.want, member})

		if v, ok := tc.way1["access"]; ok {
			holdMarked(t, tc.name, ex, way301(tc.c, 1), "access", v)
		}
	}
}

// TestAnOldStyleAreaRelationNamingARelationIsSkippedWithAWarning holds #301's
// AC7 (`RD-093`, the sentinel's N2 on PR #306 and the lead's ruling on it) as
// ADR-0009 now reads it: an old-style area relation naming a relation as a
// member is skipped with one warning naming both, as a relation carrying a key
// is. The guard checks the ways an old-style relation names, not a member
// relation's, and a marking on those may be the area's. Case 12's relation
// names relation 9×10¹⁸ + 3,013, a `type=collection` naming case 12's ways, so
// the marking sits on a way of the member relation's. Case 18's is the same
// but that its one member way carrying an access key is a road,
// `highway=service` and `access=private`, which the relation also names
// directly, so a road member lifting the warning, against the second ladder
// edge, is caught whichever way it reaches the guard; its member relation is
// 9×10¹⁸ + 3,029. No case 13 or 19 is built. The extract without the case's
// relation, and with it describing a feature of its own, are each read with
// nothing logged, so the warning is the old-style rule's.
func TestAnOldStyleAreaRelationNamingARelationIsSkippedWithAWarning(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		c, sub int
		way1   map[string]string
		direct []int64
	}{
		{"AC7: the marked way of the member relation carries no highway key", 12, 13, map[string]string{"access": "private"}, nil},
		{"AC7: the marked member way is a road", 18, 19, map[string]string{"highway": "service", "access": "private"}, []int64{way301(18, 1)}},
	} {
		sub := osmRelation{id: rel301(tc.sub), tags: map[string]string{"type": "collection"}, ways: []int64{way301(tc.c, 1), way301(tc.c, 2)}}

		with := func(tags map[string]string) constructed {
			e := ringCase(tc.c, nil, nil, map[int]map[string]string{1: tc.way1})
			if tags != nil {
				e.rels = append(e.rels, osmRelation{id: rel301(tc.c), tags: tags, ways: tc.direct, relations: []int64{rel301(tc.sub)}})
			}

			e.rels = append(e.rels, sub)

			return e
		}

		alone, logged, err := readLogged(with(nil).write(t))
		if err != nil || len(logged) != 0 {
			t.Fatalf("%s: the premise does not hold: the extract without relation %d is not read with nothing logged: %v, %+v", tc.name, rel301(tc.c), err, logged)
		}

		if !slices.ContainsFunc(alone.Ways, func(w Way) bool { return w.ID == way301(tc.c, 1) }) {
			t.Fatalf("%s: the premise does not hold: way %d is not read as a way carrying an access key", tc.name, way301(tc.c, 1))
		}

		if _, logged, err := readLogged(with(map[string]string{"type": "multipolygon", "landuse": "residential"}).write(t)); err != nil || len(logged) != 0 {
			t.Fatalf("%s: the premise does not hold: the extract with relation %d describing a feature is not read with nothing logged: %v, %+v", tc.name, rel301(tc.c), err, logged)
		}

		ex, logged, err := readLogged(with(map[string]string{"type": "multipolygon"}).write(t))
		holdSkipped(t, tc.name, ex, logged, err, skipWant{"relation", rel301(tc.c), SkipRelationMember, rel301(tc.sub)})
		holdMarked(t, tc.name, ex, way301(tc.c, 1), "access", "private")
	}
}

// TestWhichRelationsAreOldStyle holds the test the lead's ruling on PR #306
// sets: an area relation is old-style unless it carries a key of featureKeys,
// the top-level keys of the wiki's `Top-level tag`. Every other key, names,
// housekeeping, `area`, `layer`, `wikidata` and a lifecycle prefix among them,
// leaves it old-style. A relation carrying an access key never reaches the
// test: it is read as an area of its own.
func TestWhichRelationsAreOldStyle(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		tags map[string]string
		want bool
	}{
		{map[string]string{"type": "multipolygon"}, true},
		{map[string]string{"type": "multipolygon", "name": "x", "name:en": "x", "created_by": "JOSM", "source": "survey", "source:date": "2020"}, true},
		{map[string]string{"type": "boundary", "note": "x", "note:sv": "x", "fixme": "x", "FIXME": "x"}, true},
		{map[string]string{"type": "multipolygon", "area": "yes", "layer": "-1", "alt_name": "x", "old_name": "x", "wikidata": "Q1"}, true},
		{map[string]string{"type": "multipolygon", "name_1": "x", "notes": "x", "wikipedia": "sv:x", "ref": "1"}, true},
		{map[string]string{"type": "multipolygon", "disused:amenity": "parking", "surface": "asphalt"}, true},
		{map[string]string{"type": "multipolygon", "snowmobile": "no"}, true},
		{map[string]string{"type": "multipolygon", "landuse": "residential"}, false},
		{map[string]string{"type": "multipolygon", "amenity": "parking", "area": "yes"}, false},
		{map[string]string{"type": "boundary", "boundary": "administrative", "admin_level": "8"}, false},
		{map[string]string{"type": "multipolygon", "area:highway": "pedestrian"}, false},
		{map[string]string{"type": "multipolygon", "building:part": "yes"}, false},
		{map[string]string{"type": "multipolygon", "piste:type": "nordic"}, false},
	} {
		if got := oldStyleTags(tc.tags); got != tc.want {
			t.Errorf("oldStyleTags(%v) is %v, want %v", tc.tags, got, tc.want)
		}
	}

	if len(featureKeys) != 50 {
		t.Errorf("featureKeys holds %d keys, want the 50 the wiki's Top-level tag lists at revision 2875567: 33 for standalone elements and 17 for dependent ones", len(featureKeys))
	}
}
