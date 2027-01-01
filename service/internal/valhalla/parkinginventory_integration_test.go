//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

// This closed, pinned component has whole forward segments and exactly one
// unconditional restriction. Neither route samples nor the reference TSV
// define the state universe. This cannot establish regional completeness.
func viaWayInventory(v parkingexport.Version, source *historyFixture, paths [][]parkingexport.State) ([]byte, error) {
	if err := source.validate(); err != nil {
		return nil, err
	}
	if len(source.ways) != 7 {
		return nil, fmt.Errorf("unexpected history component size %d", len(source.ways))
	}
	members := source.restriction.Members
	from, via, to := members[0].Ref, members[1].Ref, members[2].Ref
	const ordinary, restricted = 1, 2
	var states []parkingexport.State
	for _, id := range slices.Sorted(maps.Keys(source.ways)) {
		nodes := source.ways[id].Nodes
		histories := []int{ordinary}
		if id == via {
			histories = []int{restricted, ordinary}
		}
		for _, history := range histories {
			for i, n := range nodes[1:] {
				states = append(states, parkingexport.State{Way: id, Segment: i, From: nodes[i], To: n, Hi: 1, History: history})
			}
		}
	}

	type step struct{ a, b parkingexport.State }
	seen := make(map[step]bool)
	for _, path := range paths {
		for i := 1; i < len(path); i++ {
			seen[step{path[i-1], path[i]}] = true
		}
	}
	rows := make([]parkingexport.Expansion, len(states))
	for i, a := range states {
		row := &rows[i]
		row.From = i + 1
		row.DeadEnd = a.To == historyBase+9
		for j, b := range states {
			if a.To != b.From {
				continue
			}
			// Entering from the restricted way sets the history. The bend
			// inside the via way must retain whichever history entered it.
			carry := a.Way == from || (a.Way == via && a.History == restricted)
			wrongHistory := b.Way == via && (b.History == restricted) != carry
			prohibited := a.Way == via && a.History == restricted && b.Way == to
			witnessed := seen[step{a, b}]
			switch {
			case wrongHistory || prohibited:
				if witnessed {
					return nil, fmt.Errorf("forbidden witness %d -> %d", i+1, j+1)
				}
				row.Denied = append(row.Denied, j+1)
			case witnessed:
				row.Allowed = append(row.Allowed, j+1)
			default:
				return nil, fmt.Errorf("missing continuous witness %d -> %d", i+1, j+1)
			}
		}
	}
	inventory, err := parkingexport.EngineInventory(v, states, rows)
	if err != nil {
		return nil, err
	}
	// Also reject extraneous states, disconnected steps and partial approaches.
	if err := parkingexport.CheckWitnesses(v, inventory, sha256.Sum256(inventory), paths); err != nil {
		return nil, err
	}
	return inventory, nil
}

func TestViaWayInventory(t *testing.T) {
	source, digest := checkedHistorySource(t, historyPath)
	v := parkingexport.Version{Load: 1, Extract: digest, Profile: costingCar, Tiles: "offline", Partition: "via-way-history-node4-v1"}
	// Synthetic continuous observations for this offline test only.
	walk := func(ids ...int64) []parkingexport.State {
		t.Helper()
		var path []Segment
		for _, id := range ids {
			w := source.ways[historyBase+id]
			for i, n := range w.Nodes[1:] {
				path = append(path, Segment{Way: w.ID, Index: i, From: w.Nodes[i], To: n})
			}
		}
		states, err := viaWayWalk(source.ways, source.restriction, path)
		if err != nil {
			t.Fatal(err)
		}
		return states
	}
	detour, left, straight := walk(11, 13, 15, 16, 17), walk(12, 13, 14, 17), walk(12, 13, 15)
	paths := [][]parkingexport.State{detour, left, straight}
	got, err := viaWayInventory(v, source, paths)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, viaWayReference(t, v)) {
		t.Fatalf("unexpected inventory:\n%s", got)
	}
	if _, err := viaWayInventory(v, source, paths[:2]); err == nil {
		t.Fatal("missing straight transition treated as denied")
	}
	if _, err := viaWayInventory(v, source, paths[1:]); err == nil {
		t.Fatal("accepted an entirely missing restricted approach")
	}
	// Keep full positive coverage so extra invalid evidence cannot hide
	// behind an unrelated missing transition.
	for name, bad := range map[string][]parkingexport.State{
		"restricted":     slices.Concat(detour[:3], left[3:]),
		"wrong approach": slices.Concat(detour[:1], left[1:]),
		"reset at bend":  slices.Concat(detour[:2], left[2:]),
		"restart":        left[2:],
		"disconnected":   {left[0], left[3]},
	} {
		if _, err := viaWayInventory(v, source, append(paths, bad)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
