package planner

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestSharedWalkRetainsIndependentEvidence(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	singles, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil {
		t.Fatal(err)
	}
	between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		return verifiedLink(a, z), nil
	}
	groups, err := b.groupWalks(t.Context(), checks, between, singles)
	if err != nil {
		t.Fatal(err)
	}
	// The chosen visit order need not match promotion order.
	slices.Reverse(singles)
	priced, err := priceGroups(t.Context(), singles, groups, takeoverTime(nil, false))
	if err != nil {
		t.Fatal(err)
	}
	if len(priced) != 1 || len(priced[0].individuals) != 2 {
		t.Fatal("cheaper shared visit lost independent candidates")
	}
	shared := priced[0].candidate.estimate.stop
	for i, id := range shared.ZoneIDs() {
		got := priced[0].individuals[i]
		idx := slices.IndexFunc(singles, func(d DetourCandidate) bool { return d.candidate.zone.ID == id })
		if idx < 0 || got.road != b.road || got.individuals != nil || !reflect.DeepEqual(got, singles[idx]) {
			t.Fatalf("changed independent evidence for zone %d", id)
		}
	}
	stops, err := b.admittedStops(priced[0].individuals)
	if err != nil || len(stops) != 2 {
		t.Fatalf("independent stops no longer admissible: %v", err)
	}
	if min(stops[0].Time, stops[1].Time) >= shared.Time || shared.Time >= stops[0].Time+stops[1].Time {
		t.Fatal("fixture must have a cheaper single and a saving from sharing")
	}
}
