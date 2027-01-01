package planner

import "testing"

func (g warnedParkingGraph) parkingSeeds(base warnedTraversal) []parkingTurnState {
	if !g.validComparison(base) {
		return nil
	}
	return g.comparisonSeeds(base, nil)
}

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
	g.version = parkingGraphVersion{"car", "tiles"}
	g.reviewed = reviewedEntrances{load, g.version, []parkingTurnState{public}, []parkingTurnState{public}}
	g.published = publishedParkingTurns{load, g.version, []publishedParkingTurn{{marked, site}, {public, marked}}}
	g.origins = warnedOrigins{load, false, []parkingTurnState{public}}
	check("partial inventory", false)
	g.origins.complete = true
	g.origins.load.ID++
	check("stale inventory", false)
	g.origins.load = load
	check("marked road blocks clear travel", true)
	g.version.profile = ""
	g.published.version = g.version
	g.reviewed.version = g.version
	check("missing profile", false)
	g.version.profile = "car"
	g.published.version = g.version
	g.reviewed.version = g.version
	published := g.published
	g.published = publishedParkingTurns{load: load}
	check("missing published turns despite complete flags", false)
	g.published = published
	g.published.load.ID++
	check("stale turn publication", false)
	g.published = published
	g.published.load.SHA256 = "other"
	check("wrong turn publication digest", false)
	g.published = published
	g.published.turns = published.turns[:1]
	check("extra comparison turn", false)
	g.published = published
	g.published.turns = append(published.turns, published.turns[0])
	check("duplicate publication turn", false)
	g.published = published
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
	g.published.turns = []publishedParkingTurn{{marked, site}}
	requirePublishedTurns(t, g, "unreachable")
	if reached := g.reachable(false); !reached[public] || reached[site] {
		t.Errorf("expected a valid search from public with no route to site, got %v", reached)
	}
	check("unreachable", false)
	g.legalTurns[public] = []parkingTurnState{marked}
	g.published = published
	other := atom(4, 5, 4, 0, 1)
	last, first := atom(3, 4, 3, 0, 2), atom(3, 4, 3, 1, 2)
	connect(other, last)
	g.published.turns = append(g.published.turns, publishedParkingTurn{other, last})
	g.origins.states = append(g.origins.states, other)
	g.reviewed.entries = []parkingTurnState{other, public}
	check("clear reverse only on adjacent cut", true)
	g.origins.states[1] = public
	check("duplicate replaces distinct entry", false)
	g.origins.states[1] = other
	connect(last, first)
	g.published.turns = append(g.published.turns, publishedParkingTurn{last, first})
	check("reverse reaches same physical cut", false)
	delete(g.legalTurns, last)
	delete(g.clearTurns, last)
	check("omitted reverse continuation in both maps", false)
	g.legalTurns[last] = []parkingTurnState{first}
	g.clearTurns[last] = []parkingTurnState{first}
	g.origins.states = g.origins.states[:1]
	check("omitted reviewed reverse entrance despite complete flag", false)
	g.reviewed.entries = []parkingTurnState{public}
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
	g.published.turns = append(g.published.turns, publishedParkingTurn{history, alternate})
	g.origins.states = append(g.origins.states, branch)
	g.reviewed.entries = []parkingTurnState{branch, public}
	check("turn prohibited in reachable history", true)
	g.reviewed.entries = []parkingTurnState{history, public}
	check("reviewed history substituted", false)
	g.reviewed.entries = []parkingTurnState{branch, public}
	// Same physical turn and edge count, different outgoing restriction state.
	g.legalTurns[history] = []parkingTurnState{site}
	g.clearTurns[history] = []parkingTurnState{site}
	check("substituted outgoing history on unreachable branch", false)
	g.legalTurns[history] = []parkingTurnState{alternate}
	g.clearTurns[history] = []parkingTurnState{alternate}
	g.origins.states = append(g.origins.states, history)
	check("unreviewed history", false)
	g.reviewed.entries = []parkingTurnState{public, branch, history}
	check("clear alternate history", false)
	delete(g.legalTurns, history)
	delete(g.clearTurns, history)
	check("omitted via history in both maps", false)
	g.legalTurns[branch] = []parkingTurnState{alternate}
	g.clearTurns[branch] = []parkingTurnState{alternate}
	g.origins.states = []parkingTurnState{public, history}
	g.reviewed.entries = []parkingTurnState{public, history}
	check("substituted incoming history", false)
	g.origins.states = []parkingTurnState{public, branch, history}
	delete(g.legalTurns, branch)
	delete(g.clearTurns, branch)
	g.legalTurns[history] = []parkingTurnState{alternate}
	g.clearTurns[history] = []parkingTurnState{alternate}
	g.reviewed.entries = []parkingTurnState{public, branch, history}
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
	g.published.turns = []publishedParkingTurn{
		{public, marked}, {marked, site}, {other, last}, {last, first}, {history, alternate},
	}
	g.origins.states = []parkingTurnState{public, other}
	g.reviewed.entries = []parkingTurnState{public, other}
	check("same occurrence with conflicting reverse endpoints", false)
	g.origins.states = g.origins.states[:1]
	g.reviewed.entries = []parkingTurnState{public}
	check("conflict outside reachable branch", false)
}

func requirePublishedTurns(t *testing.T, g warnedParkingGraph, name string) {
	t.Helper()
	if !g.matchesPublishedTurns() {
		t.Errorf("%s: legal turns disagree with publication", name)
	}
}
