//go:build valhalla

package valhalla

import (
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

func (f *historyFixture) Node(n osmpbf.Node) error {
	if id := n.ID - historyBase; id >= 1 && id <= 9 {
		f.points[id] = planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	}
	return nil
}

func (f *historyFixture) Way(w osmpbf.Way) error {
	if id := w.ID - historyBase; id >= 11 && id <= 17 {
		f.ways[id] = w
	}
	return nil
}

func (f *historyFixture) Relation(r osmpbf.Relation) error {
	if r.ID == historyBase+21 {
		f.restriction = r
	}
	return nil
}

func readHistoryFixture(t *testing.T) map[int64]planner.Point {
	t.Helper()
	file, err := os.Open("testdata/goteborg-inom-vallgraven.osm.pbf")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	f := historyFixture{points: make(map[int64]planner.Point), ways: make(map[int64]osmpbf.Way)}
	if err := osmpbf.Read(file, &f); err != nil {
		t.Fatal(err)
	}
	r := f.restriction
	members := []osmpbf.Member{
		{Type: osmpbf.MemberWay, Ref: historyBase + 11, Role: "from"},
		{Type: osmpbf.MemberWay, Ref: historyBase + 13, Role: "via"},
		{Type: osmpbf.MemberWay, Ref: historyBase + 14, Role: "to"},
	}
	if r.ConflictingTags || !maps.Equal(r.Tags, map[string]string{"type": "restriction", "restriction": "no_left_turn"}) || !slices.Equal(r.Members, members) {
		t.Fatalf("missing or changed via-way restriction: %+v", r)
	}
	for id, nodes := range map[int64][]int64{
		11: {1, 3}, 12: {2, 3}, 13: {3, 4, 5}, 14: {5, 6}, 15: {5, 7}, 16: {7, 8, 6}, 17: {6, 9},
	} {
		for i, n := range nodes {
			nodes[i] = historyBase + n
		}
		w := f.ways[id]
		if w.Tags["oneway"] != "yes" || w.Tags["highway"] != "residential" || !slices.Equal(w.Nodes, nodes) {
			t.Fatalf("unexpected way %d: %+v", id, w)
		}
	}
	if len(f.points) != 9 {
		t.Fatalf("missing history nodes: %v", f.points)
	}
	return f.points
}

func TestViaWayHistoryFixture(t *testing.T) { readHistoryFixture(t) }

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
