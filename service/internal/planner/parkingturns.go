package planner

import "io"

// Read only from the independent publisher. Compare the complete inventory
// on a graph copy so a failed scan cannot expose a partial publication.
func readParkingTurns(r io.Reader, g warnedParkingGraph, partition string) (publishedParkingTurns, bool) {
	g.published = publishedParkingTurns{g.load, g.version, []publishedParkingTurn{}}
	ok := scanParkingArtifact(r, g, partition, "turns", func(fields []string) bool {
		if len(fields) != 14 {
			return false
		}
		from, ok := parkingState(g, fields[:7])
		if !ok {
			return false
		}
		to, ok := parkingState(g, fields[7:])
		if !ok {
			return false
		}
		g.published.turns = append(g.published.turns, publishedParkingTurn{from, to})
		return true
	})
	if !ok || !g.matchesPublishedTurns() {
		return publishedParkingTurns{}, false
	}
	return g.published, true
}
