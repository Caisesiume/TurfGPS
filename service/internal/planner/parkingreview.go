package planner

import "io"

// readParkingReview reads independently reviewed public states. The same
// state may serve both roles only when explicitly listed for each one.
// Comparison with the complete origin search remains in matchesEntrances.
func readParkingReview(r io.Reader, g warnedParkingGraph, partition string) (reviewedEntrances, bool) {
	review := reviewedEntrances{load: g.load, version: g.version}
	entries := make(map[parkingTurnState]bool)
	exits := make(map[parkingTurnState]bool)
	ok := scanParkingArtifact(r, g, partition, "review", func(fields []string) bool {
		if len(fields) != 8 {
			return false
		}
		state, valid := parkingState(g, fields[1:])
		if !valid || !g.parts[state.part].unmarked {
			return false
		}
		switch fields[0] {
		case "entry":
			if entries[state] {
				return false
			}
			entries[state] = true
			review.entries = append(review.entries, state)
		case "exit":
			if exits[state] {
				return false
			}
			exits[state] = true
			review.exits = append(review.exits, state)
		default:
			return false
		}
		return true
	})
	if !ok || len(review.entries) == 0 || len(review.exits) == 0 {
		return reviewedEntrances{}, false
	}
	return review, true
}
