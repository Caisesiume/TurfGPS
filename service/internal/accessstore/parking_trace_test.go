package accessstore

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestParkingTraceProjection(t *testing.T) {
	in, out := traceEdge(.125, .25), traceEdge(.25, .375)
	in.Shape[1].Latitude = config.NodeDisplacementDegrees / 2
	out.Shape[0] = in.Shape[1]
	traces, err := warnedTraces(traceFixture(), nil, [][]planner.Edge{{in}, {out}})
	if err != nil || traces[0][0].To != .25 || traces[1][0].From != .25 {
		t.Fatalf("projection premise: %v %v", traces, err)
	}
	src := traceFixture().ways[7][0]
	if pos := parkingPosition(src.start, src.end, traces[0][0].To); pos == in.Shape[1] || pos != (planner.Point{Longitude: .25}) {
		t.Fatalf("projected cut %+v", pos)
	}
	if !parkingGates([]planner.Marked{{Kind: "barrier", OSMID: 2}}, []planner.SourceSpan{{A: 2, GateA: true, To: .25}}) || parkingGates([]planner.Marked{{Kind: "barrier", OSMID: 2}}, traces[0]) {
		t.Fatal("gate agreement lost")
	}
}

func TestParkingPartitionRepeatedCuts(t *testing.T) {
	const n = 4096
	f := planner.SourceSpan{WayID: 7, A: 1, B: 2, To: 1}
	r := f
	r.From, r.To = 1, 0
	// Over 33 million implied atoms. Keep only the input occurrences and
	// one shared cut list, and allow cancellation during expansion.
	traces := make([][]planner.SourceSpan, n+1)
	for i := range n {
		traces[0] = append(traces[0], f, r)
		p := f
		p.From, p.To = float64(i)/n, float64(i+1)/n
		traces[i+1] = []planner.SourceSpan{p}
	}
	// Finish at the proposal's destination after all n round trips.
	traces[0] = append(traces[0], f)
	lookup := func(i int, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
		if len(spans) != 1 || spans[0] != f {
			t.Fatal("repeated query ranges")
		}
		return nil, nil
	}
	p, err := partitionParking(t.Context(), traces, lookup)
	if err != nil || len(p.drives[0]) != 2*n+1 || len(p.segments) != 1 {
		t.Fatalf("compressed partition: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	var walkErr error
	for a, e := range p.Drive(ctx, 0) {
		if e != nil {
			walkErr = e
			break
		}
		if a.Last != n || count > 0 {
			t.Fatal("unexpected expansion")
		}
		count++
		cancel()
	}
	if count != 1 || !errors.Is(walkErr, context.Canceled) {
		t.Fatalf("walk: %d %v", count, walkErr)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	_, err = partitionParking(ctx, traces, func(i int, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
		stop()
		return nil, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("build: %v", err)
	}
}

func TestParkingTraceCancelledBeforeRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var store Store
	if _, err := store.ParkingTrace(ctx, planner.AccessLoad{}, planner.Leg{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before validation, got %v", err)
	}
}
