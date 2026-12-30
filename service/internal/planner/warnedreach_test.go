package planner

import "testing"

func TestWarnedReach(t *testing.T) {
	load := AccessLoad{ID: 1, SHA256: "map"}
	g := warnedParkingGraph{load: load, complete: true, lastCut: map[warnedArc]int{}, markedBarriers: map[int64]bool{},
		parts: map[warnedInterval]warnedParkingPart{}, legalTurns: map[parkingTurnState][]parkingTurnState{},
		clearTurns: map[parkingTurnState][]parkingTurnState{}}
	atom := func(way, from, to int64, cut, n int) parkingTurnState {
		a := warnedArc{way: way, from: from, to: to}
		g.lastCut[a] = n
		p := warnedInterval{a, cut, cut + 1}
		g.parts[p] = warnedParkingPart{unmarked: true}
		return parkingTurnState{p, 1}
	}
	public, marked, site := atom(1, 1, 2, 0, 1), atom(2, 2, 3, 0, 1), atom(3, 3, 4, 0, 2)
	atom(3, 3, 4, 1, 2)
	g.parts[marked.part] = warnedParkingPart{marked: true}
	connect := func(a, b parkingTurnState) {
		g.legalTurns[a] = append(g.legalTurns[a], b)
		g.clearTurns[a] = append(g.clearTurns[a], b)
	}
	connect(public, marked)
	connect(marked, site)
	base := warnedTraversal{load: load, complete: true, roads: []warnedInterval{site.part}, turns: []parkingTurnState{site}}
	check := func(name string, want bool) {
		t.Helper()
		seeds := g.parkingSeeds(base)
		if len(seeds) > 1 || (len(seeds) == 1 && seeds[0] != site) || (len(seeds) == 1) != want {
			t.Errorf("%s: seeds %v, want site %t", name, seeds, want)
		}
	}
	g.origins = warnedOrigins{load, false, []parkingTurnState{public}}
	check("partial inventory", false)
	g.origins.complete = true
	g.origins.load.ID++
	check("stale inventory", false)
	g.origins.load = load
	check("marked road blocks clear travel", true)
	g.markedBarriers = nil
	check("missing barrier inventory", false)
	g.markedBarriers = map[int64]bool{}
	g.complete = false
	check("partial graph", false)
	g.complete = true
	g.parts[marked.part] = warnedParkingPart{}
	check("unknown marking", false)
	g.parts[marked.part] = warnedParkingPart{unmarked: true}
	check("clear road", false)
	delete(g.clearTurns, public)
	check("missing clear turn is not a gate", false)
	g.markedBarriers = map[int64]bool{2: true}
	check("verified gate", true)
	delete(g.legalTurns, public)
	check("unreachable", false)
	g.legalTurns[public] = []parkingTurnState{marked}
	other := atom(4, 5, 4, 0, 1)
	last, first := atom(3, 4, 3, 0, 2), atom(3, 4, 3, 1, 2)
	connect(other, last)
	g.origins.states = append(g.origins.states, other)
	check("clear reverse only on adjacent cut", true)
	connect(last, first)
	check("reverse reaches same physical cut", false)
	g.origins.states = g.origins.states[:1]
	check("no inferred boundary origins", true)
	third := atom(3, 4, 3, 2, 3)
	check("different reverse partition outside reachable branch", false)
	delete(g.parts, third.part)
	g.lastCut[last.part.arc] = 2
	branch := atom(5, 6, 3, 0, 1)
	history := branch
	history.history++
	alternate := site
	alternate.history++
	connect(history, alternate)
	g.origins.states = append(g.origins.states, branch)
	check("turn prohibited in reachable history", true)
	g.origins.states = append(g.origins.states, history)
	check("clear alternate history", false)
	g.origins.states[2].history = 0
	check("invalid alternate origin", false)

	delete(g.lastCut, last.part.arc)
	delete(g.parts, last.part)
	delete(g.parts, first.part)
	delete(g.legalTurns, last)
	delete(g.clearTurns, last)
	last, first = atom(3, 4, 6, 0, 2), atom(3, 4, 6, 1, 2)
	g.legalTurns[other], g.clearTurns[other] = nil, nil
	connect(other, last)
	connect(last, first)
	g.origins.states = []parkingTurnState{public, other}
	check("same occurrence with conflicting reverse endpoints", false)
	g.origins.states = g.origins.states[:1]
	check("conflict outside reachable branch", false)
}
