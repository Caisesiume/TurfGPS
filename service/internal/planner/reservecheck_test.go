package planner

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func reserveCheckBound(t *testing.T, d time.Duration) ReserveBound {
	t.Helper()
	b, err := NewReserveBound(d, "test fixture")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCheckReserveNeedsTraversal(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	z := startZoneReview(t, a)
	if got, err := a.CheckReviewAccess(t.Context(), 2, 6, ReviewReserve); got != OfferEligible || err != nil {
		t.Fatalf("access prerequisite: %v, %v", got, err)
	}
	if got, err := z.CheckReserve(t.Context(), 2, 6, reserveCheckBound(t, 42*time.Second)); got != OfferWithheld || err != nil {
		t.Fatalf("incomplete profile: %v, %v", got, err)
	}
}

// Reclassify only the fixture's incomplete walk with an independently
// uncertain result after a checked out-and-back on the same road.
func reserveCheckOffer(t *testing.T) (PresentedAlternative, *changedPublication) {
	t.Helper()
	a, source := zoneReviewOffer(t)
	b := a.review.base
	c := a.review.candidates[6].candidate
	way := c.reviewPosition.DrivingWayID
	b.planner.routing = walkEngine{b.planner.routing, func(from, to Point) (PedestrianPath, error) {
		return PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: []Edge{{WayID: way, Shape: []Point{from, to}}}}, nil
	}}
	store := reserveWalkStore{stoppingWays: source}
	store.AccessMarkings = source
	store.footSource = func(_ context.Context, l AccessLoad, _ []int64) (PedestrianWayBatch, error) {
		return PedestrianWayBatch{Load: l, Ways: map[int64]osmpbf.Way{way: {ID: way, Tags: map[string]string{"highway": "service"}}}}, nil
	}
	store.distances = func(AccessLoad, []WalkSpan) ([]float64, error) { return []float64{20}, nil }
	b.planner.markings = store
	b.road.maximumWalk = terrainLimits(t, 30, 10, .2)
	route := b.routedWalk(func(_ context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
		low, high := 0., 1.
		return WalkTerrain{Site: s, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: true,
			Samples: []WalkSample{{spans[0], &GroundGrade{s.Load, spans[0], "survey", &high, &low}, "paved"}}}, nil
	}, nil)
	checks := fixtureChecks(t, nil).WithRouteServiceStops(sampleGround)
	checks.Excluded = func(_ context.Context, z corridor.Zone, _ StoppingPosition) (bool, error) {
		return z.ID != c.zone.ID, nil
	}
	checks.Walk = func(ctx context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
		paths, err := route(ctx, z, pos)
		for i := range paths {
			paths[i].Class = AccessUncertain
		}
		return paths, err
	}
	checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
		t.Fatal("priced reserve")
		return Stop{}, nil
	}
	candidates, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range candidates {
		if d.candidate.zone.ID == c.zone.ID && d.candidate.reserveTraversalOK() {
			a.review.candidates[c.zone.ID] = d
			return a, source
		}
	}
	t.Fatal("missing traversal proof")
	return PresentedAlternative{}, nil
}

func TestCheckReserveRevision(t *testing.T) {
	a, _ := reserveCheckOffer(t)
	original := startZoneReview(t, a)
	next, replacement := rejectZone(t, original, 2)
	if replacement == 0 {
		t.Fatal("missing replacement")
	}
	// The retained visits take 95 seconds when removing the replacement,
	// but 100 seconds when removing the first stop instead.
	fit := reserveCheckBound(t, 42*time.Second)
	over := reserveCheckBound(t, 42*time.Second+1)
	for _, tc := range []struct {
		from, to int32
		bound    ReserveBound
		want     StopOffer
		err      error
	}{
		{replacement, 6, fit, OfferEligible, nil},
		{replacement, 6, over, OfferWithheld, nil},
		{1, 6, fit, OfferWithheld, nil},
		{replacement, 6, ReserveBound{}, OfferWithheld, nil},
		{2, 6, fit, OfferWithheld, ErrReviewChange},
		{replacement, 1, fit, OfferWithheld, nil},
		{replacement, 7 - replacement, fit, OfferWithheld, nil},
		{replacement, 99, fit, OfferWithheld, nil},
	} {
		got, err := next.CheckReserve(t.Context(), tc.from, tc.to, tc.bound)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%d -> %d with %v: got %v, %v, want %v, %v", tc.from, tc.to, tc.bound, got, err, tc.want, tc.err)
		}
	}
	checkZoneReport(t, next, 130*time.Second, 1, replacement, 5)
	checkZoneReport(t, original, 125*time.Second, 1, 2, 5)
	// An excluded ID must stay out even if its evidence otherwise passes.
	next.selected.excluded[6] = true
	if got, err := next.CheckReserve(t.Context(), replacement, 6, fit); got != OfferWithheld || err != nil {
		t.Fatalf("excluded reserve: %v, %v", got, err)
	}
}

func TestCheckReserveFreshAccess(t *testing.T) {
	a, source := reserveCheckOffer(t)
	z := startZoneReview(t, a)
	b := reserveCheckBound(t, 42*time.Second)
	check := func(ctx context.Context, want StopOffer, wantErr error) {
		t.Helper()
		got, err := z.CheckReserve(ctx, 2, 6, b)
		if got != want || !errors.Is(err, wantErr) {
			t.Fatalf("got %v, %v, want %v, %v", got, err, want, wantErr)
		}
	}
	check(t.Context(), OfferEligible, nil)
	road := z.index.base.road
	resolve := road.resolve
	for _, id := range []int32{1, 2} {
		blocked := z.index.candidates[id].candidate.reviewPosition
		road.resolve = func(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
			if pos == blocked {
				return nil, nil
			}
			return resolve(ctx, pos)
		}
		check(t.Context(), OfferWithheld, ErrReviewStale)
	}
	// Zone 5 and the reserve share a position. Lose it only when checking
	// the proposal, after all current visits have passed.
	at := z.index.candidates[6].candidate.reviewPosition
	for _, failure := range []string{"missing", "cancel", "reload"} {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		road.resolve = func(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
			if pos == at {
				calls++
				if calls == 2 {
					switch failure {
					case "missing":
						return nil, nil
					case "cancel":
						cancel()
					case "reload":
						source.current.ID++
					}
				}
			}
			return resolve(ctx, pos)
		}
		want := map[string]error{"cancel": context.Canceled, "reload": ErrReviewStale}
		check(ctx, OfferWithheld, want[failure])
		cancel()
		if calls != 2 {
			t.Fatalf("%s: checked shared position %d times", failure, calls)
		}
	}
}

func TestCheckReserveStaleTraversal(t *testing.T) {
	a, _ := reserveCheckOffer(t)
	z := startZoneReview(t, a)
	b := reserveCheckBound(t, 42*time.Second)
	load := z.index.base.load
	for _, other := range []AccessLoad{
		{ID: load.ID + 1, SHA256: load.SHA256},
		{ID: load.ID, SHA256: strings.Repeat("a", 64)},
	} {
		c := z.index.candidates[6].candidate
		c.traversal.site.Load = other
		if !c.reserveTraversalOK() {
			t.Fatal("expected internally valid proof from another load")
		}
		if got, err := z.CheckReserve(t.Context(), 2, 6, b); got != OfferWithheld || !errors.Is(err, ErrReviewStale) {
			t.Errorf("wrong publication %+v: %v, %v", other, got, err)
		}
	}
}
