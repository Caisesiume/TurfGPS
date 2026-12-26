package planner

import (
	"testing"
	"time"
)

// FR-039, SPECIFICATION.md § User time constraints. Equal-duration alternatives
// isolate the stated limit from road deviation and the absolute ceiling.
func TestPlannerKeepsStatedLimitAcrossDriveTimes(t *testing.T) {
	t.Parallel()
	req, policy, _ := offerFixture(t, MaxCeilingMultiplier)
	stated, err := time.ParseDuration(req.AdditionalTimeLimit.seconds + "s")
	if err != nil {
		t.Fatal(err)
	}
	above := stated
	above++ // next representable stop cost

	// Use the stated time itself for the short drive. On the existing long
	// roads even a small share of the drive could admit the extra tick.
	long := offerRoads().options(req.Origin, req.Destination)[0].Duration
	if long-above <= stated {
		t.Fatal("long drive no longer dwarfs the stated limit")
	}
	for _, drive := range []time.Duration{stated, long} {
		roads := offerRoads()
		options := roads.options
		roads.options = func(from, to Point) []Route {
			routes := options(from, to)
			for i := range routes {
				routes[i].Duration = drive
			}
			return routes
		}
		p := plannerOn(t, roads, &tableFake{}, policy)
		got, err := p.AssessAlternatives(t.Context(), req, captureOnRoad(stated, above))
		if err != nil {
			t.Fatal(err)
		}
		want := map[time.Duration]bool{stated: true, above: false}
		for _, a := range got {
			within, ok := want[a.Total]
			if !ok {
				t.Fatalf("drive %v: unexpected or repeated cost %v", drive, a.Total)
			}
			if a.Alternative.Base.DrivingTime() != drive || a.WithinLimit != within {
				t.Fatalf("drive %v (want %v), cost %v, stated %v: WithinLimit=%t, want %t",
					a.Alternative.Base.DrivingTime(), drive, a.Total, stated, a.WithinLimit, within)
			}
			delete(want, a.Total)
		}
		if len(want) != 0 {
			t.Fatalf("drive %v: missing assessments %v", drive, want)
		}
	}
}
