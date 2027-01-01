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
	legal(state(public), state(site))
	g.markedBarriers = map[int64]bool{2: true}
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
	start := warnedStart{load, state(site), state(site)}
	stop := func(p, out warnedInterval, f StopFeature) warnedProofStop {
		pos := StoppingPosition{DrivingWayID: p.arc.way, Feature: f}
		return warnedProofStop{position: pos, join: warnedJoin{load: load, original: pos, arrival: state(p), departure: state(out)}}
	}
	sx, sy, sz := stop(x, backX, X), stop(y, backY, Y), stop(z, backZ, Z)
	toY, toZ := stop(x, y, X), stop(x, z, X)
	check := func(name string, want bool, stops []warnedProofStop, legs ...warnedTraversal) {
		t.Helper()
		if got := g.provesBound(start, base, stops, legs); got != want {
			t.Errorf("%s: got %t, want %t", name, got, want)
		}
	}
	arrive, leave := gated(site, x), leg(backX)
	one := []warnedProofStop{sx}
	check("no evidence site is behind a marking", false, one, arrive, leave)
	g.parts[site] = warnedParkingPart{marked: true}
	check("marked comparison without public origins", false, one, arrive, leave)
	g.parts[site] = warnedParkingPart{unmarked: true}
	exit := road(15, 3, 9)
	reversePublic := road(1, 2, 1)
	g.version = parkingGraphVersion{"car", "tiles"}
	g.reviewed = reviewedEntrances{load, g.version, []parkingTurnState{state(public)}, []parkingTurnState{state(exit)}}
	g.origins = warnedOrigins{load, true, []parkingTurnState{state(public)}}

	g.published = publishedParkingTurns{load: load, version: g.version}
	publish := func(a, b warnedInterval) {
		g.published.turns = append(g.published.turns, publishedParkingTurn{state(a), state(b)})
	}
	publish(public, site)
	publish(site, direct)
	publish(direct, z)
	publish(z, backZ)
	publish(backZ, x)
	publish(site, x)
	publish(x, backX)
	publish(backX, direct)
	publish(x, y)
	publish(y, backY)
	publish(backY, backX)
	connect(site, exit)
	publish(site, exit)
	check("lawful exit from seed but no lawful public return from stop", false, one, arrive, leave)
	g.reviewed.exits = []parkingTurnState{state(reversePublic)}
	check("reverse arc without legal return", false, one, arrive, leave)
	g.reviewed.exits = []parkingTurnState{state(exit)}
	wrongBack := parkingTurnState{backX, 2}
	legal(wrongBack, state(exit))
	g.published.turns = append(g.published.turns, publishedParkingTurn{wrongBack, state(exit)})
	check("exit only from another history", false, one, arrive, leave)
	connect(backX, exit)
	publish(backX, exit)
	check("AC13 X", true, one, arrive, leave)
	published := g.published
	g.published = publishedParkingTurns{}
	check("complete origins without publisher turns", false, one, arrive, leave)
	g.published = published
	g.parts[site] = warnedParkingPart{marked: true}
	check("marked with public proof", true, one, arrive, leave)
	reviewed := g.reviewed
	g.reviewed = reviewedEntrances{}
	check("missing review for marked seed", false, one, arrive, leave)
	g.reviewed = reviewed
	g.parts[site] = warnedParkingPart{unmarked: true}
	g.reviewed.load.ID++
	check("stale review", false, one, arrive, leave)
	g.reviewed = reviewed
	g.reviewed.load.SHA256 = "other"
	check("wrong extract", false, one, arrive, leave)
	g.reviewed = reviewed
	g.reviewed.version.profile = "other"
	check("wrong profile", false, one, arrive, leave)
	g.reviewed = reviewed
	g.reviewed.version.tiles = "other"
	check("wrong tiles", false, one, arrive, leave)
	g.reviewed = reviewed
	g.published.version.tiles = "other"
	check("wrong turn tiles", false, one, arrive, leave)
	g.published.version = g.version
	g.reviewed.exits = nil
	check("missing exits", false, one, arrive, leave)
	g.reviewed = reviewed
	check("restored inventories", true, one, arrive, leave)
	base.gates = []int64{2, 3}
	arrive.gates = []int64{2, 3}
	leave.gates = []int64{3}
	check("reported gate at clear parking turn", false, one, arrive, leave)
	leave.gates = nil
	check("unmapped gate on both approaches", false, one, arrive, leave)
	arrive.gates = []int64{2}
	check("extra comparison gate", false, one, arrive, leave)
	base.gates = []int64{2}
	check("missing proposed gate", false, one, leg(site, x), leave)
	foreign := sx
	foreign.position.DrivingWayID = 999
	check("foreign stop road", false, []warnedProofStop{foreign}, arrive, leave)
	displaced := sx
	displaced.position.At.Latitude = 1
	check("displaced stop", false, []warnedProofStop{displaced}, arrive, leave)
	relation := sx
	relation.join.original.Feature.OSMType = "r"
	check("way substituted for relation with same ID", false, []warnedProofStop{relation}, arrive, leave)
	check("wrong verified departure", false, []warnedProofStop{toY}, arrive, leave)
	partial := sx
	partial.join.arrival = parkingTurnState{}
	check("departure only", false, []warnedProofStop{partial}, arrive, leave)
	partial = sx
	partial.join.departure = parkingTurnState{}
	check("arrival only", false, []warnedProofStop{partial}, arrive, leave)
	start.load.ID++
	check("stale start", false, one, arrive, leave)
	start.load = load
	wrongStart := gated(site, x)
	wrongStart.turns[0].history = 2
	legal(wrongStart.turns[0], state(x))
	g.published.turns = append(g.published.turns, publishedParkingTurn{parkingTurnState{site, 2}, state(x)})
	requirePublishedTurns(t, g, "unverified proposed start")
	check("unverified proposed start with legal continuation", false, one, wrongStart, leave)
	start.proposed = wrongStart.turns[0]
	check("verified proposed start with same continuation", true, one, wrongStart, leave)
	atSite := stop(site, x, X)
	atSite.join.arrival = wrongStart.turns[0]
	alternateArrival := gated(site)
	alternateArrival.turns[0] = wrongStart.turns[0]
	check("arrival history unreachable from public", false, []warnedProofStop{atSite}, alternateArrival, leg(x, backX))
	start.proposed = state(site)
	atSite.join.arrival = state(site)
	check("arrival history reachable from public", true, []warnedProofStop{atSite}, gated(site), leg(x, backX))
	delete(g.legalTurns, wrongStart.turns[0])
	g.published.turns = g.published.turns[:len(g.published.turns)-1]
	check("AC13 Y alone", false, []warnedProofStop{sy}, gated(site, x, y), leg(backY, backX))
	check("AC13 Y through X", false, []warnedProofStop{toY, sy}, arrive, leg(y), leg(backY, backX))
	check("AC14 direct", true, []warnedProofStop{sz}, gated(site, direct, z), leg(backZ))
	both := []warnedProofStop{toZ, sz}
	check("AC14 missing X to Z turn at stop", false, both, arrive, leg(z), leg(backZ))
	check("AC14 missing return turn inside drive", false, []warnedProofStop{sz}, gated(site, direct, z), leg(backZ, z, backZ))
	otherX := parkingTurnState{x, 2}
	legal(otherX, state(z))
	g.published.turns = append(g.published.turns, publishedParkingTurn{parkingTurnState{x, 2}, state(z)})
	requirePublishedTurns(t, g, "AC14 wrong incoming history")
	check("AC14 direct with alternate X history", true, []warnedProofStop{sz}, gated(site, direct, z), leg(backZ))
	if g.followsTurns([]warnedTraversal{arrive, leg(z), leg(backZ)}) {
		t.Error("AC14 accepted the X to Z turn from another history")
	}
	check("AC14 wrong incoming history at stop", false, both, arrive, leg(z), leg(backZ))
	connect(x, z)
	publish(x, z)
	check("AC14 shortcut without X stop", false, []warnedProofStop{sz}, gated(site, x, z), leg(backZ))
	check("AC14 shortcut with X stop", true, both, arrive, leg(z), leg(backZ))
	both = []warnedProofStop{sx, sz}
	check("AC14 both endpoints contribute", true, both, arrive, leg(backX, direct, z), leg(backZ))
	check("AC14 X not incident on final leg", false, both, arrive, leg(backX, direct, z), leg(backZ, x, backX))

	reset := leg(z)
	reset.turns[0].history = 2
	legal(reset.turns[0], state(backZ))
	g.published.turns = append(g.published.turns, publishedParkingTurn{parkingTurnState{z, 2}, state(backZ)})
	// Match both joins to this proposal so only the missing transition
	// from x into the reset state rejects the drive.
	resetX, resetZ := toZ, sz
	resetX.join.departure = reset.turns[0]
	resetZ.join.arrival = reset.turns[0]
	check("history reset on departure", false, []warnedProofStop{resetX, resetZ}, arrive, reset, leg(backZ))
	mismatch := gated(site, x)
	mismatch.turns[1] = state(direct)
	check("legal states for different roads", false, both, mismatch, leg(z), leg(backZ))
	missing := leg(backX)
	missing.turns = nil
	check("missing exempt state", false, one, arrive, missing)
	check("empty middle drive", false, both, arrive, leg(), leg(backX))
	fromX, fromZ := g.legalTurns[state(x)], g.legalTurns[state(z)]
	legal(state(x), state(backZ))
	check("disjoint seam despite graph entry", false, both, arrive, leg(backZ), leg(x, backX))
	g.legalTurns[state(x)] = fromX
	legal(state(z), state(direct))
	check("disjoint order inside drive", false, both, arrive, leg(z, direct, z), leg(backZ))
	g.legalTurns[state(z)] = fromZ
	base.turns[0].history = 2
	start.comparison = base.turns[0]
	check("stretch history absent from comparison", false, one, arrive, leave)
	base.turns[0] = state(site)
	start.comparison = state(site)

	check("repeat gate across legs", false, one, arrive, gated(backX))
	extra := leg(backX)
	extra.gates = []int64{4}
	check("new parking gate", false, one, arrive, extra)
	check("repeat site road without gate", false, one, arrive, leg(backX, site))
	check("missing departure", false, one, arrive)
	bad := sx
	bad.join = warnedJoin{}
	check("unresolved occurrence", false, []warnedProofStop{bad}, arrive, leave)
	bad = sx
	bad.position.Feature.SiteChecked = false
	bad.join.original = bad.position
	check("unchecked parking", false, []warnedProofStop{bad}, arrive, leave)
	bad = sx
	bad.join.load.ID++
	check("stale stop", false, []warnedProofStop{bad}, arrive, leave)
	stale := leave
	stale.load.SHA256 = "other"
	check("stale exempt leg", false, one, arrive, stale)
	g.load.ID++
	check("stale graph", false, one, arrive, leave)
	g.load = load

	// X on both sides supplies all the X travel. Only Y's own
	// direct clear entrance could justify the two remaining parts.
	returnX := sx
	returnX.join.arrival = state(backY)
	sandwich := func(name string, want bool) {
		t.Helper()
		check(name, want, []warnedProofStop{toY, sy, returnX}, arrive, leg(y), leg(backY), leave)
	}
	approach, before := road(13, 10, 1), road(9, 1, 4, Y)
	connect(approach, public)
	connect(approach, before)
	g.origins.states = []parkingTurnState{state(approach)}
	g.reviewed.entries = []parkingTurnState{state(approach)}
	base = gated(approach, public, site)
	start.comparison = state(approach)
	connect(before, y)
	publish(approach, public)
	publish(approach, before)
	publish(before, y)
	start.proposed = state(approach)
	arrive = gated(approach, public, site, x)
	sandwich("AC15 public approach", false)
	arrive = gated(site, x)
	start.proposed = state(site)
	base = gated(site)
	start.comparison = state(site)
	entry, inside := road(10, 3, 7, Y), road(14, 7, 4, Y)
	connect(site, entry)
	connect(inside, y)
	g.markedBarriers[7] = true
	legal(state(entry), state(inside))
	publish(site, entry)
	publish(inside, y)
	withoutEntry := g.published.turns
	publish(entry, inside)
	sandwich("AC17 interior gate blocks entry to y", false)
	delete(g.markedBarriers, 7)
	g.clearTurns[state(entry)] = []parkingTurnState{state(inside)}
	// A clear-only turn also invalidates the origin search. Supply the site
	// seed directly to check the parking search independently of that failure.
	entrance := func(name string, want bool) {
		t.Helper()
		requirePublishedTurns(t, g, name)
		allowed := g.allowed([]parkingTurnState{state(site)}, []StopFeature{Y})
		if !allowed[state(entry)] || allowed[state(inside)] != want || allowed[state(y)] != want {
			t.Errorf("%s: entry=%t inside=%t y=%t, want entry and continuation=%t", name, allowed[state(entry)], allowed[state(inside)], allowed[state(y)], want)
		}
		sandwich(name, want)
	}
	entrance("AC17 clear entrance permits shortcut via X", true)
	check("AC17 first arrival reused on return", false, []warnedProofStop{toY, sy, sx}, arrive, leg(y), leg(backY), leave)
	delete(g.legalTurns, state(entry))
	g.published.turns = withoutEntry
	entrance("AC17 clear alternate entrance lacks legal turn", false)
	legal(parkingTurnState{entry, 2}, state(inside))
	g.published.turns = append(g.published.turns, publishedParkingTurn{parkingTurnState{entry, 2}, state(inside)})
	entrance("AC17 alternate entrance wrong history", false)
	legal(state(entry), state(inside))
	publish(entry, inside)
	entrance("AC17 reachable history restored", true)

	g.parts[entry] = warnedParkingPart{marked: true, within: []StopFeature{Y}}
	sandwich("AC15 marked entrance", false)

	nested := sy
	nested.join.otherAreas = []StopFeature{X}
	check("AC16 overlap cannot extend outside X", false, []warnedProofStop{nested}, gated(site, x, y), leg(backY, backX))
	for _, p := range []warnedInterval{y, backY} {
		g.parts[p] = warnedParkingPart{unmarked: true, within: []StopFeature{X, Y}}
	}
	check("AC16 enclosing X reaches nested stop", true, []warnedProofStop{nested}, gated(site, x, y), leg(backY, backX))

	// The gate at node 2 is counted on both drives. Its legal transition
	// is deliberately absent from the clear parking graph.
	base = gated(public, site)
	start = warnedStart{load, state(public), state(public)}
	check("legal marked crossing", true, one, gated(public, site, x), leave)
	base = gated(public, site, exit)
	check("parking return misses destination", false, one, gated(public, site, x), leave)
	base = gated(public, site)
	seam := []warnedProofStop{stop(public, site, StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: 1, Restriction: NoRestrictionRecorded})}
	check("gate at stop counted on arrival", true, seam, gated(public), leg(site))
	base = gated(public, site, exit)
	check("strict prefix with same gate", false, seam, gated(public), leg(site))
	check("complete drive with same gate", true, seam, gated(public), leg(site, exit))
	base = gated(approach, public, site)
	start.comparison = state(approach)
	check("strict suffix with verified start", false, seam, gated(public), leg(site))
	base = gated(public, site)
	start.comparison = state(public)
	g.clearTurns[state(public)] = []parkingTurnState{state(site)}
	check("seam gate contradicts clear turn", false, seam, gated(public), leg(site))
	delete(g.clearTurns, state(public))
	check("missing seam gate", false, seam, leg(public), leg(site))
	check("misplaced seam gate", false, seam, leg(public), gated(site))
	g.markedBarriers[1] = true
	base.gates = []int64{1, 2}
	ordered := gated(public)
	ordered.gates = []int64{1, 2}
	check("start and seam gates", true, seam, ordered, leg(site))
	ordered.gates = []int64{2, 1}
	check("reordered proposed gates", false, seam, ordered, leg(site))
	base.gates = []int64{2, 1}
	check("both drives reorder gates", false, seam, ordered, leg(site))
	delete(g.markedBarriers, 1)
	base.gates = []int64{2}
	base.turns[0].history = 2
	legal(base.turns[0], state(site))
	g.published.turns = append(g.published.turns, publishedParkingTurn{parkingTurnState{public, 2}, state(site)})
	check("unverified comparison start with legal continuation", false, one, gated(public, site, x), leave)
	start.comparison = base.turns[0]
	check("verified comparison start with same continuation", true, one, gated(public, site, x), leave)
	base.turns[0] = state(public)
	out := road(12, 2, 1)
	base = gated(out, public, site)
	base.gates = []int64{2, 2}
	base.turns[0].history = 2
	legal(base.turns[0], state(public))
	g.published.turns = append(g.published.turns, publishedParkingTurn{parkingTurnState{out, 2}, state(public)})
	start = warnedStart{load, parkingTurnState{out, 2}, state(site)}
	check("different verified first atoms", true, one, arrive, leave)
	delete(g.legalTurns, state(public))
	g.published.turns = g.published.turns[1:] // remove public -> site
	requirePublishedTurns(t, g, "missing comparison turn")
	check("missing comparison turn", false, one, arrive, leave)

	first, middle, last := site, site, site
	middle.lo, middle.hi = 1, 2
	last.lo, last.hi = 2, 3
	g.lastCut[site.arc] = 3
	g.parts[middle], g.parts[last] = g.parts[first], g.parts[first]
	legal(state(first), state(middle))
	legal(state(middle), state(last))
	legal(state(first), state(last))
	base = gated(first, middle, last)
	start = warnedStart{load, state(first), state(first)}
	service := StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: site.arc.way, Restriction: NoRestrictionRecorded}
	onSite := []warnedProofStop{stop(first, middle, service)}
	check("wrong interior cut", false, []warnedProofStop{stop(middle, last, service)}, gated(first), leg(middle, last))
	g.reviewed = reviewedEntrances{}
	check("continuous cuts at stop", true, onSite, gated(first), leg(middle, last))
	check("gap at stop despite graph entry", false, onSite, gated(first), leg(last))
	check("ends one cut early", false, onSite, gated(first), leg(middle))
	base = gated(first, middle)
	check("same partial destination", true, onSite, gated(first), leg(middle))
	base.turns[1].history = 2
	legal(state(first), base.turns[1])
	check("same destination with different arrival history", true, onSite, gated(first), leg(middle))
	delete(g.markedBarriers, 2)
	base = leg(first, middle, last)
	start.proposed = state(middle)
	fromMiddle := []warnedProofStop{stop(middle, last, service)}
	check("starts one cut late", false, fromMiddle, leg(middle), leg(last))
	base = leg(middle, last)
	start.comparison = state(middle)
	check("same partial origin", true, fromMiddle, leg(middle), leg(last))
}

func TestWarnedProofSourceCut(t *testing.T) {
	a := warnedArc{7, 0, 1, 2}
	reverse := warnedArc{7, 0, 2, 1}
	repeated := warnedArc{7, 2, 1, 2}
	parallel := warnedArc{8, 0, 1, 2}
	g := warnedParkingGraph{lastCut: map[warnedArc]int{a: 3, reverse: 3, repeated: 3, parallel: 3}}
	if !g.sameSourceCut(a, 1, reverse, 2) || g.sameSourceCut(a, 1, reverse, 1) {
		t.Error("reverse traversal must reflect the cut rank")
	}
	for _, other := range []warnedArc{repeated, parallel} {
		if g.sameSourceCut(a, 1, other, 1) {
			t.Error("interior cut matched a different occurrence")
		}
	}
	g.lastCut[reverse]++
	if g.sameSourceCut(a, 1, reverse, 2) {
		t.Error("opposite orientations disagree on the partition")
	}
}
