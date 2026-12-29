package planner

import "testing"

func TestWarnedProof(t *testing.T) {
	load := AccessLoad{ID: 7, SHA256: "map"}
	area := func(id int64) StopFeature {
		return StopFeature{Kind: MappedParking, OSMType: "w", OSMID: id, Restriction: NoRestrictionRecorded, SiteChecked: true}
	}
	X, Y, Z := area(11), area(12), area(13)
	g := warnedParkingGraph{load: load, complete: true, lastCut: map[warnedArc]int{},
		parts: map[warnedInterval]warnedParkingPart{}, clearTurns: map[parkingTurnState][]parkingTurnState{}}
	road := func(id, from, to int64, areas ...StopFeature) warnedInterval {
		p := warnedInterval{warnedArc{way: id, from: from, to: to}, 0, 1}
		g.lastCut[p.arc] = 1
		g.parts[p] = warnedParkingPart{unmarked: true, within: areas}
		return p
	}
	state := func(p warnedInterval) parkingTurnState { return parkingTurnState{part: p, history: 1} }
	connect := func(a, b warnedInterval) { g.clearTurns[state(a)] = append(g.clearTurns[state(a)], state(b)) }
	public, site := road(1, 1, 2), road(2, 2, 3)
	x, backX := road(3, 3, 4, X), road(4, 4, 3, X)
	y, backY := road(5, 4, 5, Y), road(6, 5, 4, Y)
	direct, z, backZ := road(11, 3, 4, Z), road(7, 4, 6, Z), road(8, 6, 3, Z)
	g.stretch = []parkingTurnState{state(site)}
	connect(site, x)
	connect(x, backX)
	connect(x, y)
	connect(y, backY)
	connect(backY, backX)
	connect(site, direct)
	connect(direct, z)
	connect(x, z)
	connect(z, backZ)

	leg := func(parts ...warnedInterval) warnedTraversal {
		return warnedTraversal{load: load, complete: true, roads: parts}
	}
	gated := func(parts ...warnedInterval) warnedTraversal {
		v := leg(parts...)
		v.gates = []int64{2}
		return v
	}
	base := gated(site)
	stop := func(p warnedInterval, f StopFeature) warnedProofStop {
		return warnedProofStop{load: load, verifiedSystemStop: true, position: StoppingPosition{DrivingWayID: p.arc.way, Feature: f}}
	}
	sx, sy, sz := stop(x, X), stop(y, Y), stop(z, Z)
	check := func(name string, want bool, stops []warnedProofStop, legs ...warnedTraversal) {
		t.Helper()
		if got := g.provesBound(base, stops, legs); got != want {
			t.Errorf("%s: got %t, want %t", name, got, want)
		}
	}
	arrive, leave := gated(site, x), leg(backX)
	one := []warnedProofStop{sx}
	check("AC13 X", true, one, arrive, leave)
	check("AC13 Y alone", false, []warnedProofStop{sy}, gated(site, x, y), leg(backY, backX))
	check("AC13 Y through X", false, []warnedProofStop{sx, sy}, arrive, leg(y), leg(backY, backX))
	check("AC14 direct", true, []warnedProofStop{sz}, gated(site, direct, z), leg(backZ))
	check("AC14 shortcut without X stop", false, []warnedProofStop{sz}, gated(site, x, z), leg(backZ))
	both := []warnedProofStop{sx, sz}
	check("AC14 shortcut with X stop", true, both, arrive, leg(z), leg(backZ))
	check("AC14 both endpoints contribute", true, both, arrive, leg(backX, direct, z), leg(backZ))
	check("AC14 X not incident on final leg", false, both, arrive, leg(backX, direct, z), leg(backZ, x, backX))

	check("repeat gate across legs", false, one, arrive, gated(backX))
	extra := leg(backX)
	extra.gates = []int64{4}
	check("new parking gate", false, one, arrive, extra)
	check("repeat site road without gate", false, one, arrive, leg(backX, site))
	check("missing departure", false, one, arrive)
	bad := sx
	bad.verifiedSystemStop = false
	check("unresolved occurrence even on baseline", false, []warnedProofStop{bad}, base, leg())
	bad = sx
	bad.position.Feature.SiteChecked = false
	check("unchecked parking", false, []warnedProofStop{bad}, arrive, leave)
	bad = sx
	bad.load.ID++
	check("stale stop", false, []warnedProofStop{bad}, arrive, leave)
	stale := leave
	stale.load.SHA256 = "other"
	check("stale exempt leg", false, one, arrive, stale)
	g.load.ID++
	check("stale graph", false, one, arrive, leave)
	g.load = load

	// X on both sides supplies all the X travel. Only Y's own
	// direct clear entrance could justify the two remaining parts.
	sandwich := func(name string, want bool) {
		t.Helper()
		check(name, want, []warnedProofStop{sx, sy, sx}, arrive, leg(y), leg(backY), leave)
	}
	before := road(9, 2, 4, Y)
	connect(public, before)
	connect(before, y)
	sandwich("AC15 public approach", false)
	entry := road(10, 3, 4, Y)
	connect(site, entry)
	sandwich("AC17 interior gate blocks entry to y", false)
	connect(entry, y)
	sandwich("AC17 clear entrance permits shortcut via X", true)
	g.parts[entry] = warnedParkingPart{within: []StopFeature{Y}}
	sandwich("AC15 marked entrance", false)

	nested := sy
	nested.otherAreas = []StopFeature{X}
	check("AC16 overlap cannot extend outside X", false, []warnedProofStop{nested}, gated(site, x, y), leg(backY, backX))
	for _, p := range []warnedInterval{y, backY} {
		g.parts[p] = warnedParkingPart{unmarked: true, within: []StopFeature{X, Y}}
	}
	check("AC16 enclosing X reaches nested stop", true, []warnedProofStop{nested}, gated(site, x, y), leg(backY, backX))
}
