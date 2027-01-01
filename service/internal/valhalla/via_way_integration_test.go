//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const historyBase = 9000000000000300000

type historyFixture struct {
	points      map[int64]planner.Point
	ways        map[int64]osmpbf.Way
	restriction osmpbf.Relation
}

func (*historyFixture) Header(osmpbf.Header) error { return nil }

const historyPath = "testdata/goteborg-inom-vallgraven.osm.pbf"

// testdata/README.md pins the entire extract. Check the same bytes we decode,
// including information (such as repeated tag keys) lost in decoded maps.
const historySHA256 = "5de875e4739bde9a90528e7fb2f68a019a083a143e876358e7800fdd86c3fb97"

// Exact coordinates from testdata/via-way-history.osm let us detect aliases
// even when the foreign node precedes the synthetic nodes in the PBF.
var historyCoordinates = map[int64]planner.Point{
	historyBase + 1: {Latitude: 57.230, Longitude: 11.800},
	historyBase + 2: {Latitude: 57.227, Longitude: 11.806},
	historyBase + 3: {Latitude: 57.230, Longitude: 11.806},
	historyBase + 4: {Latitude: 57.2303, Longitude: 11.809},
	historyBase + 5: {Latitude: 57.230, Longitude: 11.812},
	historyBase + 6: {Latitude: 57.233, Longitude: 11.812},
	historyBase + 7: {Latitude: 57.230, Longitude: 11.818},
	historyBase + 8: {Latitude: 57.233, Longitude: 11.818},
	historyBase + 9: {Latitude: 57.236, Longitude: 11.812},
}

func historyWay(id int64) bool { return id >= historyBase+11 && id <= historyBase+17 }

func (f *historyFixture) Node(n osmpbf.Node) error {
	p := planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	want, local := historyCoordinates[n.ID]
	if !local {
		for id, point := range historyCoordinates {
			if p == point {
				return fmt.Errorf("node %d aliases history node %d", n.ID, id)
			}
		}
		return nil
	}
	if _, seen := f.points[n.ID]; seen || p != want || len(n.Tags) != 0 {
		return fmt.Errorf("duplicate or changed history node %+v", n)
	}
	f.points[n.ID] = p
	return nil
}

func (f *historyFixture) Way(w osmpbf.Way) error {
	if !historyWay(w.ID) {
		for _, id := range w.Nodes {
			if _, local := historyCoordinates[id]; local {
				return fmt.Errorf("extra way %d at history node %d", w.ID, id)
			}
		}
		return nil
	}
	if _, seen := f.ways[w.ID]; seen {
		return fmt.Errorf("duplicate history way %d", w.ID)
	}
	f.ways[w.ID] = w
	return nil
}

func (f *historyFixture) Relation(r osmpbf.Relation) error {
	if r.ID == historyBase+21 {
		if f.restriction.ID != 0 {
			return fmt.Errorf("duplicate history restriction %d", r.ID)
		}
		f.restriction = r
		return nil
	}
	for _, m := range r.Members {
		_, localNode := historyCoordinates[m.Ref]
		if (m.Type == osmpbf.MemberNode && localNode) ||
			(m.Type == osmpbf.MemberWay && historyWay(m.Ref)) ||
			(m.Type == osmpbf.MemberRelation && m.Ref == historyBase+21) {
			return fmt.Errorf("extra relation %d on history member %+v", r.ID, m)
		}
	}
	return nil
}

func (f *historyFixture) validate() error {
	if len(f.points) != len(historyCoordinates) {
		return fmt.Errorf("missing history nodes: %v", f.points)
	}
	r := f.restriction
	members := []osmpbf.Member{
		{Type: osmpbf.MemberWay, Ref: historyBase + 11, Role: "from"},
		{Type: osmpbf.MemberWay, Ref: historyBase + 13, Role: "via"},
		{Type: osmpbf.MemberWay, Ref: historyBase + 14, Role: "to"},
	}
	if r.ID != historyBase+21 || r.ConflictingTags || !maps.Equal(r.Tags, map[string]string{"type": "restriction", "restriction": "no_left_turn"}) || !slices.Equal(r.Members, members) {
		return fmt.Errorf("missing or changed via-way restriction: %+v", r)
	}
	tags := map[string]string{"oneway": "yes", "highway": "residential"}
	for id, nodes := range map[int64][]int64{
		11: {1, 3}, 12: {2, 3}, 13: {3, 4, 5}, 14: {5, 6}, 15: {5, 7}, 16: {7, 8, 6}, 17: {6, 9},
	} {
		for i, n := range nodes {
			nodes[i] = historyBase + n
		}
		w := f.ways[historyBase+id]
		if w.ID != historyBase+id || !maps.Equal(w.Tags, tags) || !slices.Equal(w.Nodes, nodes) {
			return fmt.Errorf("unexpected way %d: %+v", id, w)
		}
	}
	return nil
}

func decodeHistorySource(data []byte) (*historyFixture, string, error) {
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if digest != historySHA256 {
		return nil, "", fmt.Errorf("unexpected history extract SHA-256 %s", digest)
	}
	f := &historyFixture{points: make(map[int64]planner.Point), ways: make(map[int64]osmpbf.Way)}
	if err := osmpbf.Read(bytes.NewReader(data), f); err != nil {
		return nil, "", err
	}
	if err := f.validate(); err != nil {
		return nil, "", err
	}
	return f, digest, nil
}

func checkedHistorySource(t *testing.T, path string) (map[int64]osmpbf.Way, map[int64]planner.Point, string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, digest, err := decodeHistorySource(data)
	if err != nil {
		t.Fatal(err)
	}
	return f.ways, f.points, digest
}

