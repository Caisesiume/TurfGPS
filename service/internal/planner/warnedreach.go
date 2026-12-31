package planner

import "slices"

// The publisher must enumerate every legal transition on the same partition
// independently of the comparison graph. Never derive this inventory from
// legalTurns or clearTurns. No production publisher supplies it yet.
type publishedParkingTurns struct {
	load    AccessLoad
	version parkingGraphVersion
	turns   []publishedParkingTurn
}

type publishedParkingTurn struct {
	from, to parkingTurnState
}

// Compare sets across the whole graph, including unreachable histories.
// Removing the first edge of a branch can itself change reachability.
func (g warnedParkingGraph) matchesPublishedTurns() bool {
	if g.published.load != g.load || g.published.version != g.version || g.published.turns == nil {
		return false
	}
	remaining := make(map[publishedParkingTurn]bool, len(g.published.turns))
	for _, turn := range g.published.turns {
		if remaining[turn] || turn.from.history <= 0 || turn.to.history <= 0 ||
			!g.atom(turn.from.part) || !g.atom(turn.to.part) || !g.adjacent(turn.from.part, turn.to.part) {
			return false
		}
		remaining[turn] = true
	}
	for from, successors := range g.legalTurns {
		for _, to := range successors {
			turn := publishedParkingTurn{from, to}
			if !remaining[turn] {
				return false
			}
			delete(remaining, turn)
		}
	}
	return len(remaining) == 0
}

// Both independent inventories must describe this exact car graph.
type parkingGraphVersion struct {
	profile, tiles string
}

// The reviewer supplies all legal public entry and exit states separately.
// Neither list can be inferred from graph boundaries or from the other list.
type reviewedEntrances struct {
	load           AccessLoad
	version        parkingGraphVersion
	entries, exits []parkingTurnState
}

// A partial search is unusable even if its reported states happen to match.
type warnedOrigins struct {
	load     AccessLoad
	complete bool
	states   []parkingTurnState
}

func (g warnedParkingGraph) matchesEntrances() bool {
	r := g.reviewed
	if !g.origins.complete || g.origins.load != g.load || r.load != g.load ||
		g.version.profile == "" || g.version.tiles == "" || r.version != g.version ||
		len(r.entries) == 0 || len(r.exits) == 0 || len(r.entries) != len(g.origins.states) {
		return false
	}
	publicStates := func(states []parkingTurnState) map[parkingTurnState]bool {
		seen := make(map[parkingTurnState]bool, len(states))
		for _, at := range states {
			if seen[at] || at.history <= 0 || !g.knownPart(at.part) || !g.parts[at.part].unmarked {
				return nil
			}
			seen[at] = true
		}
		return seen
	}
	remaining := publicStates(r.entries)
	if remaining == nil || publicStates(r.exits) == nil {
		return false
	}
	for _, at := range g.origins.states {
		if !remaining[at] {
			return false
		}
		delete(remaining, at)
	}
	return true
}

// Walk predecessor links of proven forward transitions. A reflected
// interval supplies no evidence that a car can leave a stop.
func (g warnedParkingGraph) canExit() map[parkingTurnState]bool {
	prev := make(map[parkingTurnState][]parkingTurnState)
	for _, t := range g.published.turns {
		prev[t.to] = append(prev[t.to], t.from)
	}
	seen := make(map[parkingTurnState]bool)
	queue := slices.Clone(g.reviewed.exits)
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if !seen[at] {
			seen[at] = true
			queue = append(queue, prev[at]...)
		}
	}
	return seen
}

func (g warnedParkingGraph) crossesBarrier(p warnedInterval) bool {
	return p.hi == g.lastCut[p.arc] && g.markedBarriers[p.arc.to]
}

