package accessstore

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func partitionParking(ctx context.Context, traces [][]planner.SourceSpan, lookup func(int, []planner.SourceSpan) ([]ParkingFootprint, error)) (ParkingPartition, error) {
	return partitionParkingBranches(ctx, traces, nil, warnedSource{}, lookup)
}

func TestParkingPartition(t *testing.T) {
	f := planner.SourceSpan{WayID: 7, A: 1, B: 2, To: 1, GateB: true}
	r, in, out := f, f, f
	r.From, r.To = 1, 0
	in.To, out.From = .25, .25
	traces := [][]planner.SourceSpan{{f, r, f}, {in}, {out, r, f}}
	// Same numeric ID, different outlines. The relation has a hole.
	rel := ParkingFootprint{"r", 41, nil}
	way := ParkingFootprint{"w", 41, nil}
	rel.Parts = []ParkingPart{{0, .125, .375}, {0, .625, .875}}
	way.Parts = []ParkingPart{{0, 0, 1}}
	got, err := partitionParking(t.Context(), traces, func(i int, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
		if !slices.Equal(spans, []planner.SourceSpan{f}) {
			t.Fatalf("expected one canonical query, got %v", spans)
		}
		return []ParkingFootprint{rel, way}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	traces[0][0].B = 99
	rel.Parts[0].To = 1
	base := collectDrive(t, got, 0)
	proposed := slices.Concat(collectDrive(t, got, 1), collectDrive(t, got, 2))
	if len(base) != 18 || len(proposed) != 18 || len(slices.Collect(got.AtStop(0))) != 2 {
		t.Fatalf("missing stop or repeat: %v", got)
	}
	cuts := []float64{0, .125, .25, .375, .625, .875, 1}
	for _, drive := range [][]ParkingAtom{base, proposed} {
		for i, a := range drive {
			j := i % 6
			want := f
			want.From, want.To = cuts[j], cuts[j+1]
			if i/6 == 1 {
				want.From, want.To = cuts[6-j], cuts[5-j]
			}
			membership := []ParkingOutline{{"w", 41}}
			if min(want.From, want.To) >= .125 && max(want.From, want.To) <= .875 && min(want.From, want.To) != .375 {
				membership = []ParkingOutline{{"r", 41}, {"w", 41}}
			}
			if a.SourceSpan != want || a.Lo != j || a.Last != 6 || !slices.Equal(slices.Collect(a.Within()), membership) {
				t.Fatalf("%d: %+v want %+v %v", i, a, want, membership)
			}
		}
	}
}

func TestParkingPartitionDisagreement(t *testing.T) {
	s := planner.SourceSpan{WayID: 7, A: 1, B: 2, To: 1, GateB: true}
	in, out := s, s
	in.To, out.From = .25, .25
	for _, change := range []func(*planner.SourceSpan){
		func(p *planner.SourceSpan) { p.GateB = false },
		func(p *planner.SourceSpan) { p.B = 3 },
		func(p *planner.SourceSpan) { p.From = .5 },
		func(p *planner.SourceSpan) { p.To = 0 },
	} {
		bad := out
		change(&bad)
		if _, err := partitionParking(t.Context(), [][]planner.SourceSpan{{s}, {in}, {bad}}, nil); !errors.Is(err, ErrUnchecked) {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestParkingPartitionOuterNodes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end int64
		want       error
	}{
		{"shared nodes on different arms", 1, 3, nil},
		{"disconnected start", 5, 3, ErrUnchecked},
		{"disconnected end", 1, 6, ErrUnchecked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Both routes have identical coordinates, even at disconnected nodes.
			g := traceFixture()
			g.ways[8] = slices.Clone(g.ways[7])
			for i := range g.ways[8] {
				p := &g.ways[8][i]
				p.way, p.a, p.b = 8, tc.start, 4
				if p.seg == 2 {
					p.a, p.b = 4, tc.end
				}
			}
			in, out := traceEdge(0, 1), traceEdge(1, 2)
			in.WayID, out.WayID = 8, 8
			traces, err := warnedTraces(g, nil, [][]planner.Edge{{traceEdge(0, 1, 2)}, {in}, {out}})
			if err != nil {
				t.Fatal(err)
			}
			checkParkingEndpoints(t, traces, tc.want)
		})
	}
}

func TestParkingPartitionOuterCuts(t *testing.T) {
	base := planner.SourceSpan{WayID: 7, A: 1, B: 2, From: .25, To: .75}
	// Depart and arrive in the opposite direction, turning at each node.
	in, middle, out := base, base, base
	in.To, middle.From, middle.To, out.From = 0, 0, 1, 1
	for _, tc := range []struct {
		name       string
		start, end float64
		want       error
	}{
		{"same cuts", .25, .75, nil},
		{"different start", math.Nextafter(.25, 1), .75, ErrUnchecked},
		{"different end", .25, math.Nextafter(.75, 1), ErrUnchecked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, last := in, out
			first.From, last.To = tc.start, tc.end
			checkParkingEndpoints(t, [][]planner.SourceSpan{{base}, {first, middle}, {last}}, tc.want)
		})
	}
	t.Run("same cut on another way", func(t *testing.T) {
		first := in
		first.WayID++
		checkParkingEndpoints(t, [][]planner.SourceSpan{{base}, {first, middle}, {out}}, ErrUnchecked)
	})
	t.Run("same cut on another segment", func(t *testing.T) {
		last := out
		last.Segment += 2
		checkParkingEndpoints(t, [][]planner.SourceSpan{{base}, {in, middle}, {last}}, ErrUnchecked)
	})
	t.Run("reversal at interior seam", func(t *testing.T) {
		first, reverse := base, base
		first.To, reverse.From, reverse.To = .5, .5, 0
		checkParkingEndpoints(t, [][]planner.SourceSpan{{base}, {first}, {reverse, middle, out}}, ErrUnchecked)
	})
}

func checkParkingEndpoints(t *testing.T, traces [][]planner.SourceSpan, want error) {
	t.Helper()
	_, err := partitionParking(t.Context(), traces, func(int, []planner.SourceSpan) ([]ParkingFootprint, error) {
		if want != nil {
			t.Error("queried footprints for mismatched endpoints")
		}
		return nil, nil
	})
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func collectDrive(t *testing.T, p ParkingPartition, i int) []ParkingAtom {
	t.Helper()
	var result []ParkingAtom
	for a, err := range p.Drive(t.Context(), i) {
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, a)
	}
	return result
}
