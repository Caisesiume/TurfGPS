package planner

import (
	"math"
	"slices"
)

// SourceSpan describes one matched step on an original OSM way. Segment
// indexes the consecutive node pair A,B from zero. From and To are exact
// fractions in source order. Gate flags are the marked state at each node.
type SourceSpan struct {
	WayID        int64
	Segment      int
	A, B         int64
	From, To     float64
	GateA, GateB bool
}

// sameWarnedDrive requires the ordinary drive and both sides of every stop.
// Keep intervals compressed across cuts for linear storage and O(n log n) work.
// Without reachability and parking proofs, charge even unmarked intervals.
func sameWarnedDrive(load AccessLoad, traces [][]SourceSpan) bool {
	if len(traces) < 3 {
		return false
	}
	for _, trace := range traces {
		if len(trace) == 0 {
			return false
		}
	}

	// A node occurrence belongs to both neighbouring segments, even if
	// they were matched on separate visits. Markings belong to node IDs.
	type occurrence struct {
		way   int64
		index int
	}
	nodes := make(map[occurrence]int64)
	gates := make(map[int64]bool)
	record := func(key occurrence, id int64, marked bool) bool {
		if old, ok := nodes[key]; ok && old != id {
			return false
		}
		if old, ok := gates[id]; ok && old != marked {
			return false
		}
		nodes[key], gates[id] = id, marked
		return true
	}
	// A single sorted union refines every segment's partition. Only
	// indices on the same directed source occurrence are compared.
	offsets := []float64{0, 1}
	for _, trace := range traces {
		for _, s := range trace {
			// area_run_part.seg is a one-based PostgreSQL integer.
			if s.WayID <= 0 || s.Segment < 0 || s.Segment >= math.MaxInt32 ||
				s.A <= 0 || s.B <= 0 || s.A == s.B || s.From == s.To ||
				!(0 <= s.From && s.From <= 1 && 0 <= s.To && s.To <= 1) ||
				!record(occurrence{s.WayID, s.Segment}, s.A, s.GateA) ||
				!record(occurrence{s.WayID, s.Segment + 1}, s.B, s.GateB) {
				return false
			}
			offsets = append(offsets, s.From, s.To)
		}
	}
	slices.Sort(offsets)
	cuts := make(map[float64]int)
	for i, f := range slices.Compact(offsets) {
		cuts[f] = i
	}
	base := partitionWarnedDrive(load, traces[:1], cuts)
	legs := partitionWarnedDrive(load, traces[1:], cuts)
	return len(base) == 1 && len(legs) == len(traces)-1 &&
		slices.Equal(warnedRuns(base), warnedRuns(legs)) && withinWarnedBound(base[0], legs)
}

// partitionWarnedDrive carries continuity across leg seams. Charge the
// first node once, then each arrival, including returns to the same gate.
func partitionWarnedDrive(load AccessLoad, traces [][]SourceSpan, cuts map[float64]int) []warnedTraversal {
	last := len(cuts) - 1
	var prev warnedInterval
	legs := make([]warnedTraversal, len(traces))
	for i, trace := range traces {
		leg := warnedTraversal{load: load, complete: true}
		for j, s := range trace {
			arc := warnedArc{s.WayID, s.Segment, s.A, s.B}
			start, end := s.GateA, s.GateB
			lo, ok := cuts[s.From]
			hi, valid := cuts[s.To]
			if !ok || !valid || lo < 0 || hi < 0 || lo > last || hi > last {
				return nil
			}
			if s.From > s.To {
				// Reflect ranks, never fractions: 1-f can erase a cut.
				lo, hi = last-lo, last-hi
				arc.from, arc.to = arc.to, arc.from
				start, end = end, start
			}
			if lo >= hi {
				return nil
			}
			switch {
			case i == 0 && j == 0:
				if lo == 0 && start {
					leg.gates = append(leg.gates, arc.from)
				}
			case prev.hi == last:
				if lo != 0 || prev.arc.to != arc.from {
					return nil
				}
			case prev.arc != arc || prev.hi != lo:
				return nil // interior cuts only permit exact continuation
			}
			if hi == last && end {
				leg.gates = append(leg.gates, arc.to)
			}
			prev = warnedInterval{arc, lo, hi}
			leg.roads = append(leg.roads, prev)
		}
		legs[i] = leg
	}
	return legs
}

// Ignore subdivision only for the order check. The bound receives every
// original interval so repeated passages retain their multiplicity.
func warnedRuns(legs []warnedTraversal) []warnedInterval {
	var runs []warnedInterval
	for _, leg := range legs {
		for _, part := range leg.roads {
			if n := len(runs); n > 0 && runs[n-1].arc == part.arc && runs[n-1].hi == part.lo {
				runs[n-1].hi = part.hi
			} else {
				runs = append(runs, part)
			}
		}
	}
	return runs
}
