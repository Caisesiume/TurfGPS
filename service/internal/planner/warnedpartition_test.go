package planner

import (
	"math"
	"slices"
	"testing"
)

func TestSameWarnedDrive(t *testing.T) {
	load := AccessLoad{ID: 1, SHA256: "sealed"}
	a := SourceSpan{WayID: 9, A: 1, B: 2, To: 1, GateB: true}
	b := SourceSpan{WayID: 9, Segment: 1, A: 2, B: 3, To: 1, GateA: true}
	back := b
	back.From, back.To = 1, 0
	left, right := a, a
	left.To, right.From = .25, .25
	check := func(name string, want bool, traces ...[]SourceSpan) {
		t.Helper()
		if got := sameWarnedDrive(load, traces); got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	base := []SourceSpan{a, b}
	check("gate split", true, base, base[:1], base[1:])
	check("different cuts", true, []SourceSpan{left, right, b}, base[:1], base[1:])
	check("missing departure", false, base, base)
	check("empty leg", false, base, base[:1], nil, base[1:])
	check("omitted suffix", false, base, []SourceSpan{left}, []SourceSpan{right})
	check("reversed", false, base, base[:1], []SourceSpan{back})
	check("extra loop", false, base, base, []SourceSpan{back, b})
	c := SourceSpan{WayID: 10, A: 2, B: 4, GateA: true, To: 1}
	d := c
	d.From, d.To = 1, 0
	loops := []SourceSpan{a, b, back, c, d, b}
	check("second visit", true, loops, loops[:1], loops[1:3], loops[3:])
	check("same counts different turns", false, loops, []SourceSpan{a, c, d}, loops[1:3], loops[5:])
	check("disconnected even on baseline", false, []SourceSpan{a, back}, []SourceSpan{a}, []SourceSpan{back})
	x, y := back, back
	x.To, y.From = math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64
	check("exact reverse split", true, []SourceSpan{back}, []SourceSpan{x}, []SourceSpan{y})
	y.From *= 2
	check("reverse overlap", false, []SourceSpan{back}, []SourceSpan{x}, []SourceSpan{y})
	right.From = math.Nextafter(.25, 1)
	check("gap", false, []SourceSpan{a}, []SourceSpan{left}, []SourceSpan{right})
	for _, bad := range []SourceSpan{
		{WayID: 9, Segment: 1, A: 2, B: 3, To: 1},              // conflicting gate
		{WayID: 9, Segment: 0, A: 2, B: 3, GateA: true, To: 1}, // conflicting occurrence
		{WayID: 9, Segment: 1, A: 4, B: 3, To: 1},
	} {
		check("inconsistent evidence", false, []SourceSpan{a, bad}, []SourceSpan{a}, []SourceSpan{bad})
	}
	for _, mutate := range []func(*SourceSpan){
		func(s *SourceSpan) { s.WayID = 0 }, func(s *SourceSpan) { s.A = -1 },
		func(s *SourceSpan) { s.B = s.A }, func(s *SourceSpan) { s.Segment = -1 },
		func(s *SourceSpan) { s.Segment = math.MaxInt32 }, func(s *SourceSpan) { s.From = math.NaN() },
		func(s *SourceSpan) { s.From = -.01 }, func(s *SourceSpan) { s.From = math.Inf(1) },
		func(s *SourceSpan) { s.From = s.To },
	} {
		bad := a
		mutate(&bad)
		check("invalid span", false, []SourceSpan{bad, b}, []SourceSpan{bad}, []SourceSpan{b})
	}
	if sameWarnedDrive(AccessLoad{}, [][]SourceSpan{base, base[:1], base[1:]}) || sameWarnedDrive(load, nil) {
		t.Fatal("missing publication or traces")
	}
}

func TestWarnedPartitionGates(t *testing.T) {
	a := SourceSpan{WayID: 1, A: 1, B: 2, To: 1, GateB: true}
	b := SourceSpan{WayID: 2, A: 2, B: 3, To: 1, GateA: true}
	back := b
	back.From, back.To = 1, 0
	legs := partitionWarnedDrive(AccessLoad{ID: 1, SHA256: "sealed"}, [][]SourceSpan{{a}, {b, back}, {b}}, map[float64]int{0: 0, 1: 1})
	if len(legs) != 3 || !slices.Equal(legs[0].gates, []int64{2}) || !slices.Equal(legs[1].gates, []int64{2}) || len(legs[2].gates) != 0 {
		t.Fatalf("gate visits: %+v", legs)
	}
}

func TestWarnedPartitionInvalidCuts(t *testing.T) {
	a := SourceSpan{WayID: 1, A: 1, B: 2, To: 1}
	for _, cuts := range []map[float64]int{{0: 0}, {0: -1, 1: 1}, {0: 0, 1: 2}, {0: 1, 1: 1}} {
		if partitionWarnedDrive(AccessLoad{ID: 1, SHA256: "sealed"}, [][]SourceSpan{{a}}, cuts) != nil {
			t.Errorf("accepted invalid cuts %v", cuts)
		}
	}
}
