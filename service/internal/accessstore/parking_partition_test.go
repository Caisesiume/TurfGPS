package accessstore

import (
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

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
