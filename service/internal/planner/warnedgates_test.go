package planner

import "testing"

func TestMatchesWarnedGates(t *testing.T) {
	a := Marked{Kind: "barrier", OSMType: "n", OSMID: 11}
	b := Marked{Kind: "barrier", OSMType: "n", OSMID: 12}
	way := Marked{Kind: "way", OSMType: "w", OSMID: 11}
	area := Marked{Kind: "area", OSMType: "r", OSMID: 12}
	span := func(from, to float64) SourceSpan {
		return SourceSpan{WayID: 7, A: 11, B: 12, From: from, To: to, GateA: true, GateB: true}
	}
	swapped := span(0, 1)
	swapped.GateA = false
	for _, tc := range []struct {
		name  string
		marks []Marked
		trace []SourceSpan
		want  bool
	}{
		{"missing gate", []Marked{a, b}, []SourceSpan{span(0, .5)}, false},
		{"new gate", []Marked{a}, []SourceSpan{span(0, 1)}, false},
		{"same count different node", []Marked{a}, []SourceSpan{swapped}, false},
		{"other features cannot supply gates", []Marked{way, area}, []SourceSpan{span(0, 1)}, false},
		{"neither endpoint reached", []Marked{way, area}, []SourceSpan{span(.25, .75)}, true},
		{"reverse departure", []Marked{b}, []SourceSpan{span(1, .5)}, true},
		{"reverse arrival", []Marked{a}, []SourceSpan{span(.5, 0)}, true},
		{"duplicate display", []Marked{a, a}, []SourceSpan{span(0, .5)}, true},
		{"repeated passage", []Marked{a, b}, []SourceSpan{span(0, 1), span(1, 0)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesWarnedGates(Leg{Warned: true, Marked: tc.marks}, tc.trace); got != tc.want {
				t.Fatalf("matchesWarnedGates = %v, want %v", got, tc.want)
			}
		})
	}
}
