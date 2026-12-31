package planner

import (
	"errors"
	"testing"
	"time"
)

// FR-136. The reserve shares a destination, but only the destination is
// user-entered. Remove the priced stop there so it cannot veto the edit
// on the reserve's behalf.
func TestWarnedReserveAcceptanceKeepsSystemAuthority(t *testing.T) {
	a, source := reserveCheckOffer(t)
	ctx := t.Context()
	z, last := exhaustPriced(t, NewZoneReviewWithBound(a, reserveCheckBound(t, 42*time.Second)))
	without, _ := rejectZone(t, z, 5)
	pending, _ := rejectZone(t, without, last)
	proposal, err := pending.ReserveProposal(ctx)
	if err != nil || proposal == nil || proposal.Zone.ID != 6 || proposal.Zone.Stop != shops {
		t.Fatalf("destination reserve: %v, %v", proposal, err)
	}
	accepted, report, err := pending.AcceptReserve(ctx, 6)
	if err != nil || len(report.Stops) != 2 || report.Stops[1].Zone != 6 || report.Stops[1].At != shops ||
		!report.Journey.sameVisits(a.Journey) || !report.Base.sameVisits(a.Base) {
		t.Fatalf("clear acceptance changed required visits or lost reserve: %v", err)
	}
	removed, _ := rejectZone(t, accepted, 6)
	if _, _, err := removed.Undo(ctx); err != nil {
		t.Fatal(err)
	}

	// Simulate fresh crossing evidence on the final approach only. No
	// warned leg reaches the stop. The original departure remains clear.
	gate := &tableFake{barriers: map[int64][]int64{2: {8}}}
	source.AccessMarkings = gate
	if _, _, err := without.Reject(ctx, last); err != nil {
		t.Fatalf("priced visits alone: %v", err)
	}
	if next, got, err := pending.AcceptReserve(ctx, 6); !errors.Is(err, ErrReviewStale) || next != nil || len(got.Stops) != 0 || len(got.Journey.Legs) != 0 {
		t.Errorf("accepted reserve across gate: %v", err)
	}
	if _, _, err := accepted.Reject(ctx, 1); !errors.Is(err, ErrReviewStale) {
		t.Errorf("retained reserve across gate: %v", err)
	}
	if _, _, err := removed.Undo(ctx); !errors.Is(err, ErrReviewStale) {
		t.Errorf("restored reserve across gate: %v", err)
	}

	// Only explicit placement can request a warned connection here.
	p := plannerOn(t, &network{table: gate, connections: [][]int64{{1, 2, 3}}}, gate, AvoidUpTo(3))
	placed, err := p.Plan(ctx, Request{Origin: home, Destination: northBy(50)(shops), PlacedStops: []PlacedStop{placement(0, proposal.Zone.Stop)}})
	if err != nil || len(placed.Legs) != 2 || !placed.Legs[0].Warned || !placed.LocationEnd(1).UserStop || placed.LocationEnd(1).At != shops {
		t.Fatalf("explicit placement lost warned arrival: %v", err)
	}
}
