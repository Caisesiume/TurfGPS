package planner

import "slices"

// Evidence for RD-081 through RD-083 in the same partition as the
// no-stop traversal. clearTurns lists only proven drivable transitions
// between adjacent atoms, including continuations, past no marked barrier.
// Sharing a node alone proves neither permission nor absence of a barrier.
// lastCut identifies the downstream node of each directed arc.
type warnedParkingGraph struct {
	load       AccessLoad
	complete   bool
	lastCut    map[warnedArc]int
	parts      map[warnedInterval]warnedParkingPart
	clearTurns map[parkingTurnState][]parkingTurnState
	// All proven legal car transitions, including those past marked
	// barriers. Only the clear subset can establish parking reachability.
	legalTurns map[parkingTurnState][]parkingTurnState
	// Actual no-stop states proved marked or reachable only across a marking.
	// A merely precautionary charge in base.roads does not qualify.
	stretch []parkingTurnState
}

type parkingTurnState struct {
	part    warnedInterval
	history int // positive ID for the proven car turn-restriction state
}

type warnedParkingPart struct {
	unmarked bool
	within   []StopFeature // whole atom inside each listed parking outline
}

func (g warnedParkingGraph) atom(b warnedInterval) bool {
	arc := b.arc
	if arc.way <= 0 || arc.segment < 0 || arc.from <= 0 || arc.to <= 0 || arc.from == arc.to ||
		b.lo < 0 || b.hi <= b.lo || b.hi-b.lo != 1 || b.hi > g.lastCut[arc] {
		return false
	}
	return true
}

func (g warnedParkingGraph) adjacent(a, b warnedInterval) bool {
	if a.arc == b.arc {
		return a.hi == b.lo
	}
	return a.hi == g.lastCut[a.arc] && a.arc.to == b.arc.from && b.lo == 0
}

// followsTurns checks one continuous drive through all stops. A stop
// does not reset a via-way restriction or bridge a gap in the partition.
func (g warnedParkingGraph) followsTurns(legs []warnedTraversal) bool {
	var prev parkingTurnState
	for _, leg := range legs {
		if !leg.complete || leg.load != g.load || len(leg.roads) == 0 || len(leg.turns) != len(leg.roads) {
			return false
		}
		for i, next := range leg.turns {
			if next.part != leg.roads[i] || next.history <= 0 || !g.atom(next.part) {
				return false
			}
			if prev.history != 0 && (!g.adjacent(prev.part, next.part) || !slices.Contains(g.legalTurns[prev], next)) {
				return false
			}
			prev = next
		}
	}
	return true
}

// allowed returns only the parking exception for ONE leg. Supply only
// areas establishing system stops at that leg's endpoints. Never exempt
// gate passages or use the result for a different leg or publication.
func (g warnedParkingGraph) allowed(base warnedTraversal, areas []StopFeature) map[warnedInterval]bool {
	// Validate the full comparison with the same checks as the count proof.
	if !g.complete || g.load != base.load || !withinWarnedBound(base, []warnedTraversal{base}) {
		return nil
	}
	for _, state := range g.stretch {
		p := state.part
		if state.history <= 0 || !g.atom(p) || !slices.ContainsFunc(base.roads, func(r warnedInterval) bool {
			return r.arc == p.arc && r.lo <= p.lo && p.hi <= r.hi && r.hi <= g.lastCut[r.arc]
		}) {
			return nil
		}
	}
	allowed := make(map[warnedInterval]bool)
	for _, area := range areas {
		if !area.identified() || area.Kind != MappedParking || area.OSMType == "n" ||
			area.Restriction != NoRestrictionRecorded || !area.SiteChecked || area.NamedByMarkedSite {
			continue
		}
		// Intersect with this outline at every step. Unioning outlines
		// before the search would let an overlap bypass an interior gate.
		seen := make(map[parkingTurnState]bool)
		queue := slices.Clone(g.stretch)
		for len(queue) > 0 {
			at := queue[0]
			queue = queue[1:]
			for _, next := range g.clearTurns[at] {
				p := g.parts[next.part]
				if seen[next] || !slices.Contains(g.legalTurns[at], next) ||
					!p.unmarked || next.history <= 0 || !g.atom(next.part) ||
					!g.adjacent(at.part, next.part) || !slices.Contains(p.within, area) {
					continue
				}
				seen[next] = true
				allowed[next.part] = true
				queue = append(queue, next)
			}
		}
	}
	return allowed
}
