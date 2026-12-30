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
	g.legalTurns = map[parkingTurnState][]parkingTurnState{}
	legal := func(a, b parkingTurnState) { g.legalTurns[a] = append(g.legalTurns[a], b) }
	connect := func(a, b warnedInterval) {
		legal(state(a), state(b))
		g.clearTurns[state(a)] = append(g.clearTurns[state(a)], state(b))
	}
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
	connect(z, backZ)
	connect(backX, direct)
	connect(backZ, x)

	leg := func(parts ...warnedInterval) warnedTraversal {
		v := warnedTraversal{load: load, complete: true, roads: parts}
		for _, part := range parts {
			v.turns = append(v.turns, state(part))
		}
		return v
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
	both := []warnedProofStop{sx, sz}
	check("AC14 missing X to Z turn at stop", false, both, arrive, leg(z), leg(backZ))
	check("AC14 missing return turn inside drive", false, []warnedProofStop{sz}, gated(site, direct, z), leg(backZ, z, backZ))
	otherX := parkingTurnState{x, 2}
	legal(otherX, state(z))
	check("AC14 wrong incoming history at stop", false, both, arrive, leg(z), leg(backZ))
	connect(x, z)
	check("AC14 shortcut without X stop", false, []warnedProofStop{sz}, gated(site, x, z), leg(backZ))
	check("AC14 shortcut with X stop", true, both, arrive, leg(z), leg(backZ))
	check("AC14 both endpoints contribute", true, both, arrive, leg(backX, direct, z), leg(backZ))
	check("AC14 X not incident on final leg", false, both, arrive, leg(backX, direct, z), leg(backZ, x, backX))

	reset := leg(z)
	reset.turns[0].history = 2
	legal(reset.turns[0], state(backZ))
	check("history reset on departure", false, both, arrive, reset, leg(backZ))
	mismatch := gated(site, x)
	mismatch.turns[1] = state(direct)
	check("legal states for different roads", false, both, mismatch, leg(z), leg(backZ))
	missing := leg(backX)
	missing.turns = nil
	check("missing exempt state", false, one, arrive, missing)
	check("empty middle drive", false, both, arrive, leg(), leg(backX))
	legal(state(x), state(backZ))
	check("disjoint seam despite graph entry", false, both, arrive, leg(backZ), leg(x, backX))
	legal(state(z), state(direct))
	check("disjoint order inside drive", false, both, arrive, leg(z, direct, z), leg(backZ))
	base.turns[0].history = 2
	check("stretch history absent from comparison", false, one, arrive, leave)
	base.turns[0] = state(site)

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
	delete(g.legalTurns, state(entry))
	sandwich("AC17 clear alternate entrance lacks legal turn", false)
	legal(parkingTurnState{entry, 2}, state(y))
	sandwich("AC17 alternate entrance wrong history", false)
	legal(state(entry), state(y))
	g.parts[entry] = warnedParkingPart{within: []StopFeature{Y}}
	sandwich("AC15 marked entrance", false)

	nested := sy
	nested.otherAreas = []StopFeature{X}
	check("AC16 overlap cannot extend outside X", false, []warnedProofStop{nested}, gated(site, x, y), leg(backY, backX))
	for _, p := range []warnedInterval{y, backY} {
		g.parts[p] = warnedParkingPart{unmarked: true, within: []StopFeature{X, Y}}
	}
	check("AC16 enclosing X reaches nested stop", true, []warnedProofStop{nested}, gated(site, x, y), leg(backY, backX))

	// The gate at node 2 is counted on both drives. Its legal transition
	// is deliberately absent from the clear parking graph.
	legal(state(public), state(site))
	base = gated(public, site)
	check("legal marked crossing", true, one, gated(public, site, x), leave)
	delete(g.legalTurns, state(public))
	check("missing comparison turn", false, one, arrive, leave)

	first, middle, last := site, site, site
	middle.lo, middle.hi = 1, 2
	last.lo, last.hi = 2, 3
	g.lastCut[site.arc] = 3
	legal(state(first), state(middle))
	legal(state(middle), state(last))
	legal(state(first), state(last))
	base = gated(first, middle, last)
	service := StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: site.arc.way, Restriction: NoRestrictionRecorded}
	onSite := []warnedProofStop{stop(site, service)}
	check("continuous cuts at stop", true, onSite, gated(first), leg(middle, last))
	check("gap at stop despite graph entry", false, onSite, gated(first), leg(last))
}
