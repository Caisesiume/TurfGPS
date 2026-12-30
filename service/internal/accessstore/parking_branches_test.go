package accessstore

import (
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestParkingBranchPartition(t *testing.T) {
	f := planner.SourceSpan{WayID: 7, A: 1, B: 2, To: 1, GateB: true}
	drive, in, out, rev := f, f, f, f
	drive.To, in.To, out.From, out.To = .25, .1875, .1875, .25
	rev.From, rev.To = 1, .25
	branches := []planner.SourceSpan{rev, f, rev}
	traces := [][]planner.SourceSpan{{drive}, {in}, {out}}
	source := warnedSource{graph: traceFixture(), gates: map[int64]bool{1: false, 2: true}}
	p, err := partitionParkingBranches(t.Context(), traces, branches, source, func(i int, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
		if i != 0 || !slices.Equal(spans, []planner.SourceSpan{f}) {
			t.Fatalf("stop %d ranges %v", i, spans)
		}
		return []ParkingFootprint{{"r", 41, []ParkingPart{{0, .125, .375}, {0, .625, .875}}}, {"w", 41, []ParkingPart{{0, 0, 1}}}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	branches[0].GateB = false
	both := []ParkingOutline{{"r", 41}, {"w", 41}}
	if len(p.drives) != 3 || len(p.stops) != 1 || !slices.Equal(slices.Collect(p.AtStop(0)), both) {
		t.Fatal("branch moved a stop")
	}
	cuts := []float64{0, .125, .1875, .25, .375, .5, .625, .875, 1}
	check := func(a ParkingAtom, j int, reverse bool) {
		t.Helper()
		want := f
		want.From, want.To = cuts[j], cuts[j+1]
		rank := j
		if reverse {
			want.From, want.To = want.To, want.From
			rank = 7 - j
		}
		ids := both[1:]
		if j == 1 || j == 2 || j == 3 || j == 6 {
			ids = both
		}
		if a.SourceSpan != want || a.Lo != rank || a.Last != 8 || !slices.Equal(slices.Collect(a.Within()), ids) {
			t.Fatalf("interval %d reverse %v: %+v", j, reverse, a)
		}
	}
	for _, atoms := range [][]ParkingAtom{collectDrive(t, p, 0), slices.Concat(collectDrive(t, p, 1), collectDrive(t, p, 2))} {
		if len(atoms) != 3 {
			t.Fatalf("drive changed %v", atoms)
		}
		for j, a := range atoms {
			check(a, j, false)
		}
	}
	for i, n := range []int{5, 8, 5} {
		count := 0
		for a, e := range p.Branch(t.Context(), i) {
			if e != nil {
				t.Fatal(e)
			}
			if i == 1 {
				check(a, count, false)
			} else {
				check(a, 7-count, true)
			}
			count++
		}
		if count != n {
			t.Fatalf("branch %d got %d atoms", i, count)
		}
	}
}

func TestParkingBranchWithheld(t *testing.T) {
	b := planner.SourceSpan{WayID: 7, A: 1, B: 2, From: 1, To: .25, GateB: true}
	for name, change := range map[string]func(*areaGraph, *planner.SourceSpan){
		"missing part":    func(g *areaGraph, _ *planner.SourceSpan) { g.ways[7] = g.ways[7][:1] },
		"unknown":         func(g *areaGraph, _ *planner.SourceSpan) { g.unknown = map[int64]bool{2: true} },
		"wrong gate":      func(_ *areaGraph, s *planner.SourceSpan) { s.GateB = false },
		"wrong node":      func(_ *areaGraph, s *planner.SourceSpan) { s.B++ },
		"missing segment": func(_ *areaGraph, s *planner.SourceSpan) { s.Segment = 2 },
		"empty":           func(_ *areaGraph, s *planner.SourceSpan) { s.From = s.To },
	} {
		t.Run(name, func(t *testing.T) {
			g, s := traceFixture(), b
			change(&g, &s)
			if roads, err := parkingBranchRoads(g, map[int64]bool{1: false, 2: true}, []planner.SourceSpan{b, s}); roads != nil || !errors.Is(err, ErrUnchecked) {
				t.Fatalf("partial evidence: %v %v", roads, err)
			}
		})
	}
	if _, err := parkingBranchRoads(traceFixture(), map[int64]bool{2: true}, []planner.SourceSpan{b}); !errors.Is(err, ErrUnchecked) {
		t.Fatal("missing gate evidence accepted")
	}
	load := planner.AccessLoad{ID: 1, SHA256: "current"}
	for _, batch := range []ParkingBranches{
		{Load: load},
		{Load: planner.AccessLoad{ID: 2, SHA256: "current"}, Spans: []planner.SourceSpan{b}},
		{Load: planner.AccessLoad{ID: 1, SHA256: "old"}, Spans: []planner.SourceSpan{b}},
	} {
		if batch.validFor(load) {
			t.Fatal("accepted stale or empty branches")
		}
	}
}

func TestParkingBranchSeparateWay(t *testing.T) {
	drive := planner.SourceSpan{WayID: 8, A: 4, B: 5, To: 1}
	in, out := drive, drive
	in.To, out.From = .25, .25
	traces := [][]planner.SourceSpan{{drive}, {in}, {out}}
	left := planner.SourceSpan{WayID: 7, A: 1, B: 2, To: .25, GateB: true}
	right := left
	right.From, right.To = 1, .75
	branches := []planner.SourceSpan{right, left}
	source := warnedSource{graph: traceFixture(), gates: map[int64]bool{1: false, 2: true}}
	lookup := func(i int, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
		canonical := right
		canonical.From, canonical.To = .75, 1
		if i != 0 || !slices.Equal(spans, []planner.SourceSpan{left, canonical, drive}) {
			t.Fatalf("filled gap or changed stop: %d %v", i, spans)
		}
		return []ParkingFootprint{{"w", 41, []ParkingPart{{1, .75, 1}}}}, nil
	}
	p, err := partitionParkingBranches(t.Context(), traces, branches, source, lookup)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range branches {
		n := 0
		for a, e := range p.Branch(t.Context(), i) {
			if e != nil || a.SourceSpan != want || len(slices.Collect(a.Within())) != 1-i {
				t.Fatalf("branch %d: %+v %v", i, a, e)
			}
			n++
		}
		if n != 1 {
			t.Fatalf("branch %d: %d atoms", i, n)
		}
	}
	// The last independent occurrence cannot repair a mismatched drive end.
	traces[2][0].To = .75
	if _, err := partitionParkingBranches(t.Context(), traces, branches, source, nil); !errors.Is(err, ErrUnchecked) {
		t.Fatalf("accepted mismatched drive: %v", err)
	}
}
