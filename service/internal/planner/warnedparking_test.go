package planner

import (
	"maps"
	"testing"
)

func TestWarnedParking(t *testing.T) {
	load := AccessLoad{ID: 1, SHA256: "extract"}
	road := func(id, from, to int64) warnedInterval {
		return warnedInterval{warnedArc{way: id, segment: 1, from: from, to: to}, 0, 1}
	}
	public, stretch := road(1, 1, 2), road(8, 2, 3)
	x, link, y := road(2, 3, 4), road(3, 4, 5), road(4, 5, 6)
	entry, z := road(5, 3, 5), road(6, 3, 6)
	before := road(7, 2, 5)
	base := warnedTraversal{load: load, complete: true, roads: []warnedInterval{stretch}, gates: []int64{2}}
	area := func(id int64) StopFeature {
		return StopFeature{Kind: MappedParking, OSMType: "w", OSMID: id, Restriction: NoRestrictionRecorded, SiteChecked: true}
	}
	X, Y, Z := area(10), area(11), area(12)
	// X leads into Y. Y also touches the public road. Its private-side
	// entrance reaches only the first few metres before an internal gate.
	state := func(p warnedInterval) parkingTurnState { return parkingTurnState{p, 1} }
	g := warnedParkingGraph{
		stretch: []parkingTurnState{state(stretch)},
		load:    load, complete: true,
		parts: map[warnedInterval]warnedParkingPart{
			x: {true, []StopFeature{X}}, link: {true, []StopFeature{X, Y}},
			y: {true, []StopFeature{Y, Z}}, entry: {true, []StopFeature{Y}},
			before: {true, []StopFeature{Y}}, z: {true, []StopFeature{Z}},
		},
		clearTurns: map[parkingTurnState][]parkingTurnState{
			state(public): {state(before)}, state(before): {state(y)}, state(stretch): {state(x), state(entry), state(z)}, state(x): {state(link)}, state(link): {state(y)},
		},
	}
	g.legalTurns = maps.Clone(g.clearTurns)
	g.lastCut = map[warnedArc]int{}
	for _, p := range []warnedInterval{public, stretch, x, link, y, entry, z, before} {
		g.lastCut[p.arc] = 1
	}
	check := func(name string, areas []StopFeature, want ...warnedInterval) {
		t.Helper()
		got := g.allowed(base, areas)
		if len(got) != len(want) {
			t.Fatalf("%s: allowed %v, want %v", name, got, want)
		}
		for _, p := range want {
			if !got[p] {
				t.Fatalf("%s: missing %v", name, p)
			}
		}
	}
	check("no adjacent stop", nil)
	turns := g.clearTurns[state(stretch)]
	g.clearTurns[state(stretch)] = []parkingTurnState{state(x)}
	check("AC13 Y alone", []StopFeature{Y})
	check("AC13 both endpoints", []StopFeature{X, Y}, x, link)
	g.clearTurns[state(stretch)] = turns
	check("AC13 X alone", []StopFeature{X}, x, link)
	check("AC14 direct Z only", []StopFeature{Z}, z)
	check("AC15 and AC17 no entry beyond gate", []StopFeature{Y}, entry)
	check("AC16 overlap cannot join searches", []StopFeature{X, Y}, x, link, entry)
	g.clearTurns[parkingTurnState{entry, 2}] = []parkingTurnState{state(y)}
	g.legalTurns[parkingTurnState{entry, 2}] = []parkingTurnState{state(y)}
	check("different turn history", []StopFeature{Y}, entry)
	g.clearTurns[state(entry)] = []parkingTurnState{state(y)}
	g.legalTurns[state(entry)] = []parkingTurnState{state(y)}
	check("open Y", []StopFeature{Y}, entry, y)
	g.parts[entry] = warnedParkingPart{false, []StopFeature{Y}}
	check("AC15 marked entrance", []StopFeature{Y})
	g.parts[y] = warnedParkingPart{true, []StopFeature{Y, X}}
	check("AC16 outer X reaches nested stop", []StopFeature{X, Y}, x, link, y)
	g.lastCut[stretch.arc] = 2
	check("turn before reaching junction", []StopFeature{X})
	g.lastCut[stretch.arc] = 1
	g.stretch = nil
	check("unproven stretch", []StopFeature{X})
	g.stretch = []parkingTurnState{state(public)}
	check("off baseline", []StopFeature{Y})
	g.stretch = []parkingTurnState{state(stretch)}
	g.load.ID++
	check("different publication", []StopFeature{X})
}
