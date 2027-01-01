package parkingexport

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestReadTurns(t *testing.T) {
	v := Version{Load: 42, Extract: strings.Repeat("a", 64), Profile: "car", Tiles: "tiles", Partition: strings.Repeat("b", 64)}
	read := func(rows ...string) (map[int]State, []Turn, error) {
		header := fmt.Sprintf("engine-v1\t42\t%s\tcar\ttiles\t%s\t%d\n", v.Extract, v.Partition, len(rows))
		return ReadTurns(strings.NewReader(header+strings.Join(rows, "\n")+"\n"), v)
	}
	const first = "13\t0\t1\t2\t0\t1\t"
	const last = "13\t0\t1\t2\t1\t2\t"
	const one = "1\t" + first + "1\t"
	const two = "2\t" + last + "1\t"
	const exit = "3\t14\t0\t2\t3\t0\t1\t1\t-"
	const blocked = "4\t" + first + "2\t"
	const through = "5\t" + last + "2\t6"
	const straight = "6\t15\t0\t2\t4\t0\t1\t1\t-"
	states, turns, err := read(through, exit, blocked+"5", two+"6,3", straight, one+"2")
	want := []Turn{{1, 2}, {2, 3}, {2, 6}, {4, 5}, {5, 6}}
	if err != nil || len(states) != 6 || states[3].To != 3 || states[5].History != 2 || !slices.Equal(turns, want) {
		t.Fatalf("states=%v turns=%v err=%v", states, turns, err)
	}
	for name, rows := range map[string][]string{
		"missing cut":               {"1\t" + last + "1\t-"},
		"dead end at interior cut":  {one + "-", two + "-"},
		"history missing first cut": {one + "2", two + "-", "3\t" + last + "2\t-"},
		"reverse cut mismatch":      {one + "2", two + "-", "3\t13\t0\t2\t1\t0\t1\t1\t-"},
		"segment overflow":          {"1\t13\t2147483647\t1\t2\t0\t1\t1\t-"},
		"conflicting endpoints":     {one + "2", "2\t13\t0\t2\t3\t0\t1\t1\t-"},
		"missing list":              {strings.TrimSuffix(one, "\t")},
		"extra field":               {one + "-\t-"},
		"duplicate id":              {one + "2", "1\t" + last + "1\t-"},
		"duplicate state":           {one + "-", "2\t" + first + "1\t-"},
		"sparse ids":                {one + "-", exit},
		"noncanonical id":           {"0" + one + "-"},
		"bad state":                 {"1\t" + first + "0\t-"},
		"repeated successor":        {one + "2,2", two + "-"},
		"unknown":                   {one + "2"},
		"self":                      {one + "1"},
		"disconnected":              {one + "2", two + "3", "3\t14\t0\t9\t3\t0\t1\t1\t-"},
		"early exit":                {one + "3", two + "-", exit},
		"late entry":                {one + "2", two + "-", "3\t14\t0\t3\t1\t0\t1\t1\t2"},
		"skipped cut":               {one + "3", two + "3", "3\t13\t0\t1\t2\t2\t3\t1\t-"},
		"history splice":            {one + "5", two + "3", exit, blocked + "5", through, straight},
	} {
		t.Run(name, func(t *testing.T) {
			if s, edges, err := read(rows...); err == nil || s != nil || edges != nil {
				t.Fatalf("got %v %v %v", s, edges, err)
			}
		})
	}
	for _, bad := range []string{"", "0", "02", "+2", " 2", "2,", ",2", "-,2", "999999999999999999999999"} {
		if _, _, err := read(one+bad, two+"-"); err == nil {
			t.Errorf("accepted successors %q", bad)
		}
	}
}
