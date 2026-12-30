package planner

import (
	"maps"
	"slices"
)

// warnedArc identifies a directed pair of consecutive OSM nodes. segment
// is the zero-based index of the pair in the published way, even when
// driven backwards. A way can visit the same pair more than once.
type warnedArc struct {
	way      int64
	segment  int
	from, to int64
}

// [lo, hi) uses ordered cut indices on the arc. All traversals in a
// comparison must use ONE common partition, including every leg endpoint,
// junction, barrier and area boundary. Never round positions to a grid
// or use indices local to a leg's shape.
type warnedInterval struct {
	arc    warnedArc
	lo, hi int
}

// warnedTraversal records only the uses subject to FR-129's bound.
// Include marked and behind-marking intervals except where a leg-specific
// parking proof exempts an unmarked part. Include a node ID once per
// actual marked barrier passage, even across a split at a stop.
//
// complete requires proof for the entire leg in this publication, even
// when both lists are empty. Edge lacks node identity and reachability,
// and Leg.Marked merges adjacent hits for display. Neither establishes
// completeness. Keep the live refusal until that evidence is available.
type warnedTraversal struct {
	load     AccessLoad
	complete bool
	roads    []warnedInterval
	gates    []int64
	// For provesBound only, one restriction state per actual atom in
	// roads, in this load. Supply the entire path before any deductions.
	turns []parkingTurnState
}

// withinWarnedBound checks only the combined subset condition (RD-080).
// The caller must fix base from the two user locations alone, before
// considering stops, and supply every intervening driving leg together.
func withinWarnedBound(base warnedTraversal, legs []warnedTraversal) bool {
	if base.load.ID <= 0 || base.load.SHA256 == "" || len(legs) == 0 ||
		(len(base.roads) == 0 && len(base.gates) == 0) {
		return false
	}

	gates := make(map[int64]int)
	changes := make(map[warnedArc]map[int]int)
	add := func(v warnedTraversal, delta int) bool {
		if !v.complete || v.load != base.load {
			return false
		}
		for _, id := range v.gates {
			gates[id] += delta
			if id <= 0 || gates[id] < 0 {
				return false
			}
		}
		for _, part := range v.roads {
			a := part.arc
			if a.way <= 0 || a.segment < 0 || a.from <= 0 || a.to <= 0 || a.from == a.to ||
				part.lo < 0 || part.lo >= part.hi {
				return false
			}
			if changes[a] == nil {
				changes[a] = make(map[int]int)
			}
			changes[a][part.lo] += delta
			changes[a][part.hi] -= delta
		}
		return true
	}

	if !add(base, 1) {
		return false
	}
	for _, leg := range legs {
		if !add(leg, -1) {
			return false
		}
	}

	// Combine starts and ends at each cut before checking the next
	// interval. Two legs meeting at a stop consume a single traversal,
	// but any overlap consumes two for precisely the shared portion.
	for _, cuts := range changes {
		remaining := 0
		for _, cut := range slices.Sorted(maps.Keys(cuts)) {
			remaining += cuts[cut]
			if remaining < 0 {
				return false
			}
		}
	}
	return true
}
