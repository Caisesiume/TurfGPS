package valhalla

import (
	"fmt"
	"maps"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

// viaWayWalk annotates a continuous DirectedPath in the independently checked
// component. Only whole forward ways and one unconditional restriction are
// supported. The engine witnesses and pinned inventory still establish coverage.
func viaWayWalk(ways map[int64]osmpbf.Way, r osmpbf.Relation, path []Segment) ([]parkingexport.State, error) {
	if r.ID <= 0 || r.ConflictingTags || !maps.Equal(r.Tags, map[string]string{"type": "restriction", "restriction": "no_left_turn"}) || len(r.Members) != 3 {
		return nil, fmt.Errorf("unsupported restriction %d", r.ID)
	}
	validWay := func(id int64) bool {
		w := ways[id]
		return id > 0 && w.ID == id && len(w.Nodes) >= 2 && w.Tags["oneway"] == "yes"
	}
	var members [3]osmpbf.Way
	for i, role := range []string{"from", "via", "to"} {
		m := r.Members[i]
		if m.Type != osmpbf.MemberWay || m.Role != role || !validWay(m.Ref) {
			return nil, fmt.Errorf("invalid %s member %+v", role, m)
		}
		members[i] = ways[m.Ref]
	}
	from, via, to := members[0], members[1], members[2]
	if from.ID == via.ID || via.ID == to.ID || from.ID == to.ID ||
		from.Nodes[len(from.Nodes)-1] != via.Nodes[0] || via.Nodes[len(via.Nodes)-1] != to.Nodes[0] {
		return nil, fmt.Errorf("invalid restriction chain %d", r.ID)
	}

	if len(path) == 0 || path[0].Way == via.ID {
		return nil, fmt.Errorf("missing approach to via way %d", via.ID)
	}
	walk := make([]parkingexport.State, 0, len(path))
	var previous int64
	restricted := false
	for len(path) > 0 {
		id := path[0].Way
		if restricted && id == to.ID {
			return nil, fmt.Errorf("walk violates restriction %d", r.ID)
		}
		nodes := ways[id].Nodes
		if !validWay(id) || len(path) < len(nodes)-1 || (len(walk) > 0 && walk[len(walk)-1].To != nodes[0]) {
			return nil, fmt.Errorf("unsupported, truncated or disconnected way %d", id)
		}
		restricted = previous == from.ID && id == via.ID
		history := 1
		if restricted {
			history = 2
		}
		for i, n := range nodes[1:] {
			s := path[i]
			if s != (Segment{Way: id, Index: i, From: nodes[i], To: n}) {
				return nil, fmt.Errorf("expected way %d segment %d, got %+v", id, i, s)
			}
			walk = append(walk, parkingexport.State{Way: s.Way, Segment: s.Index, From: s.From, To: s.To, Hi: 1, History: history})
		}
		previous = id
		path = path[len(nodes)-1:]
	}
	return walk, nil
}

func TestViaWayWalk(t *testing.T) {
	way := func(id int64, nodes ...int64) osmpbf.Way {
		return osmpbf.Way{ID: id, Nodes: nodes, Tags: map[string]string{"oneway": "yes"}}
	}
	ways := map[int64]osmpbf.Way{
		81: way(81, 1, 2, 3), 52: way(52, 4, 3), 36: way(36, 3, 5, 6),
		94: way(94, 6, 7), 45: way(45, 6, 8), 60: way(60, 8, 9), 72: way(72, 10, 1),
	}
	relation := func() osmpbf.Relation {
		return osmpbf.Relation{ID: 99, Tags: map[string]string{"type": "restriction", "restriction": "no_left_turn"}, Members: []osmpbf.Member{
			{Type: osmpbf.MemberWay, Role: "from", Ref: 81},
			{Type: osmpbf.MemberWay, Role: "via", Ref: 36},
			{Type: osmpbf.MemberWay, Role: "to", Ref: 94},
		}}
	}
	before, a, b := Segment{72, 0, 10, 1}, Segment{81, 0, 1, 2}, Segment{81, 1, 2, 3}
	other, v, w := Segment{52, 0, 4, 3}, Segment{36, 0, 3, 5}, Segment{36, 1, 5, 6}
	left, branch, end := Segment{94, 0, 6, 7}, Segment{45, 0, 6, 8}, Segment{60, 0, 8, 9}
	for _, tc := range []struct {
		name      string
		path      []Segment
		histories []int
	}{
		{"later approach", []Segment{before, a, b, v, w, branch, end}, []int{1, 1, 1, 2, 2, 1, 1}},
		{"other approach", []Segment{other, v, w, left}, []int{1, 1, 1, 1}},
		{"forbidden", []Segment{a, b, v, w, left}, nil},
		{"reset at bend", []Segment{w, left}, nil},
		{"missing approach", []Segment{v, w, left}, nil},
		{"partial from", []Segment{b, v, w, branch}, nil},
		{"truncated via", []Segment{a, b, v}, nil},
		{"skipped bend", []Segment{a, b, {36, 0, 3, 6}, branch}, nil},
		{"wrong index", []Segment{a, b, v, {36, 0, 5, 6}, branch}, nil},
		{"gap", []Segment{a, b, w, branch}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			walk, err := viaWayWalk(ways, relation(), tc.path)
			if tc.histories == nil {
				if err == nil {
					t.Fatalf("accepted %v", walk)
				}
				return
			}
			if err != nil || len(walk) != len(tc.path) {
				t.Fatalf("walk %v: %v", walk, err)
			}
			for i, s := range tc.path {
				want := parkingexport.State{Way: s.Way, Segment: s.Index, From: s.From, To: s.To, Hi: 1, History: tc.histories[i]}
				if walk[i] != want {
					t.Errorf("step %d: got %+v, want %+v", i, walk[i], want)
				}
			}
		})
	}
	// Changing only the relation must switch which approach is restricted.
	swapped := relation()
	swapped.Members[0].Ref = other.Way
	if _, err := viaWayWalk(ways, swapped, []Segment{other, v, w, left}); err == nil {
		t.Fatal("ignored changed from member")
	}
	if walk, err := viaWayWalk(ways, swapped, []Segment{a, b, v, w, left}); err != nil || len(walk) != 5 || walk[2].History != 1 || walk[3].History != 1 {
		t.Fatalf("former restricted approach: %v, %v", walk, err)
	}

	for name, change := range map[string]func(*osmpbf.Relation){
		"unsupported":     func(r *osmpbf.Relation) { r.Tags["restriction"] = "only_left_turn" },
		"exception":       func(r *osmpbf.Relation) { r.Tags["except"] = "motorcar" },
		"conflict":        func(r *osmpbf.Relation) { r.ConflictingTags = true },
		"missing to":      func(r *osmpbf.Relation) { r.Members = r.Members[:2] },
		"wrong role":      func(r *osmpbf.Relation) { r.Members[1].Role = "from" },
		"via node":        func(r *osmpbf.Relation) { r.Members[1].Type = osmpbf.MemberNode },
		"disconnected to": func(r *osmpbf.Relation) { r.Members[2].Ref = 60 },
	} {
		r := relation()
		change(&r)
		if _, err := viaWayWalk(ways, r, []Segment{other, v, w, left}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
