package parkingexport

import (
	"slices"
	"strings"
	"testing"
)

func TestEngineInventoryHistoricalTurn(t *testing.T) {
	// Controlled slice of relation 2911511 from the Valhalla turn fixture.
	v := Version{42, strings.Repeat("a", 64), "car", "tiles", "cuts"}
	states := []State{
		{1298044815, 1, 504394601, 314759192, 0, 1, 1},
		{220168920, 0, 314759192, 25599379, 0, 1, 1},
		{28638795, 0, 314759192, 1759742085, 0, 1, 1},
	}
	rows := []Expansion{{From: 3, DeadEnd: true}, {From: 1, Allowed: []int{3}, Denied: []int{2}}, {From: 2, DeadEnd: true}}
	want := "engine-v1\t42\t" + v.Extract + "\tcar\ttiles\tcuts\t3\n" +
		"1\t1298044815\t1\t504394601\t314759192\t0\t1\t1\t3\n" +
		"2\t220168920\t0\t314759192\t25599379\t0\t1\t1\t-\n" +
		"3\t28638795\t0\t314759192\t1759742085\t0\t1\t1\t-\n"
	got, err := EngineInventory(v, states, rows)
	if err != nil || string(got) != want {
		t.Fatalf("got %q, %v", got, err)
	}
	rows[1].Denied = nil
	if got, err := EngineInventory(v, states, rows); err == nil || got != nil {
		t.Fatalf("accepted missing left decision: %q, %v", got, err)
	}
}

func TestEngineInventoryCoverage(t *testing.T) {
	v := Version{1, strings.Repeat("b", 64), "auto", "tile", "cut"}
	states := []State{
		{10, 0, 1, 2, 0, 1, 1}, {10, 0, 1, 2, 1, 2, 2},
		{11, 0, 2, 3, 0, 1, 1}, {10, 0, 1, 2, 1, 2, 1},
		{10, 0, 1, 2, 0, 1, 2}, {11, 0, 2, 3, 0, 1, 2},
	}
	rows := []Expansion{
		{From: 1, Allowed: []int{4}},
		{From: 2, Denied: []int{6, 3}, DeadEnd: true},
		{From: 3, DeadEnd: true},
		{From: 4, Allowed: []int{6, 3}},
		{From: 5, Allowed: []int{2}},
		{From: 6, DeadEnd: true},
	}
	got, err := EngineInventory(v, states, rows)
	if err != nil || !strings.Contains(string(got), "\t3,6\n") || rows[3].Allowed[0] != 6 {
		t.Fatalf("unordered results: %q %v", got, err)
	}
	shuffled := slices.Clone(rows)
	slices.Reverse(shuffled)
	shuffled[2].Allowed = []int{3, 6}
	shuffled[4].Denied = []int{3, 6}
	if other, err := EngineInventory(v, states, shuffled); err != nil || string(other) != string(got) {
		t.Fatalf("changed inventory: %q %v", other, err)
	}

	reject := func(t *testing.T, v Version, s []State, r []Expansion) {
		t.Helper()
		if data, err := EngineInventory(v, s, r); err == nil || data != nil {
			t.Fatalf("accepted %q, %v", data, err)
		}
	}
	reject(t, Version{}, states, rows)
	reject(t, v, nil, nil)
	reject(t, v, states, rows[:5])
	reject(t, v, states, append(slices.Clone(rows), rows[0]))
	for name, change := range map[string]func([]State, []Expansion){
		"duplicate source":         func(_ []State, r []Expansion) { r[5].From = 3 },
		"unknown source":           func(_ []State, r []Expansion) { r[5].From = 7 },
		"zero source":              func(_ []State, r []Expansion) { r[0].From = 0 },
		"swapped sources":          func(_ []State, r []Expansion) { r[0].From, r[4].From = 5, 1 },
		"missing history decision": func(_ []State, r []Expansion) { r[1].Denied = []int{3} },
		"duplicate denial":         func(_ []State, r []Expansion) { r[1].Denied = []int{3, 3} },
		"duplicate allowed":        func(_ []State, r []Expansion) { r[3].Allowed = []int{6, 6} },
		"both outcomes":            func(_ []State, r []Expansion) { r[3].Denied = []int{3} },
		"unknown target":           func(_ []State, r []Expansion) { r[1].Denied = []int{3, 7} },
		"impossible denial":        func(_ []State, r []Expansion) { r[2].Denied = []int{1} },
		"impossible allowed":       func(_ []State, r []Expansion) { r[3].Allowed = []int{1, 3} },
		"extra cut denial":         func(_ []State, r []Expansion) { r[0].Denied = []int{2} },
		"denied continuation":      func(_ []State, r []Expansion) { r[0] = Expansion{From: 1, Denied: []int{4}, DeadEnd: true} },
		"implicit terminal":        func(_ []State, r []Expansion) { r[5].DeadEnd = false },
		"implicit blocked":         func(_ []State, r []Expansion) { r[1].DeadEnd = false },
		"false terminal":           func(_ []State, r []Expansion) { r[3].DeadEnd = true },
		"duplicate state":          func(s []State, _ []Expansion) { s[5] = s[2] },
		"invalid identity":         func(s []State, _ []Expansion) { s[5].Way = 0 },
		"broken cut":               func(s []State, _ []Expansion) { s[3].Hi = 3 },
	} {
		t.Run(name, func(t *testing.T) { s, r := slices.Clone(states), slices.Clone(rows); change(s, r); reject(t, v, s, r) })
	}
}
