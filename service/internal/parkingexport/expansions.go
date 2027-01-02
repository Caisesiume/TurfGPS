package parkingexport

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"strings"
)

// Limit retained states and outcomes as well as individual lines. Never
// reserve memory based on the declared count or the largest observed ID.
const maxExpansionBytes = 64 << 20

// Inventory converts pinned, explicit engine expansions into engine-v1.
func Inventory(v Version, input io.Reader, pin [32]byte) ([]byte, error) {
	if input == nil {
		return nil, errors.New("missing expansions")
	}
	limited := &io.LimitedReader{R: input, N: maxExpansionBytes + 1}
	h := sha256.New()
	var states []State
	var rows []Expansion
	err := scan(io.TeeReader(limited, h), v, "expansions-v1", func(f []string) error {
		if len(f) != 11 || (f[10] != "0" && f[10] != "1") {
			return errors.New("expected eleven fields with explicit dead-end bit")
		}
		id, err := engineID(f[0])
		if err != nil || id != len(states)+1 {
			return errors.New("expected consecutive state ID")
		}
		state, err := parseState(f[1:8])
		if err != nil {
			return err
		}
		allowed, err := expansionIDs(f[8])
		if err != nil {
			return err
		}
		denied, err := expansionIDs(f[9])
		if err != nil {
			return err
		}
		states = append(states, state)
		rows = append(rows, Expansion{From: id, Allowed: allowed, Denied: denied, DeadEnd: f[10] == "1"})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if limited.N == 0 {
		return nil, errors.New("expansions exceed size limit")
	}
	if !bytes.Equal(h.Sum(nil), pin[:]) {
		return nil, errors.New("expansions digest mismatch")
	}
	return EngineInventory(v, states, rows)
}

func expansionIDs(field string) ([]int, error) {
	if field == "-" {
		return nil, nil
	}
	var ids []int
	for raw := range strings.SplitSeq(field, ",") {
		id, err := engineID(raw)
		if err != nil || (len(ids) > 0 && id <= ids[len(ids)-1]) {
			return nil, errors.New("expected increasing expansion IDs")
		}
		ids = append(ids, id)
	}
	return ids, nil
}
