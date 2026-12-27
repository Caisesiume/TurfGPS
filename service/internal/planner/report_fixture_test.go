package planner

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func testZoneAgeBounds() Option {
	return ZoneAgeBounds(time.Minute, time.Hour)
}

// ReportFixture exposes synthetic evidence to the external HTTP integration
// test only. Each call to open gets its own mutable corridor query state.
func ReportFixture(t *testing.T, stale bool) (Request, func() *Planner, EvaluatePromoted, AttributeRanking) {
	t.Helper()
	return reportAtServiceWay(t, stale, 0)
}

func reportAtServiceWay(t *testing.T, stale bool, wayID int64) (Request, func() *Planner, EvaluatePromoted, AttributeRanking) {
	t.Helper()
	return reportWithGround(t, stale, wayID, false, false)
}

func DirectReportFixture(t *testing.T, missingNode bool) (Request, func() *Planner, EvaluatePromoted, AttributeRanking) {
	t.Helper()
	return reportWithGround(t, false, 0, true, missingNode)
}

func reportWithGround(t *testing.T, stale bool, wayID int64, direct, missingNode bool) (Request, func() *Planner, EvaluatePromoted, AttributeRanking) {
	t.Helper()
	b, checks := chainFixture(t, 3)
	if direct {
		b.road.Zones = b.road.Zones[:1]
		near := northBy(b.road.direct.metres / 2)(shops)
		b.road.Zones[0].Latitude, b.road.Zones[0].Longitude = near.Latitude, near.Longitude
	}
	b.road.Zones[0].TypeID = new(int16(23))
	p, req := presentationFixture(t, nil, b.road.Zones, nil)
	setTestCap(t, p, len(b.road.Zones))
	p.direct, p.stopping = testDirectTolerance(t), testRoadPolicy(t)
	_, max := roadFixture(t)
	p.markings = roadSample{p.markings, func(_ context.Context, _ AccessLoad, id int64) (osmpbf.Way, error) {
		return osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": max}}, nil
	}}
	if err := WithCeilingMultiplier(testMultiplier(t, MaxCeilingMultiplier))(p); err != nil {
		t.Fatal(err)
	}
	if err := testZoneAgeBounds()(p); err != nil {
		t.Fatal(err)
	}
	var snapshot ZoneCopy = copyHeld
	if !stale {
		snapshot = currentSample{}
	}
	open := func() *Planner {
		instance := *p
		instance.zones = &promotionCopy{ZoneCopy: snapshot, sets: [][]corridor.Zone{nil, nil, b.road.Zones}}
		return &instance
	}
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	// Preserve the synthetic exit and entry components of testTimings.
	car := takeoverTime(nil, false)
	timings, err := ProposedStopTimings(string(spec), p.stopping, car, car, "synthetic sample car actions")
	if err != nil {
		t.Fatal(err)
	}
	checks.road = nil
	if wayID == 0 {
		checks = checks.WithRouteServiceStops(func(ctx context.Context, s GroundSite) (GroundEvidence, error) {
			e, err := sampleGround(ctx, s)
			if missingNode {
				delete(e.Geometry.Nodes, 2)
			}
			return e, err
		})
	} else {
		// Explicit evidence on a joining way for the transfer regression.
		checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
			at := shops
			return StopFeature{Kind: MappedServiceRoad, OSMType: "w", OSMID: wayID, Restriction: NoRestrictionRecorded}, &at, nil
		}
	}
	checks.Manoeuvre = func(context.Context, StoppingPosition) (Manoeuvre, error) { return Roadside, nil }
	evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		return verifiedLink(a, z), nil
	}, timings, nil, false)
	return req, open, evaluate, fixtureRanking(t, []int16{23, 22, 21, 16, 15, 14, 13, 9, 8, 6, 3})
}

type currentSample struct{}

func (currentSample) Snapshot(context.Context) (ZoneSnapshot, error) {
	now := time.Now()
	return ZoneSnapshot{Held: true, ObservedAt: now, FeedSuccess: &now, FullSyncSuccess: &now}, nil
}
