package planner

// The planner supplies both states from the same verified user start.
// Different first atoms may establish different restriction histories.
type warnedStart struct {
	load                 AccessLoad
	comparison, proposed parkingTurnState
}

// The planner independently resolves the original system choice on both
// sides of this visit, including each additional supporting outline. At a
// shared node the chosen way need not be either adjacent driving way.
type warnedJoin struct {
	load               AccessLoad
	original           StoppingPosition
	arrival, departure parkingTurnState
	otherAreas         []StopFeature
}

type warnedProofStop struct {
	position StoppingPosition
	join     warnedJoin
}

// sameSourceCut compares validated atoms on the common partition. A node
// can be reached on different ways. Interior cuts belong to one occurrence,
// with reflected ranks when traversed in the opposite direction.
func (g warnedParkingGraph) sameSourceCut(a warnedArc, i int, b warnedArc, j int) bool {
	node := func(arc warnedArc, cut int) int64 {
		switch cut {
		case 0:
			return arc.from
		case g.lastCut[arc]:
			return arc.to
		}
		return 0
	}
	if x, y := node(a, i), node(b, j); x != 0 || y != 0 {
		return x == y
	}
	if a == b {
		return i == j
	}
	if g.lastCut[a] != g.lastCut[b] {
		return false
	}
	b.from, b.to = b.to, b.from
	return a == b && i == g.lastCut[a]-j
}

// provesBound checks only FR-129's combined bound. The caller must supply
// the fixed warned comparison between consecutive user locations and the
// complete ordered drives through the stops, before any parking deductions.
// Supply every part as an atom on the common partition, conservatively
// charging even public travel. This proof neither chooses a route nor grants a warning.
func (g warnedParkingGraph) provesBound(start warnedStart, base warnedTraversal, stops []warnedProofStop, drives []warnedTraversal) bool {
	if len(stops) == 0 || len(drives) != len(stops)+1 ||
		!g.validComparison(base) || !g.followsTurns(drives) ||
		start.load != g.load || start.comparison != base.turns[0] || start.proposed != drives[0].turns[0] {
		return false
	}
	first, last := base.roads[0], base.roads[len(base.roads)-1]
	final := drives[len(drives)-1].roads
	from, to := drives[0].roads[0], final[len(final)-1]
	if !g.sameSourceCut(first.arc, first.lo, from.arc, from.lo) ||
		!g.sameSourceCut(last.arc, last.hi, to.arc, to.hi) {
		return false
	}
	for i, stop := range stops {
		in := drives[i].turns
		j := stop.join
		if j.load != g.load || j.original != stop.position || stop.position.offer() != OfferEligible ||
			j.arrival != in[len(in)-1] || j.departure != drives[i+1].turns[0] {
			return false
		}
	}
	// No public evidence is needed when charging the entire drive succeeds.
	if withinWarnedBound(base, drives) {
		return true
	}
	seeds := g.comparisonSeeds(base, stops)
	if len(seeds) == 0 {
		return false
	}
	charged := make([]warnedTraversal, len(drives))
	for i, drive := range drives {
		// Stop j joins drives j and j+1. Neither outer user location
		// contributes a parking exception.
		var areas []StopFeature
		for _, stop := range stops[max(0, i-1):min(i+1, len(stops))] {
			areas = append(areas, stop.position.Feature)
			areas = append(areas, stop.join.otherAreas...)
		}
		allowed := g.allowed(seeds, areas)

		// Preserve every gate and the original evidence for later comparisons.
		charged[i] = warnedTraversal{load: drive.load, complete: drive.complete, gates: drive.gates}
		for k, part := range drive.roads {
			if !allowed[drive.turns[k]] {
				charged[i].roads = append(charged[i].roads, part)
			}
		}
	}
	return withinWarnedBound(base, charged)
}
