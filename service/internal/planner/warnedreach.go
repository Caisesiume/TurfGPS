package planner

import "slices"

// Independent evidence from the graph publisher. complete certifies all
// relevant public approaches and their initial histories, and exhaustive
// legal transitions in both directions for this partition. Neither a trip
// endpoint nor a graph boundary supplies this evidence.
type warnedOrigins struct {
	load     AccessLoad
	complete bool
	states   []parkingTurnState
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
	return g.comparisonSeeds(base)
}

// Only validated comparison histories can start a parking turn. Any clear
// arrival, even with a different history or direction, defeats "only across".
func (g warnedParkingGraph) comparisonSeeds(base warnedTraversal) []parkingTurnState {
	var seeds []parkingTurnState
	for _, at := range base.turns {
		if g.knownPart(at.part) && g.parts[at.part].marked {
			seeds = append(seeds, at)
		}
	}
	if !g.origins.complete || g.origins.load != g.load || len(g.origins.states) == 0 {
		return seeds
	}
	normal := g.reachable(false)
	if normal == nil {
		return seeds
	}
	clear := g.reachable(true)
	public := make(map[warnedInterval]bool)
	for at := range clear {
		public[at.part] = true
		public[g.reverse(at.part)] = true
	}
	for _, at := range base.turns {
		if normal[at] && g.parts[at.part].unmarked && !public[at.part] {
			seeds = append(seeds, at)
		}
	}
	return seeds
}
