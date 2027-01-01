package parkingexport

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

// CheckWitnesses corroborates a separately pinned inventory for a closed,
// directed component with known roots. Supply whole, continuously routed
// approaches with their source-derived histories. A path beginning after a
// split cannot demonstrate legality from an earlier approach. This checks
// positive coverage; it cannot detect an entire branch omitted from both
// the independent source and the routes, or establish any public entrance.
func CheckWitnesses(v Version, inventory []byte, pin [32]byte, paths [][]State) error {
	if sha256.Sum256(inventory) != pin {
		return errors.New("wrong engine inventory digest")
	}
	states, turns, err := ReadTurns(bytes.NewReader(inventory), v)
	if err != nil {
		return err
	}
	ids := make(map[State]int, len(states))
	for id, s := range states {
		ids[s] = id
	}
	incoming := make(map[int]bool)
	witnessed := make(map[Turn]bool, len(turns))
	for _, turn := range turns {
		incoming[turn.To] = true
		witnessed[turn] = false
	}
	covered := make(map[int]bool)
	for i, path := range paths {
		if len(path) < 2 {
			return fmt.Errorf("witness %d lacks a transition", i)
		}
		previous := 0
		for _, state := range path {
			id, ok := ids[state]
			if !ok {
				return fmt.Errorf("unknown directed state in witness %d", i)
			}
			if previous == 0 {
				if incoming[id] {
					return fmt.Errorf("witness %d lacks its approach", i)
				}
			} else {
				move := Turn{previous, id}
				if _, ok := witnessed[move]; !ok {
					return fmt.Errorf("unpublished transition %d -> %d", previous, id)
				}
				witnessed[move] = true
			}
			covered[id] = true
			previous = id
		}
	}
	if len(covered) != len(states) {
		return errors.New("unwitnessed engine state")
	}
	for _, move := range turns {
		if !witnessed[move] {
			return fmt.Errorf("missing continuous witness for %d -> %d", move.From, move.To)
		}
	}
	return nil
}
