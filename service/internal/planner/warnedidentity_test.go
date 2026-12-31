package planner

import (
	"math"
	"testing"
)

func TestWarnedParkingSourceIdentity(t *testing.T) {
	// A marked comparison reaches node 2. The proposal adds a parking
	// visit at 3 and returns over both cuts of the same occurrence.
	load := AccessLoad{ID: 1, SHA256: "map"}
	area := StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 7, Restriction: NoRestrictionRecorded, SiteChecked: true}
	pos := StoppingPosition{DrivingWayID: 9, Feature: area}
	for _, tc := range []struct {
		name               string
		base, spur, hidden warnedArc
		reverseCuts        int
		want               bool
	}{
		{"parking out and back", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 2, 4, 3}, 2, true},
		{"decreasing source ordinals", warnedArc{9, 2, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 0, 4, 3}, 2, true},
		{"reverse and highest valid ordinal", warnedArc{9, math.MaxInt32 - 3, 1, 2}, warnedArc{9, math.MaxInt32 - 2, 2, 3}, warnedArc{9, math.MaxInt32 - 1, 4, 3}, 2, true},
		{"repeated pair", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 2, 3, 2}, 2, true},
		{"gap in coverage", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 3, 5, 4}, 2, true},
		{"comparison overflow", warnedArc{9, math.MaxInt32, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 2, 4, 3}, 2, false},
		{"proposal overflow", warnedArc{9, 0, 1, 2}, warnedArc{9, math.MaxInt32, 2, 3}, warnedArc{9, 2, 4, 3}, 2, false},
		{"hidden overflow", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, math.MaxInt32, 4, 3}, 2, false},
		{"disjoint neighbours", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 2, 4, 5}, 2, false},
		{"both neighbours require node 2", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 2, 4, 2}, 2, false},
		{"conflicting occurrence", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 0, 4, 2}, 2, false},
		{"conflicting reverse cuts", warnedArc{9, 0, 1, 2}, warnedArc{9, 1, 2, 3}, warnedArc{9, 2, 4, 3}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := warnedParkingGraph{load: load, complete: true,
				parts: map[warnedInterval]warnedParkingPart{}, lastCut: map[warnedArc]int{},
				markedBarriers: map[int64]bool{}, legalTurns: map[parkingTurnState][]parkingTurnState{},
			}
			g.clearTurns = g.legalTurns
			add := func(a warnedArc, n int, marked bool) []parkingTurnState {
				g.lastCut[a] = n
				var states []parkingTurnState
				for i := range n {
					p := warnedInterval{a, i, i + 1}
					g.parts[p] = warnedParkingPart{marked: marked, unmarked: !marked, within: []StopFeature{area}}
					states = append(states, parkingTurnState{p, 1})
				}
				return states
			}
			site := add(tc.base, 1, true)[0]
			out := add(tc.spur, 2, false)
			reverse := tc.spur
			reverse.from, reverse.to = reverse.to, reverse.from
			back := add(reverse, tc.reverseCuts, false)
			add(tc.hidden, 1, false) // outside the traversed histories
			arrival := append([]parkingTurnState{site}, out...)
			entry := add(warnedArc{10, 0, 6, 1}, 1, false)[0]
			exit := add(warnedArc{11, 0, 2, 7}, 1, false)[0]
			g.version = parkingGraphVersion{"car", "tiles"}
			g.origins = warnedOrigins{load, true, []parkingTurnState{entry}}
			g.reviewed = reviewedEntrances{load, g.version, []parkingTurnState{entry}, []parkingTurnState{exit}}
			g.published = publishedParkingTurns{load, g.version, []publishedParkingTurn{
				{entry, site}, {site, out[0]}, {out[0], out[1]}, {out[1], back[0]},
			}}
			if len(back) == 2 {
				g.published.turns = append(g.published.turns, publishedParkingTurn{back[0], back[1]})
			}
			g.published.turns = append(g.published.turns, publishedParkingTurn{back[len(back)-1], exit})
			path := append([]parkingTurnState{entry}, arrival...)
			path = append(path, back...)
			path = append(path, exit)
			for i, s := range path[1:] {
				g.legalTurns[path[i]] = []parkingTurnState{s}
			}
			leg := func(states []parkingTurnState) warnedTraversal {
				v := warnedTraversal{load: load, complete: true, turns: states}
				for _, s := range states {
					v.roads = append(v.roads, s.part)
				}
				return v
			}
			stop := warnedProofStop{pos, warnedJoin{load: load, original: pos, arrival: out[1], departure: back[0]}}
			start := warnedStart{load, site, site}
			drives := []warnedTraversal{leg(arrival), leg(back)}
			if got := g.provesBound(start, leg(arrival[:1]), []warnedProofStop{stop}, drives); got != tc.want {
				t.Fatalf("provesBound = %t, want %t", got, tc.want)
			}
		})
	}
}
