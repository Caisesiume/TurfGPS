package planner

import "testing"

func TestWarnedBound(t *testing.T) {
	load := AccessLoad{ID: 1, SHA256: "extract"}
	arc := warnedArc{way: 12, segment: 1, from: 30, to: 31}
	part := func(lo, hi int) warnedInterval { return warnedInterval{arc, lo, hi} }
	leg := func(roads ...warnedInterval) warnedTraversal {
		return warnedTraversal{load: load, complete: true, roads: roads}
	}
	through := func(id int64, roads ...warnedInterval) warnedTraversal {
		v := leg(roads...)
		v.gates = []int64{id}
		return v
	}

	// The no-stop leg passes gate 30 and finishes partway down the
	// unmarked road beyond it. The cut at 4 is the proposed stop.
	base := through(30, part(0, 7))
	in, out := through(30, part(0, 4)), leg(part(4, 7))
	reverse := part(4, 7)
	reverse.arc.from, reverse.arc.to = arc.to, arc.from
	otherWay := part(4, 7)
	otherWay.arc.way++
	otherOccurrence := part(4, 7)
	otherOccurrence.arc.segment++
	incomplete, missingID, missingDigest := base, base, base
	incomplete.complete = false
	missingID.load.ID = 0
	missingDigest.load.SHA256 = ""
	reload, changed := out, out
	reload.load.ID++
	changed.load.SHA256 += "-changed"
	for _, tc := range []struct {
		name string
		base warnedTraversal
		legs []warnedTraversal
		want bool
	}{
		{"marked road alone", leg(part(0, 7)), []warnedTraversal{leg(part(0, 4)), out}, true},
		{"extra marked road", through(30), []warnedTraversal{through(30), out}, false},
		{"split at stop", base, []warnedTraversal{in, out}, true},
		{"public leg before gate", base, []warnedTraversal{leg(), in, out}, true},
		{"same way beyond destination", base, []warnedTraversal{in, leg(part(4, 8))}, false},
		{"second gate", base, []warnedTraversal{in, through(32, part(4, 7))}, false},
		{"leave and reenter", base, []warnedTraversal{in, through(30), through(30, part(4, 7))}, false},
		{"alternate gate", base, []warnedTraversal{through(32, part(0, 4)), out}, false},
		{"different way", base, []warnedTraversal{in, leg(otherWay)}, false},
		{"repeated node pair", base, []warnedTraversal{in, leg(otherOccurrence)}, false},
		{"reverse", base, []warnedTraversal{in, leg(reverse)}, false},
		{"overlap across legs", base, []warnedTraversal{in, leg(part(3, 6))}, false},
		{"overlap within leg", base, []warnedTraversal{through(30, part(0, 4), part(2, 3)), out}, false},
		{"baseline gap", through(30, part(0, 3), part(4, 7)), []warnedTraversal{in, out}, false},
		{"baseline split differently", through(30, part(0, 2), part(2, 7)), []warnedTraversal{in, out}, true},
		{"second pass covered", through(30, part(0, 7), part(3, 4)), []warnedTraversal{in, leg(part(3, 7))}, true},
		{"second pass short", through(30, part(0, 7), part(3, 4)), []warnedTraversal{in, leg(part(2, 7))}, false},
		{"gate twice covered", warnedTraversal{load: load, complete: true, gates: []int64{30, 30}}, []warnedTraversal{through(30), through(30)}, true},
		{"incomplete baseline", incomplete, []warnedTraversal{in, out}, false},
		{"missing load ID", missingID, []warnedTraversal{missingID}, false},
		{"missing digest", missingDigest, []warnedTraversal{missingDigest}, false},
		{"missing baseline", warnedTraversal{}, []warnedTraversal{in, out}, false},
		{"empty baseline", leg(), []warnedTraversal{leg(), leg()}, false},
		{"missing legs", base, nil, false},
		{"incomplete public evidence", base, []warnedTraversal{base, {load: load}}, false},
		{"republished", base, []warnedTraversal{in, reload}, false},
		{"changed digest", base, []warnedTraversal{in, changed}, false},
		{"invalid gate", through(0), []warnedTraversal{leg(), leg()}, false},
		{"invalid interval", base, []warnedTraversal{in, leg(part(5, 4))}, false},
		{"empty interval", base, []warnedTraversal{in, leg(part(4, 4))}, false},
		{"missing arc", through(30, warnedInterval{lo: 0, hi: 2}), []warnedTraversal{leg(), leg()}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := withinWarnedBound(tc.base, tc.legs); got != tc.want {
				t.Fatalf("withinWarnedBound = %v, want %v", got, tc.want)
			}
		})
	}
}
