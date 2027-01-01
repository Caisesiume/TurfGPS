package planner

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

type viaWayWalks struct {
	Version parkingexport.Version
	Pin     [32]byte
	Paths   [][]parkingexport.State
}

func TestParkingViaWayHistory(t *testing.T) {
	checkParkingViaWayHistory(t, nil)
}

func checkParkingViaWayHistory(t *testing.T, routed *viaWayWalks) {
	const offset = 9000000000000300000
	data, err := os.ReadFile("../valhalla/testdata/via-way-history.osm")
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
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
	version := parkingexport.Version{Load: 1, Extract: fmt.Sprintf("%x", sha256.Sum256(data)), Profile: "auto", Tiles: "history", Partition: "node4"}
	if routed != nil {
		version = routed.Version
	}
	g := warnedParkingGraph{
		load:    AccessLoad{version.Load, version.Extract},
		version: parkingGraphVersion{version.Profile, version.Tiles}, partition: version.Partition, complete: true,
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

	// Synthetic decisions and test-only pins. No public access is asserted.
	body, err := os.ReadFile("../valhalla/testdata/via-way-engine.tsv")
	if err != nil {
		t.Fatal(err)
	}
	header := fmt.Sprintf("\t%d\t%s\t%s\t%s\t%s\t", version.Load, version.Extract, version.Profile, version.Tiles, version.Partition)
	engine := "engine-v1" + header + "11\n" + strings.ReplaceAll(string(body), "\r\n", "\n")
	pin := sha256.Sum256([]byte(engine))
	if routed != nil {
		pin = routed.Pin
		if err := parkingexport.CheckWitnesses(version, []byte(engine), pin, routed.Paths); err != nil {
			t.Fatal(err)
		}
	}
	review := "review-input-v1" + header + "3\n" +
		"entry\t9000000000000300011\t0\t9000000000000300001\t9000000000000300003\t0\t1\t1\tfixture-reviewer\tfixture-entry-11\n" +
		"entry\t9000000000000300012\t0\t9000000000000300002\t9000000000000300003\t0\t1\t1\tfixture-reviewer\tfixture-entry-12\n" +
		"exit\t9000000000000300017\t0\t9000000000000300006\t9000000000000300009\t0\t1\t1\tfixture-reviewer\tfixture-exit-17\n"
	bundle, err := parkingexport.Compile(version, strings.NewReader(engine), strings.NewReader(review),
		pin, sha256.Sum256([]byte(review)))
	if err != nil {
		t.Fatal(err)
	}
	pub, files := testParkingPublication(t, version, engine, review, bundle)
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
		return g.provesPublishedBound(pub, files.manifest, bytes.NewReader(bundle.Review), bytes.NewReader(bundle.Turns), start, base, []warnedProofStop{stop}, []warnedTraversal{before, after})
	}
	detour := leg(a, blockedIn, blockedOut, straight, x, y, exit)
	direct := leg(b, in, out, left, exit)
	if routed != nil {
		if len(routed.Paths) != 3 {
			t.Fatal("expected three continuous approaches")
		}
		// Match the independent fixture before slicing at node 4. Preserve
		// every routed field, including history on both sides of the stop.
		drive := func(i int, want warnedTraversal) warnedTraversal {
			var states []parkingTurnState
			for _, s := range routed.Paths[i] {
				arc := warnedArc{s.Way, s.Segment, s.From, s.To}
				states = append(states, parkingTurnState{warnedInterval{arc, s.Lo, s.Hi}, s.History})
			}
			if !slices.Equal(states, want.turns) {
				t.Fatalf("changed continuous drive %d: %+v", i, states)
			}
			return leg(states...)
		}
		detour = drive(0, detour)
		direct = drive(1, direct)
		drive(2, leg(b, in, out, straight))
	}
	arrive, depart := leg(detour.turns[:2]...), leg(direct.turns[2:]...)
	if !check(detour, arrive, leg(detour.turns[2:]...)) {
		t.Fatal("legal detour refused")
	}
	if !check(direct, leg(direct.turns[:2]...), depart) {
		t.Fatal("legal alternate entry refused")
	}
	if g.followsTurns([]warnedTraversal{arrive, depart}) || check(detour, arrive, depart) {
		t.Fatal("accepted 11 → 13 → 14 across node 4")
	}
	// Same roads as the comparison: only the history changes at the stop.
	reset := slices.Clone(detour.turns[2:])
	reset[0].history = depart.turns[0].history
	if check(detour, arrive, leg(reset...)) {
		t.Fatal("reset via-way history at stop")
	}
	if check(detour, arrive, leg(detour.turns[3:]...)) {
		t.Fatal("accepted missing departure segment at node 4")
	}
	g.legalTurns[blockedIn] = append(g.legalTurns[blockedIn], out)
	if check(direct, leg(direct.turns[:2]...), depart) {
		t.Fatal("accepted graph with unpublished splice")
	}
}
