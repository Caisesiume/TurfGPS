package planner

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestReadParkingReview(t *testing.T) {
	const entry = "entry\t91\t3\t12\t13\t1\t2\t7"
	const exit = "exit\t91\t3\t13\t12\t0\t1\t9"
	partition := strings.Repeat("b", 64)
	load := AccessLoad{ID: 42, SHA256: strings.Repeat("a", 64)}
	in := warnedArc{way: 91, segment: 3, from: 12, to: 13}
	out := warnedArc{way: 91, segment: 3, from: 13, to: 12}
	a := parkingTurnState{warnedInterval{in, 1, 2}, 7}
	b := parkingTurnState{warnedInterval{out, 0, 1}, 9}
	g := warnedParkingGraph{
		load:    load,
		version: parkingGraphVersion{"car", "tiles"},
		lastCut: map[warnedArc]int{in: 2, out: 2},
		parts: map[warnedInterval]warnedParkingPart{
			a.part:      {unmarked: true},
			b.part:      {unmarked: true},
			{in, 0, 1}:  {marked: true},
			{out, 1, 2}: {marked: true},
		},
	}
	read := func(rows ...string) (reviewedEntrances, bool) {
		header := fmt.Sprintf("review-v1\t42\t%s\tcar\ttiles\t%s\t%d\n", load.SHA256, partition, len(rows))
		return readParkingReview(strings.NewReader(header+strings.Join(rows, "\n")+"\n"), g, partition)
	}
	r, ok := read(exit, entry)
	want := reviewedEntrances{load, g.version, []parkingTurnState{a}, []parkingTurnState{b}}
	if !ok || !reflect.DeepEqual(r, want) || !reflect.DeepEqual(g.reviewed, reviewedEntrances{}) {
		t.Fatalf("review = %+v, ok = %v, graph review = %+v", r, ok, g.reviewed)
	}
	g.reviewed = r
	g.origins = warnedOrigins{load, true, []parkingTurnState{a}}
	if !g.matchesEntrances() {
		t.Fatal("matching independent origins rejected")
	}
	for _, other := range []parkingTurnState{b, {a.part, 8}, {warnedInterval{in, 0, 1}, 7}} {
		g.origins.states[0] = other
		if g.matchesEntrances() {
			t.Errorf("accepted mismatched origin %+v", other)
		}
	}
	// Distinct histories on one atom are distinct approaches. Only the
	// history explicitly reviewed for exit should seed the return search.
	otherHistory := parkingTurnState{a.part, 8}
	both, ok := read(entry, "entry\t91\t3\t12\t13\t1\t2\t8", strings.Replace(entry, "entry", "exit", 1))
	if !ok || !reflect.DeepEqual(both.exits, []parkingTurnState{a}) {
		t.Fatal("explicit exit lost or additional exit inferred")
	}
	g.reviewed = both
	g.origins.states = []parkingTurnState{otherHistory, a}
	if !g.matchesEntrances() {
		t.Fatal("distinct reviewed approach histories lost")
	}
	g.parts[b.part] = warnedParkingPart{marked: true, unmarked: true}
	if partial, ok := read(entry, exit); ok || !reflect.DeepEqual(partial, reviewedEntrances{}) {
		t.Fatal("ambiguous marking accepted")
	}
	g.parts[b.part] = warnedParkingPart{unmarked: true}
	for name, rows := range map[string][]string{
		"no entry":         {exit},
		"no exit":          {entry},
		"duplicate entry":  {entry, exit, entry},
		"duplicate exit":   {entry, exit, exit},
		"unknown role":     {entry, exit, strings.Replace(entry, "entry", "Entry", 1)},
		"extra column":     {entry, exit + "\t1"},
		"missing history":  {entry, "exit\t91\t3\t13\t12\t0\t1"},
		"zero history":     {entry, "exit\t91\t3\t13\t12\t0\t1\t0"},
		"wrong occurrence": {strings.Replace(entry, "\t3\t", "\t4\t", 1), exit},
		"marked entry":     {strings.Replace(entry, "\t1\t2\t", "\t0\t1\t", 1), exit},
		"marked exit":      {entry, strings.Replace(exit, "\t0\t1\t", "\t1\t2\t", 1)},
	} {
		if partial, ok := read(rows...); ok || !reflect.DeepEqual(partial, reviewedEntrances{}) {
			t.Errorf("%s returned %+v, ok = %v", name, partial, ok)
		}
	}
}
