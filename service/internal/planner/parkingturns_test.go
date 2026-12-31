package planner

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestReadParkingTurns(t *testing.T) {
	a := parkingTurnState{warnedInterval{warnedArc{10, 0, 1, 2}, 0, 1}, 1}
	b := parkingTurnState{warnedInterval{warnedArc{20, 1, 2, 3}, 0, 1}, 2}
	other := parkingTurnState{a.part, 3}
	g := warnedParkingGraph{
		load:       AccessLoad{ID: 1, SHA256: strings.Repeat("a", 64)},
		version:    parkingGraphVersion{"car", "tiles"},
		lastCut:    map[warnedArc]int{a.part.arc: 1, b.part.arc: 1},
		parts:      map[warnedInterval]warnedParkingPart{a.part: {unmarked: true}, b.part: {marked: true}},
		origins:    warnedOrigins{states: []parkingTurnState{a}},
		legalTurns: map[parkingTurnState][]parkingTurnState{a: {b}, other: {b}},
	}
	const (
		first       = "10\t0\t1\t2\t0\t1\t1"
		second      = "20\t1\t2\t3\t0\t1\t2"
		turn        = first + "\t" + second
		unreachable = "10\t0\t1\t2\t0\t1\t3\t" + second
	)
	partition := strings.Repeat("b", 64)
	check := func(name string, want []publishedParkingTurn, rows ...string) {
		t.Helper()
		artifact := fmt.Sprintf("turns-v1\t1\t%s\tcar\ttiles\t%s\t%d\n", g.load.SHA256, partition, len(rows))
		for _, row := range rows {
			artifact += row + "\n"
		}
		got, ok := readParkingTurns(strings.NewReader(artifact), g, partition)
		if want == nil {
			if ok || got.turns != nil {
				t.Errorf("%s: accepted or retained turns %+v", name, got)
			}
			return
		}
		if !ok || got.load != g.load || got.version != g.version || got.turns == nil || !slices.Equal(got.turns, want) {
			t.Errorf("%s: got %+v, ok %t, want %v", name, got, ok, want)
		}
	}
	check("publisher order", []publishedParkingTurn{{other, b}, {a, b}}, unreachable, turn)
	check("missing unreachable history", nil, turn)
	check("duplicate", nil, turn, unreachable, turn)
	check("wrong outgoing history", nil, turn, strings.TrimSuffix(unreachable, "2")+"4")
	check("short row", nil, turn, first)
	check("extra field", nil, turn, unreachable+"\t1")
	check("zero history", nil, turn, strings.TrimSuffix(unreachable, "2")+"0")
	delete(g.legalTurns, other)
	delete(g.parts, b.part)
	check("unsupported destination", nil, turn)
	g.parts[b.part] = warnedParkingPart{marked: true}
	check("candidate omitted history", nil, turn, unreachable)
	g.legalTurns = map[parkingTurnState][]parkingTurnState{b: {a}}
	check("nonadjacent even when candidate agrees", nil, second+"\t"+first)
	clear(g.legalTurns)
	check("explicit empty inventory", []publishedParkingTurn{})
}
