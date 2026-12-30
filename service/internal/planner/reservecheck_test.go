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
// reviewed coordinate after a checked out-and-back on the same road.
func reserveCheckOffer(t *testing.T) (PresentedAlternative, *changedPublication) {
	t.Helper()
	return reserveWithChecks(t, nil)
}

func reserveWithChecks(t *testing.T, configure func(*reviewIndex, *AccessChecks)) (PresentedAlternative, *changedPublication) {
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
	terrain := func(_ context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
		low, high := 0., 1.
		return WalkTerrain{Site: s, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: true,
			Samples: []WalkSample{{spans[0], &GroundGrade{s.Load, spans[0], "survey", &high, &low}, "paved"}}}, nil
	}
	checks := fixtureChecks(t, nil).WithRouteServiceStops(sampleGround)
	checks.Excluded = func(_ context.Context, z corridor.Zone, _ StoppingPosition) (bool, error) {
		return z.ID != c.zone.ID, nil
	}
	checks = checks.WithWalkTerrain(terrain).WithCoordinateScreen("copy", func(s GroundSite) CoordinateMeasurement {
		return measuredCoordinate(s, endDistance(s.Stop.At, s.Target)-b.road.direct.metres)
	}, reviewedCoordinate)
	checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
		t.Fatal("priced reserve")
		return Stop{}, nil
	}
	if configure != nil {
		configure(a.review, &checks)
	}
	candidates, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range candidates {
		if d.candidate.reserveTraversalOK() {
			a.review.candidates[d.candidate.zone.ID] = d
		}
	}
	if a.review.candidates[c.zone.ID].candidate.reserveTraversalOK() {
		return a, source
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

func TestReserveCoordinateRevalidation(t *testing.T) {
	for _, change := range []string{"withdrawn", "review source", "measurement", "missing measurement", "walk clearance", "walk surface", "stop excluded", "visit"} {
		t.Run(change, func(t *testing.T) {
			stale := false
			a, _ := reserveWithChecks(t, func(_ *reviewIndex, checks *AccessChecks) {
				screen := checks.coordinateScreen
				checks.coordinateScreen.measure = func(site GroundSite) CoordinateMeasurement {
					m := screen.measure(site)
					if stale && change == "measurement" {
						m.Metres++
					}
					if stale && change == "missing measurement" {
						return CoordinateMeasurement{}
					}
					return m
				}
				checks.coordinateScreen.review = func(s CoordinateScreen) CoordinateReview {
					r := screen.review(s)
					if stale && change == "withdrawn" {
						return CoordinateReview{}
					}
					if stale && change == "review source" {
						r.Source += "-new"
					}
					return r
				}
				terrain := checks.walkTerrain
				checks.walkTerrain = func(ctx context.Context, site GroundSite, spans []WalkSpan) (WalkTerrain, error) {
					w, err := terrain(ctx, site, spans)
					if stale && change == "walk clearance" {
						w.AreasClear = false
					}
					if stale && change == "walk surface" {
						w.Samples[0].Surface = "stone"
					}
					return w, err
				}
				excluded := checks.Excluded
				checks.Excluded = func(ctx context.Context, z corridor.Zone, pos StoppingPosition) (bool, error) {
					if stale && change == "stop excluded" {
						return true, nil
					}
					return excluded(ctx, z, pos)
				}
			})
			z, id := exhaustPriced(t, NewZoneReviewWithBound(a, reserveCheckBound(t, 42*time.Second)))
			next, _ := rejectZone(t, z, id)
			if got, err := next.RecheckReserve(t.Context()); got != 6 || err != nil {
				t.Fatalf("control: %d %v", got, err)
			}
			accepted, _, err := next.AcceptReserve(t.Context(), 6)
			if err != nil {
				t.Fatal(err)
			}
			removed, _, err := accepted.Reject(t.Context(), 6)
			if err != nil {
				t.Fatal(err)
			}
			stale = true
			if change == "visit" {
				d := z.index.candidates[6]
				d.candidate.routeIndex++
				d.candidate.traversal.visit++
				z.index.candidates[6] = d
			}
			if _, _, err := next.AcceptReserve(t.Context(), 6); !errors.Is(err, ErrReviewStale) {
				t.Errorf("accepted stale proposal: %v", err)
			}
			if _, _, err := accepted.Reject(t.Context(), 1); !errors.Is(err, ErrReviewStale) {
				t.Errorf("retained stale reserve: %v", err)
			}
			if _, _, err := removed.Undo(t.Context()); !errors.Is(err, ErrReviewStale) {
				t.Errorf("restored stale reserve: %v", err)
			}
			if got, err := next.RecheckReserve(t.Context()); got != 0 || err != nil {
				t.Errorf("recheck: %d %v", got, err)
			}
			retry, _ := rejectZone(t, z, id)
			if retry.reserve != 0 {
				t.Errorf("reject: %d", retry.reserve)
			}
		})
	}
}

func TestReserveCoordinateDirectGround(t *testing.T) {
	b, checks := directSiteFixture(t)
	clear := true
	checks = checks.WithRouteServiceStops(func(ctx context.Context, site GroundSite) (GroundEvidence, error) {
		g, err := sampleGround(ctx, site)
		g.CompleteProfile = clear
		return g, err
	}).WithCoordinateScreen("copy", func(site GroundSite) CoordinateMeasurement {
		return measuredCoordinate(site, b.road.direct.metres)
	}, reviewedCoordinate)
	d := reviewCandidate(t, b, checks)
	r := reviewIndex{reviewPool: reviewPool{base: b}}
	if got, err := r.reserveAccess(t.Context(), d); got != OfferEligible || err != nil {
		t.Fatalf("control: %v %v", got, err)
	}
	clear = false
	if got, err := r.reserveAccess(t.Context(), d); got != OfferWithheld || err != nil {
		t.Fatalf("lost ground: %v %v", got, err)
	}
}

func TestReserveCoordinateCapturedTarget(t *testing.T) {
	a, _ := reserveCheckOffer(t)
	z, id := exhaustPriced(t, NewZoneReviewWithBound(a, reserveCheckBound(t, 42*time.Second)))
	next, _ := rejectZone(t, z, id)
	// The held zone and feed still agree with each other, but no longer
	// describe the visit for which the reserve was classified.
	store := z.index.base.planner.zones.(*promotionCopy)
	target := z.index.terms.zones[6]
	target.Point.Latitude += .001
	z.index.terms.zones[6] = target
	for _, set := range store.sets {
		for i, zone := range set {
			if zone.ID == 6 {
				set[i].Latitude = target.Point.Latitude
			}
		}
	}
	if current, err := store.ReviewTargetsCurrent(t.Context(), []MapZone{target}); !current || err != nil {
		t.Fatalf("feed control: %v %v", current, err)
	}
	if got, err := next.RecheckReserve(t.Context()); got != 0 || !errors.Is(err, ErrReviewStale) {
		t.Fatalf("changed target: %d %v", got, err)
	}
}
