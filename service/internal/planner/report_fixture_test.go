package planner

import (
	"context"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// ReportFixture exposes synthetic evidence to the external HTTP integration
// test only. Each call to open gets its own mutable corridor query state.
func ReportFixture(t *testing.T) (Request, func() *Planner, EvaluatePromoted, ZoneValue) {
	t.Helper()
	b, checks := chainFixture(t, 3)
	p, req := presentationFixture(t, nil, b.road.Zones, nil)
	setTestCap(t, p, len(b.road.Zones))
	p.direct, p.stopping = testDirectTolerance(t), testRoadPolicy(t)
	if err := WithCeilingMultiplier(testMultiplier(t, MaxCeilingMultiplier))(p); err != nil {
		t.Fatal(err)
	}
	open := func() *Planner {
		instance := *p
		instance.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{nil, nil, b.road.Zones}}
		return &instance
	}
	evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		return verifiedLink(a, z), nil
	}, testTimings, nil, false)
	return req, open, evaluate, func(id int32) (float64, error) { return float64(id), nil }
}