// A way may revisit a node pair, but one source segment has just one
// unordered pair and partition, even across disconnected approaches.
func (g warnedParkingGraph) consistentPartition() bool {
	type occurrence struct {
		way     int64
		segment int
	}
	type partition struct {
		a, b int64
		cuts int
	}
	seen := make(map[occurrence]partition)
	counts := make(map[warnedArc]int)
	for p := range g.parts {
		if !g.atom(p) {
			return false
		}
		counts[p.arc]++
	}
	for arc, n := range g.lastCut {
		key := occurrence{arc.way, arc.segment}
		part := partition{min(arc.from, arc.to), max(arc.from, arc.to), n}
		if old, ok := seen[key]; ok && old != part {
			return false
		}
		seen[key] = part
		if n <= 0 || counts[arc] != n {
			return false
		}
	}
	// Travel direction does not tell us source order. Try both orientations
	// of the first pair in each contiguous run. Each shared node then forces
	// the next pair's orientation. Gaps leave the next run independent.
	fits := func(key occurrence, node int64) bool {
		for {
			key.segment++
			next, ok := seen[key]
			if !ok {
				return true
			}
			switch node {
			case next.a:
				node = next.b
			case next.b:
				node = next.a
			default:
				return false
			}
		}
	}
	for key, first := range seen {
		if _, ok := seen[occurrence{key.way, key.segment - 1}]; ok {
			continue
		}
		if !fits(key, first.a) && !fits(key, first.b) {
			return false
		}
	}
	return true
}

// Opposite orientations use reflected cut ranks on the same occurrence.
func (g warnedParkingGraph) reverse(p warnedInterval) warnedInterval {
	n := g.lastCut[p.arc]
	p.arc.from, p.arc.to = p.arc.to, p.arc.from
	p.lo, p.hi = n-p.hi, n-p.lo
	return p
}

func (g warnedParkingGraph) knownPart(p warnedInterval) bool {
	part := g.parts[p]
	if !g.atom(p) || part.marked == part.unmarked {
		return false
	}
	r := g.reverse(p)
	if n, ok := g.lastCut[r.arc]; ok {
		other := g.parts[r]
		return n == g.lastCut[p.arc] && part.marked == other.marked && part.unmarked == other.unmarked
	}
	return true
}

// Validate every reachable branch in the normal search. A missing clear
// transition is not evidence of a barrier. An inconsistent graph cannot
// establish absence of a clear route.
func (g warnedParkingGraph) reachable(clearOnly bool) map[parkingTurnState]bool {
	seen := make(map[parkingTurnState]bool)
	queue := slices.Clone(g.origins.states)
	for _, origin := range queue {
		if !g.parts[origin.part].unmarked {
			return nil
		}
		seen[origin] = true
	}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		// The clear search is a subset of the already validated legal search.
		turns := g.clearTurns[at]
		if !clearOnly {
			if at.history <= 0 || !g.knownPart(at.part) {
				return nil
			}
			barrier := g.crossesBarrier(at.part)
			for _, next := range turns {
				if barrier || !slices.Contains(g.legalTurns[at], next) {
					return nil
				}
			}
			turns = g.legalTurns[at]
			for _, next := range turns {
				if !g.adjacent(at.part, next.part) || (!barrier && !slices.Contains(g.clearTurns[at], next)) {
					return nil
				}
			}
		}
		for _, next := range turns {
			if seen[next] || (clearOnly && !g.parts[next.part].unmarked) {
				continue
			}
			seen[next] = true
			queue = append(queue, next)
		}
	}
	return seen
}

func (g warnedParkingGraph) validComparison(base warnedTraversal) bool {
	return g.complete && g.load == base.load && g.consistentPartition() &&
		g.followsTurns([]warnedTraversal{base}) && withinWarnedBound(base, []warnedTraversal{base})
}

func (g warnedParkingGraph) parkingSeeds(base warnedTraversal) []parkingTurnState {
	if !g.validComparison(base) {
		return nil
	}
	return g.comparisonSeeds(base, nil)
}

// Only validated comparison histories can start a parking turn. Any clear
// arrival, even with a different history or direction, defeats "only across".
func (g warnedParkingGraph) comparisonSeeds(base warnedTraversal, stops []warnedProofStop) []parkingTurnState {
	if !g.matchesEntrances() || !g.matchesPublishedTurns() {
		return nil
	}
	normal := g.reachable(false)
	if normal == nil {
		return nil
	}
	exits := g.canExit()
	for _, stop := range stops {
		// followsTurns already proved the exact transition across this join.
		if !normal[stop.join.arrival] || !exits[stop.join.departure] {
			return nil
		}
	}
	var seeds []parkingTurnState
	clear := g.reachable(true)
	public := make(map[warnedInterval]bool)
	for at := range clear {
		public[at.part] = true
		public[g.reverse(at.part)] = true
	}
	for _, at := range base.turns {
		if normal[at] && (g.parts[at.part].marked || !public[at.part]) {
			seeds = append(seeds, at)
		}
	}
	return seeds
}
