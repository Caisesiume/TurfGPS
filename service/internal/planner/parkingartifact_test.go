package planner

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

const sampleExtract = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestParkingArtifactFormat(t *testing.T) {
	g := warnedParkingGraph{load: AccessLoad{1, sampleExtract}, version: parkingGraphVersion{"auto", "tile-set"}}
	header := "review-v1\t1\t" + sampleExtract + "\tauto\ttile-set\tcuts-A\t1"
	read := func(r io.Reader) bool {
		return scanParkingArtifact(r, g, "cuts-A", "review", func(row []string) bool {
			return len(row) == 1 && row[0] == "ok"
		})
	}
	good := header + "\nok\n"
	if !read(strings.NewReader(good)) {
		t.Fatal("valid inventory refused")
	}
	for name, input := range map[string]string{
		"extra": good + "ok\n", "empty row": good + "\n", "short": header + "\n",
		"invalid row": header + "\nbad\n", "version": strings.Replace(good, "v1", "v2", 1),
		"partition":      strings.Replace(good, "cuts-A", "cuts-B", 1),
		"extract":        strings.Replace(good, sampleExtract, strings.Repeat("a", 64), 1),
		"unknown column": header + "\textra\nok\n", "large count": header + strings.Repeat("0", 40) + "\nok\n",
		"padded": strings.Replace(good, "\t1\n", "\t01\n", 1),
	} {
		if read(strings.NewReader(input)) {
			t.Errorf("accepted %s", name)
		}
	}
	if read(io.MultiReader(strings.NewReader(good), iotest.ErrReader(errors.New("disk error")))) {
		t.Fatal("accepted a failed read after the last row")
	}
}

// A marked road leads directly to a lot. The independent artifacts
// describe both directions through the stop, without a reversed entry.
func TestParkingArtifactBound(t *testing.T) {
	g := warnedParkingGraph{
		partition: "cuts-A",
		load:      AccessLoad{1, sampleExtract}, version: parkingGraphVersion{"auto", "tile-set"}, complete: true,
		parts: map[warnedInterval]warnedParkingPart{}, lastCut: map[warnedArc]int{},
		legalTurns: map[parkingTurnState][]parkingTurnState{}, markedBarriers: map[int64]bool{},
	}
	area := StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 7, Restriction: NoRestrictionRecorded, SiteChecked: true}
	add := func(way, from, to int64, marked bool, within ...StopFeature) parkingTurnState {
		arc := warnedArc{way, 0, from, to}
		p := warnedInterval{arc, 0, 1}
		g.lastCut[arc] = 1
		g.parts[p] = warnedParkingPart{marked: marked, unmarked: !marked, within: within}
		return parkingTurnState{p, 1}
	}
	entry, site, exit := add(1, 1, 2, false), add(2, 2, 3, true), add(3, 3, 4, false)
	in, out := add(4, 3, 5, false, area), add(4, 5, 3, false, area)
	g.origins = warnedOrigins{g.load, true, []parkingTurnState{entry}}
	g.legalTurns[entry] = []parkingTurnState{site}
	g.legalTurns[site] = []parkingTurnState{in}
	g.legalTurns[in] = []parkingTurnState{out}
	g.legalTurns[out] = []parkingTurnState{exit}
	g.clearTurns = g.legalTurns
	leg := func(states ...parkingTurnState) warnedTraversal {
		v := warnedTraversal{load: g.load, complete: true, turns: states}
		for _, s := range states {
			v.roads = append(v.roads, s.part)
		}
		return v
	}
	pos := StoppingPosition{DrivingWayID: 4, Feature: area}
	stops := []warnedProofStop{{pos, warnedJoin{load: g.load, original: pos, arrival: in, departure: out}}}
	base, drives := leg(site), []warnedTraversal{leg(site, in), leg(out)}
	start := warnedStart{g.load, site, site}
	header := "-v1\t1\t" + sampleExtract + "\tauto\ttile-set\tcuts-A\t"
	review := "review" + header + "2\nentry\t1\t0\t1\t2\t0\t1\t1\nexit\t3\t0\t3\t4\t0\t1\t1\n"
	turns := "turns" + header + "4\n" +
		"1\t0\t1\t2\t0\t1\t1\t2\t0\t2\t3\t0\t1\t1\n" +
		"2\t0\t2\t3\t0\t1\t1\t4\t0\t3\t5\t0\t1\t1\n" +
		"4\t0\t3\t5\t0\t1\t1\t4\t0\t5\t3\t0\t1\t1\n" +
		"4\t0\t5\t3\t0\t1\t1\t3\t0\t3\t4\t0\t1\t1\n"
	version := parkingexport.Version{Load: 1, Extract: sampleExtract, Profile: "auto", Tiles: "tile-set", Partition: "cuts-A"}
	trusted, files := testParkingPublication(t, version, "fixture-engine", "fixture-review", parkingexport.Bundle{
		Review: []byte(review), Turns: []byte(turns),
	})
	check := func(m parkingPublication, entrances, legal string) bool {
		return g.provesPublishedBound(m, files.manifest, strings.NewReader(entrances), strings.NewReader(legal), start, base, stops, drives)
	}
	if !check(trusted, review, turns) {
		t.Fatal("independent reviewed round trip failed")
	}
	if g.provesBound(start, base, stops, drives) {
		t.Fatal("reused evidence after decision")
	}
	g.partition = "cuts-B"
	if check(trusted, review, turns) {
		t.Fatal("inventory for equal ranks but different cut positions")
	}
	g.partition = "cuts-A"
	other := trusted
	other.partition = "cuts-B"
	if check(other, review, turns) {
		t.Fatal("changed partition")
	}
	other = trusted
	other.pins.Review[0] ^= 1
	if check(other, review, turns) {
		t.Fatal("unreviewed entrance artifact")
	}
	other = trusted
	other.pins.Turns[0] ^= 1
	if check(other, review, turns) {
		t.Fatal("replacement turn artifact")
	}
	// The file alone cannot manufacture a legal way back.
	delete(g.legalTurns, out)
	if check(trusted, review, turns) {
		t.Fatal("no public exit")
	}
}
