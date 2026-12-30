package planner

import "slices"

// warnedProofStop is planner evidence at one join, never client input.
// verifiedSystemStop requires the original system choice resolved to this
// position on both drives, including proof that each otherAreas outline
// also establishes this stop in the same publication. Matching coordinates
// or an eligible feature alone cannot establish that provenance.
type warnedProofStop struct {
	load               AccessLoad
	verifiedSystemStop bool
	position           StoppingPosition
	otherAreas         []StopFeature
}

// provesBound checks only FR-129's combined bound. The caller must supply
// the fixed warned comparison between consecutive user locations and the
// complete ordered drives through the stops, before any parking deductions.
// Supply every part as an atom on the common partition, conservatively
// charging even public travel. The caller must establish the first atom's
// restriction state independently for the comparison and the first drive
// from the verified start context and each route's first directed atom.
// A positive history ID alone cannot establish that context. This proof
// neither chooses a route nor grants a warning.
func (g warnedParkingGraph) provesBound(base warnedTraversal, stops []warnedProofStop, drives []warnedTraversal) bool {
	if len(stops) == 0 || len(drives) != len(stops)+1 || !g.complete ||
		!g.followsTurns([]warnedTraversal{base}) || !g.followsTurns(drives) {
		return false
	}
	for _, seed := range g.stretch {
		if !slices.Contains(base.turns, seed) {
			return false
		}
	}
	for _, stop := range stops {
		if !stop.verifiedSystemStop || stop.load != base.load || stop.position.offer() != OfferEligible {
			return false
		}
	}
	charged := make([]warnedTraversal, len(drives))
	for i, drive := range drives {
		// Stop j joins drives j and j+1. Neither outer user location
		// contributes a parking exception.
		var areas []StopFeature
		for _, stop := range stops[max(0, i-1):min(i+1, len(stops))] {
			areas = append(areas, stop.position.Feature)
			areas = append(areas, stop.otherAreas...)
		}
		allowed := g.allowed(base, areas)
		if allowed == nil {
			return false
		}

		// Preserve every gate and the original evidence for later comparisons.
		charged[i] = warnedTraversal{load: drive.load, complete: drive.complete, gates: drive.gates}
		for _, part := range drive.roads {
			if !allowed[part] {
				charged[i].roads = append(charged[i].roads, part)
			}
		}
	}
	return withinWarnedBound(base, charged)
}
