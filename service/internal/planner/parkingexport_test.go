package planner

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/parkingexport"
)

type parkingFiles struct {
	parkingexport.Bundle
	manifest []byte
}

func testParkingPublication(t *testing.T, v parkingexport.Version, engine, review string, b parkingexport.Bundle) (parkingPublication, parkingFiles) {
	t.Helper()
	pins := parkingexport.Pins{
		Engine: sha256.Sum256([]byte(engine)), ReviewInput: sha256.Sum256([]byte(review)),
		Turns: sha256.Sum256(b.Turns), Review: sha256.Sum256(b.Review),
	}
	data, err := parkingexport.Manifest(v, pins)
	if err != nil {
		t.Fatal(err)
	}
	return parkingPublication{v.Partition, pins}, parkingFiles{b, data}
}

func TestParkingExportRoundTrip(t *testing.T) {
	// Synthetic only. These independent inputs describe TestParkingArtifactBound.
	// State 5 is an explicit dead end. States 3 and 4 traverse way 4 in opposite directions.
	const header = "\t1\t" + sampleExtract + "\tauto\ttile-set\tcuts-A\t"
	const engine = "engine-v1" + header + "5\n" +
		"1\t1\t0\t1\t2\t0\t1\t1\t2\n" +
		"2\t2\t0\t2\t3\t0\t1\t1\t3\n" +
		"3\t4\t0\t3\t5\t0\t1\t1\t4\n" +
		"4\t4\t0\t5\t3\t0\t1\t1\t5\n" +
		"5\t3\t0\t3\t4\t0\t1\t1\t-\n"
	const review = "review-input-v1" + header + "2\n" +
		"entry\t1\t0\t1\t2\t0\t1\t1\tsynthetic-reviewer\tfixture-entry\n" +
		"exit\t3\t0\t3\t4\t0\t1\t1\tsynthetic-reviewer\tfixture-exit\n"
	version := parkingexport.Version{Load: 1, Extract: sampleExtract, Profile: "auto", Tiles: "tile-set", Partition: "cuts-A"}
	publish := func(t *testing.T, v parkingexport.Version, states, decisions string) (parkingPublication, parkingFiles) {
		t.Helper()
		b, err := parkingexport.Compile(v, strings.NewReader(states), strings.NewReader(decisions),
			sha256.Sum256([]byte(states)), sha256.Sum256([]byte(decisions)))
		if err != nil {
			t.Fatal(err)
		}
		return testParkingPublication(t, v, states, decisions, b)
	}

	area := StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 7, Restriction: NoRestrictionRecorded, SiteChecked: true}
	g := warnedParkingGraph{
		load: AccessLoad{1, sampleExtract}, version: parkingGraphVersion{"auto", "tile-set"},
		partition: "cuts-A", complete: true, markedBarriers: map[int64]bool{},
		lastCut: map[warnedArc]int{}, parts: map[warnedInterval]warnedParkingPart{},
	}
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
	g.legalTurns = map[parkingTurnState][]parkingTurnState{entry: {site}, site: {in}, in: {out}, out: {exit}}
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
	start := warnedStart{g.load, site, site}
	base, drives := leg(site), []warnedTraversal{leg(site, in), leg(out)}
	check := func(m parkingPublication, b parkingFiles) bool {
		return g.provesPublishedBound(m, b.manifest, bytes.NewReader(b.Review), bytes.NewReader(b.Turns), start, base, stops, drives)
	}
	trusted, bundle := publish(t, version, engine, review)
	if !check(trusted, bundle) {
		t.Fatal("planner refused the synthetic publication")
	}

	t.Run("verify before reading artifacts", func(t *testing.T) {
		stale := version
		stale.Load++
		data, err := parkingexport.Manifest(stale, trusted.pins)
		if err != nil {
			t.Fatal(err)
		}
		for _, manifest := range [][]byte{nil, data} {
			r, turns := bytes.NewReader(bundle.Review), bytes.NewReader(bundle.Turns)
			if g.provesPublishedBound(trusted, manifest, r, turns, start, base, stops, drives) ||
				r.Len() != len(bundle.Review) || turns.Len() != len(bundle.Turns) {
				t.Fatal("used artifacts with missing or stale manifest")
			}
		}
	})
	t.Run("different engine pin", func(t *testing.T) {
		other := trusted
		other.pins.Engine[0] ^= 1
		if check(other, bundle) {
			t.Fatal("accepted publication from another engine inventory")
		}
	})
	for _, field := range []string{"fixture-entry", "synthetic-reviewer"} {
		t.Run("replacement "+field, func(t *testing.T) {
			changed := strings.Replace(review, field, field+"-other", 1)
			updated, replacement := publish(t, version, engine, changed)
			if !bytes.Equal(bundle.Review, replacement.Review) || !bytes.Equal(bundle.Turns, replacement.Turns) {
				t.Fatal("private review change affected sanitized output")
			}
			if bytes.Equal(bundle.manifest, replacement.manifest) || !check(updated, replacement) {
				t.Fatal("expected a distinct publication valid under its own pins")
			}
			if check(trusted, replacement) {
				t.Fatal("accepted replacement publication under prior pins")
			}
		})
	}
	t.Run("reversed entry arc", func(t *testing.T) {
		reversed := strings.Replace(review, "entry\t1\t0\t1\t2", "entry\t1\t0\t2\t1", 1)
		_, err := parkingexport.Compile(version, strings.NewReader(engine), strings.NewReader(reversed),
			sha256.Sum256([]byte(engine)), sha256.Sum256([]byte(reversed)))
		if err == nil {
			t.Fatal("published a reviewed direction absent from the engine")
		}
	})
	t.Run("swapped entry and exit", func(t *testing.T) {
		swapped := strings.NewReplacer("entry\t", "exit\t", "exit\t", "entry\t").Replace(review)
		if check(publish(t, version, engine, swapped)) {
			t.Fatal("accepted reversed review roles")
		}
	})
	t.Run("wrong arrival history", func(t *testing.T) {
		other := strings.Replace(engine, "3\t4\t0\t3\t5\t0\t1\t1\t4\n", "3\t4\t0\t3\t5\t0\t1\t2\t4\n", 1)
		if check(publish(t, version, other, review)) {
			t.Fatal("accepted different history on the same road")
		}
	})
	t.Run("other partition", func(t *testing.T) {
		v := version
		v.Partition = "cuts-B"
		if check(publish(t, v, strings.Replace(engine, "cuts-A", "cuts-B", 1), strings.Replace(review, "cuts-A", "cuts-B", 1))) {
			t.Fatal("accepted publication for different cuts")
		}
	})
	// Change only the line ending so parsed rows stay identical.
	for _, stream := range []string{"review", "turns"} {
		t.Run("tampered "+stream, func(t *testing.T) {
			changed := bundle
			target := &changed.Review
			if stream == "turns" {
				target = &changed.Turns
			}
			*target = bytes.Replace(*target, []byte("\n"), []byte("\r\n"), 1)
			if check(trusted, changed) {
				t.Fatal("accepted altered bytes under the original pins")
			}
		})
	}
}
