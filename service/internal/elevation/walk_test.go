package elevation

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestObserveWalkRequiresAnIdentifiedPath(t *testing.T) {
	t.Parallel()
	// A malformed path must fail before attempting I/O.
	r := &Reader{pool: new(pgxpool.Pool)}
	a := planner.Point{Latitude: 57}
	b := planner.Point{Latitude: 58}
	c := planner.Point{Latitude: 59}
	site := planner.GroundSite{Load: planner.AccessLoad{ID: 1, SHA256: "checked"}, ZoneID: 1, Stop: planner.StoppingPosition{At: a, DrivingWayID: 7}, Target: c}
	ab := planner.WalkSpan{WayID: 1, From: a, To: b}
	bc := planner.WalkSpan{WayID: 1, From: b, To: c}
	for _, spans := range [][]planner.WalkSpan{nil, {ab}, {bc}, {ab, {From: b, To: c}}, {ab, {WayID: 1, From: a, To: c}}, {ab, {WayID: 1, From: b, To: b}, bc}} {
		if got, err := r.ObserveWalk(t.Context(), site, spans); err == nil || got.Spans != nil {
			t.Fatal(got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := r.ObserveWalk(ctx, site, []planner.WalkSpan{ab, bc}); !errors.Is(err, context.Canceled) || got.Spans != nil {
		t.Fatal(got, err)
	}
	if (ObservedSpan{}).SameCell() {
		t.Fatal("missing cells treated as identical")
	}
}
