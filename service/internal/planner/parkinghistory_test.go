package planner

import (
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParkingViaWayHistory(t *testing.T) {
	const offset = 9000000000000300000
	data, err := os.ReadFile("../valhalla/testdata/via-way-history.osm")
	if err != nil {
		t.Fatal(err)
	}
	type tag struct {
		Key   string `xml:"k,attr"`
		Value string `xml:"v,attr"`
	}
	var fixture struct {
		Tags []tag `xml:"relation>tag"`
		Ways []struct {
			Tags  []tag `xml:"tag"`
			ID    int64 `xml:"id,attr"`
			Nodes []struct {
				Ref int64 `xml:"ref,attr"`
			} `xml:"nd"`
		} `xml:"way"`
		Members []struct {
			Role string `xml:"role,attr"`
			Ref  int64  `xml:"ref,attr"`
		} `xml:"relation>member"`
	}
	if err := xml.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	m := fixture.Members
	if !slices.Contains(fixture.Tags, tag{"restriction", "no_left_turn"}) ||
		len(m) != 3 || m[0].Role != "from" || m[1].Role != "via" || m[2].Role != "to" ||
		m[0].Ref != offset+11 || m[1].Ref != offset+13 || m[2].Ref != offset+14 {
		t.Fatalf("changed restriction: %v", m)
	}
	g := warnedParkingGraph{
		load:    AccessLoad{1, fmt.Sprintf("%x", sha256.Sum256(data))},
		version: parkingGraphVersion{"auto", "history"}, partition: "node4", complete: true,
		parts: map[warnedInterval]warnedParkingPart{}, lastCut: map[warnedArc]int{}, markedBarriers: map[int64]bool{},
	}
	ways := map[int64][]parkingTurnState{}
	for _, w := range fixture.Ways {
		if len(w.Nodes) < 2 || !slices.Contains(w.Tags, tag{"oneway", "yes"}) {
			t.Fatalf("expected one-way fixture road %d", w.ID)
		}
		for i, n := range w.Nodes[1:] {
			arc := warnedArc{w.ID, i, w.Nodes[i].Ref, n.Ref}
			p := warnedInterval{arc, 0, 1}
			g.lastCut[arc] = 1
			g.parts[p] = warnedParkingPart{unmarked: true}
			ways[w.ID-offset] = append(ways[w.ID-offset], parkingTurnState{p, 1})
		}
	}
	if len(ways[13]) != 2 || ways[13][0].part.arc.to != offset+4 {
		t.Fatal("expected node 4 inside way 13")
	}
	a, b, left, straight, exit := ways[11][0], ways[12][0], ways[14][0], ways[15][0], ways[17][0]
	x, y := ways[16][0], ways[16][1]
	in, out := ways[13][0], ways[13][1]
	blockedIn, blockedOut := parkingTurnState{in.part, 2}, parkingTurnState{out.part, 2}
	g.origins = warnedOrigins{g.load, true, []parkingTurnState{a, b}}
	g.legalTurns = map[parkingTurnState][]parkingTurnState{
		a: {blockedIn}, blockedIn: {blockedOut}, blockedOut: {straight},
		b: {in}, in: {out}, out: {left, straight},
		left: {exit}, straight: {x}, x: {y}, y: {exit},
	}
	g.clearTurns = g.legalTurns

	// Hand-listed fixture inventories, independent of the candidate adjacency.
	row := func(s parkingTurnState) string {
		p := s.part
		return fmt.Sprintf("%d\t%d\t%d\t%d\t0\t1\t%d", p.arc.way, p.arc.segment, p.arc.from, p.arc.to, s.history)
	}
	header := "-v1\t1\t" + g.load.SHA256 + "\tauto\thistory\tnode4\t"
	review := "review" + header + "3\nentry\t" + row(a) + "\nentry\t" + row(b) + "\nexit\t" + row(exit) + "\n"
	turns := "turns" + header + "11\n"
	for _, pair := range [][2]parkingTurnState{
		{a, blockedIn}, {b, in}, {blockedIn, blockedOut}, {in, out},
		{blockedOut, straight}, {out, straight}, {out, left}, {left, exit}, {straight, x}, {x, y}, {y, exit},
	} {
		turns += row(pair[0]) + "\t" + row(pair[1]) + "\n"
	}
	pub := parkingPublication{"node4", sha256.Sum256([]byte(review)), sha256.Sum256([]byte(turns))}
	leg := func(states ...parkingTurnState) warnedTraversal {
		v := warnedTraversal{load: g.load, complete: true, turns: states}
		for _, s := range states {
			v.roads = append(v.roads, s.part)
		}
		return v
	}
	pos := StoppingPosition{DrivingWayID: offset + 13, Feature: StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 42, Restriction: NoRestrictionRecorded, SiteChecked: true}}
	check := func(base, before, after warnedTraversal) bool {
		start := warnedStart{g.load, base.turns[0], before.turns[0]}
		stop := warnedProofStop{pos, warnedJoin{load: g.load, original: pos, arrival: before.turns[1], departure: after.turns[0]}}
		return g.provesPublishedBound(pub, strings.NewReader(review), strings.NewReader(turns), start, base, []warnedProofStop{stop}, []warnedTraversal{before, after})
	}
	detour := leg(a, blockedIn, blockedOut, straight, x, y, exit)
	direct := leg(b, in, out, left, exit)
	arrive, depart := leg(a, blockedIn), leg(out, left, exit)
	if !check(detour, arrive, leg(blockedOut, straight, x, y, exit)) {
		t.Fatal("legal detour refused")
	}
	if !check(direct, leg(b, in), depart) {
		t.Fatal("legal alternate entry refused")
	}
	if g.followsTurns([]warnedTraversal{arrive, depart}) || check(detour, arrive, depart) {
		t.Fatal("accepted 11 → 13 → 14 across node 4")
	}
	// Same roads as the comparison: only the history changes at the stop.
	if check(detour, arrive, leg(out, straight, x, y, exit)) {
		t.Fatal("reset via-way history at stop")
	}
	g.legalTurns[blockedIn] = append(g.legalTurns[blockedIn], out)
	if check(direct, leg(b, in), depart) {
		t.Fatal("accepted graph with unpublished splice")
	}
}