func readHistoryFixture(t *testing.T) map[int64]planner.Point {
	t.Helper()
	_, points, _ := checkedHistorySource(t, historyPath)
	offsets := make(map[int64]planner.Point, len(points))
	for id, p := range points {
		offsets[id-historyBase] = p
	}
	return offsets
}

func TestViaWayHistoryFixture(t *testing.T) {
	ways, points, digest := checkedHistorySource(t, historyPath)
	if len(ways) != 7 || ways[historyBase+13].ID != historyBase+13 || !maps.Equal(points, historyCoordinates) || digest != historySHA256 {
		t.Fatal("wrong history source identities or digest")
	}
	offsets := readHistoryFixture(t)
	for id, point := range points {
		if offsets[id-historyBase] != point {
			t.Fatalf("wrong offset for %d", id)
		}
	}
}

// #300. Each directed segment belongs to exactly one fixture way.
// Match the original /route geometry, including the bend inside way 13.
// A fresh departure there has no evidence of the preceding entry.
func TestViaWayTurnHistory(t *testing.T) {
	points := readHistoryFixture(t)
	client, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		nodes []int64
	}{
		{"restricted entry detours", []int64{1, 3, 4, 5, 7, 8, 6, 9}},
		{"straight control", []int64{1, 3, 4, 5, 7}},
		{"alternate entry turns left", []int64{2, 3, 4, 5, 6, 9}},
		{"restricted entry to split", []int64{1, 3, 4}},
		{"alternate entry to split", []int64{2, 3, 4}},
		{"fresh departure turns left", []int64{4, 5, 6, 9}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids := tc.nodes
			shape := turnRouteShape(t, client, points, ids[0], ids[len(ids)-1])
			if !matchesTurnShape(points, shape, ids...) {
				t.Fatalf("route %v, want ordered fixture nodes %v", shape, ids)
			}
		})
	}
}

func TestHistoryFixtureRejectsExtraConnections(t *testing.T) {
	f := historyFixture{points: make(map[int64]planner.Point), ways: make(map[int64]osmpbf.Way)}
	for _, n := range []osmpbf.Node{
		{ID: 42, Latitude: 57.230, Longitude: 11.800},
		{ID: historyBase + 1, Latitude: 57.230, Longitude: 11.800, Tags: map[string]string{"barrier": "gate"}},
		{ID: historyBase + 1, Latitude: 57.231, Longitude: 11.800},
	} {
		if err := f.Node(n); err == nil {
			t.Errorf("accepted changed or aliased node %+v", n)
		}
	}
	if err := f.Way(osmpbf.Way{ID: 42, Nodes: []int64{100, historyBase + 4, 101}}); err == nil {
		t.Error("accepted extra way through the via bend")
	}
	for kind, offset := range map[osmpbf.MemberType]int64{
		osmpbf.MemberNode: 4, osmpbf.MemberWay: 15, osmpbf.MemberRelation: 21,
	} {
		r := osmpbf.Relation{ID: 43, Members: []osmpbf.Member{{Type: kind, Ref: historyBase + offset}}}
		if err := f.Relation(r); err == nil {
			t.Errorf("accepted extra relation on %d", offset)
		}
	}
}

func TestHistoryFixtureRejectsMalformedSource(t *testing.T) {
	data, err := os.ReadFile(historyPath)
	if err != nil {
		t.Fatal(err)
	}
	if f, digest, err := decodeHistorySource(data[:len(data)-1]); err == nil || f != nil || digest != "" {
		t.Fatal("returned evidence for a truncated extract")
	}
	// Change only the zlib compression-level hint and its check bits.
	// The same decoded component cannot attest to different source bytes.
	other := bytes.Replace(data, []byte{0x78, 0x9c}, []byte{0x78, 0x01}, 1)
	probe := historyFixture{points: make(map[int64]planner.Point), ways: make(map[int64]osmpbf.Way)}
	if err := osmpbf.Read(bytes.NewReader(other), &probe); err != nil {
		t.Fatal(err)
	}
	if err := probe.validate(); err != nil {
		t.Fatal(err)
	}
	if f, digest, err := decodeHistorySource(other); err == nil || f != nil || digest != "" {
		t.Fatal("returned evidence for a different extract")
	}

	for name, change := range map[string]func(*historyFixture) error{
		"duplicate node": func(f *historyFixture) error {
			return f.Node(osmpbf.Node{ID: historyBase + 1, Latitude: 57.230, Longitude: 11.800})
		},
		"duplicate way":           func(f *historyFixture) error { return f.Way(f.ways[historyBase+13]) },
		"duplicate restriction":   func(f *historyFixture) error { return f.Relation(f.restriction) },
		"missing node":            func(f *historyFixture) error { delete(f.points, historyBase+4); return f.validate() },
		"missing way":             func(f *historyFixture) error { delete(f.ways, historyBase+17); return f.validate() },
		"way tag":                 func(f *historyFixture) error { f.ways[historyBase+15].Tags["access"] = "no"; return f.validate() },
		"reverse":                 func(f *historyFixture) error { slices.Reverse(f.ways[historyBase+13].Nodes); return f.validate() },
		"conflicting restriction": func(f *historyFixture) error { f.restriction.ConflictingTags = true; return f.validate() },
		"wrong entry":             func(f *historyFixture) error { f.restriction.Members[0].Ref = historyBase + 12; return f.validate() },
	} {
		t.Run(name, func(t *testing.T) {
			f, _, err := decodeHistorySource(data)
			if err != nil {
				t.Fatal(err)
			}
			if change(f) == nil {
				t.Fatal("accepted malformed history source")
			}
		})
	}
}
