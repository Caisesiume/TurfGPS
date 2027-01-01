package planner

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func NewZoneReview(a PresentedAlternative) *ZoneReview {
	return NewZoneReviewWithBound(a, ReserveBound{})
}

// Two equal legs. Only two of the four early visits fit their share.
// The remaining visits are independent, priced alternatives to the second.
func zoneReviewOffer(t *testing.T) (PresentedAlternative, *changedPublication) {
	t.Helper()
	return zoneReviewWithPrices(t, 35*time.Second, 35*time.Second)
}

func zoneReviewWithPrices(t *testing.T, first, second time.Duration) (PresentedAlternative, *changedPublication) {
	t.Helper()
	mid := Point{Latitude: 57.05, Longitude: 11.05}
	early := []Point{home, {Latitude: 57.01, Longitude: 11.01}, {Latitude: 57.02, Longitude: 11.02}, {Latitude: 57.03, Longitude: 11.03}, mid}
	var zones []corridor.Zone
	for i, pt := range early[:4] {
		zones = append(zones, corridor.Zone{ID: int32(i + 1), Latitude: pt.Latitude, Longitude: pt.Longitude})
	}
	near := northBy(3 * testDirectTolerance(t).metres)(shops)
	late := []corridor.Zone{{ID: 5, Latitude: shops.Latitude, Longitude: shops.Longitude}, {ID: 6, Latitude: near.Latitude, Longitude: near.Longitude}}
	p, req := presentationFixture(t, zones, late)
	req.Intermediates = []Point{mid}
	p.routing = routeBatch{&network{}, func(from, to Point) []Route {
		edge := Edge{WayID: 1, Shape: early}
		if from == mid {
			edge = Edge{WayID: 2, Shape: []Point{mid, to}}
		}
		return []Route{{Edges: []Edge{edge}, Duration: time.Minute}}
	}}
	return presentForReview(t, p, req, []time.Duration{30 * time.Second, 30 * time.Second, first, second, 65 * time.Second})
}

func presentForReview(t *testing.T, p *Planner, req Request, prices []time.Duration) (PresentedAlternative, *changedPublication) {
	t.Helper()
	return presentWithChecks(t, p, req, prices, fixtureChecks(t, nil))
}

func presentWithChecks(t *testing.T, p *Planner, req Request, prices []time.Duration, checks AccessChecks) (PresentedAlternative, *changedPublication) {
	t.Helper()
	for _, set := range p.zones.(*promotionCopy).sets {
		for i := range set {
			set[i].Name = "Review zone"
		}
	}
	setTestCap(t, p, len(prices)+1)
	b, _ := discoveryFixture(t, 1)
	source := &changedPublication{b.planner.markings.(roadSample), b.load}
	p.markings, p.stopping, p.direct = source, b.road.stopping, b.road.direct
	checks = checks.WithRouteServiceStops(sampleGround)
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Terrain.CompleteProfile = false
		return v, nil
	})
	finished := false
	checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, _ AccessClass) (Stop, error) {
		if finished || int(z.ID) > len(prices) {
			t.Fatalf("unexpected pricing of %d", z.ID)
		}
		return Stop{Zone: z.ID, At: pos.At, Time: prices[z.ID-1]}, nil
	}
	var shown PresentedAlternative
	err := p.PresentRecommendations(t.Context(), req, nil, func(ctx context.Context, base DetourBase) ([]DetourCandidate, error) {
		if finished {
			t.Fatal("reclassified during review")
		}
		return base.ClassifyAccess(ctx, checks)
	}, func(id int32) (float64, error) {
		if finished || int(id) > len(prices) {
			t.Fatalf("unexpected scoring of %d", id)
		}
		return float64(len(prices) + 1 - int(id)), nil
	}, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, a := range offers {
			if len(a.Stops) > 0 {
				shown = a
			}
		}
		return nil
	}})
	finished = true
	if err != nil || len(shown.Stops) == 0 {
		t.Fatalf("presentation: %v, stops %d", err, len(shown.Stops))
	}
	return shown, source
}

func slowerReviewOffer(t *testing.T, price time.Duration) PresentedAlternative {
	t.Helper()
	zones := []corridor.Zone{{ID: 1, Latitude: home.Latitude, Longitude: home.Longitude}, {ID: 2, Latitude: shops.Latitude, Longitude: shops.Longitude}}
	p, req := presentationFixture(t, nil, nil, zones)
	a, _ := presentForReview(t, p, req, []time.Duration{16 * time.Second, price})
	return a
}
func startZoneReview(t *testing.T, a PresentedAlternative) *ZoneReview {
	t.Helper()
	r := NewZoneReview(a)
	if r == nil {
		t.Fatal("verified presentation refused")
	}
	return r
}

func checkZoneReport(t *testing.T, r *ZoneReview, total time.Duration, ids ...int32) PresentedAlternative {
	t.Helper()
	a, err := r.Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a.JourneyTotal != total || a.Stretch || len(a.Gain) != 0 || !a.Journey.same(a.Base) || len(a.Journey.placed) != 0 {
		t.Fatalf("unexpected route: total %v, stretch %v, gain %v, placements %v", a.JourneyTotal, a.Stretch, a.Gain, a.Journey.placed)
	}
	mapped, err := a.MapZones()
	if err != nil || len(mapped) != len(ids) || len(a.Stops) != len(ids) {
		t.Fatalf("want %v, got %v: %v", ids, a.Stops, err)
	}
	for i, id := range ids {
		s := a.Stops[i]
		if s.Zone != id || mapped[i].ID != id || mapped[i].Point != s.At || !s.Uncertainty.StoppingUnverified || !slices.Equal(s.AccessNotices, []string{"We’re unsure whether you can stop here."}) {
			t.Fatalf("visit %d: want %d with original warning, got %+v (%+v)", i, id, s, mapped[i])
		}
	}
	return a
}

func rejectZone(t *testing.T, r *ZoneReview, id int32) (*ZoneReview, int32) {
	t.Helper()
	next, _, err := r.Reject(t.Context(), id)
	if err != nil || next == nil || next == r {
		t.Fatalf("reject %d: %v", id, err)
	}
	removed, suggested, ok := next.Change()
	if removed != id || !ok {
		t.Fatalf("change: %d -> %d, undo %v", removed, suggested, ok)
	}
	return next, suggested
}

func checkNoZoneUndo(t *testing.T, r *ZoneReview) {
	t.Helper()
	if from, to, ok := r.Change(); from != 0 || to != 0 || ok {
		t.Fatalf("unexpected change %d -> %d, undo %v", from, to, ok)
	}
	if got, _, err := r.Undo(t.Context()); got != nil || !errors.Is(err, ErrReviewChange) {
		t.Fatalf("unexpected undo: %v, %v", got, err)
	}
}

func TestZoneReviewSequential(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	if offer, err := a.CheckReviewAccess(t.Context(), 2, 6, ReviewReserve); err != nil || offer != OfferEligible {
		t.Fatalf("missing unpriced reserve: %v, %v", offer, err)
	}
	initial := startZoneReview(t, a)
	checkNoZoneUndo(t, initial)
	before := checkZoneReport(t, initial, 125*time.Second, 1, 2, 5)
	first, x := rejectZone(t, initial, 2)
	if x != 3 && x != 4 {
		t.Fatalf("unexpected replacement %d", x)
	}
	after := checkZoneReport(t, first, 130*time.Second, 1, x, 5)
	for _, i := range []int{0, 2} {
		if !reflect.DeepEqual(before.Stops[i], after.Stops[i]) {
			t.Fatalf("changed retained stop %d", i)
		}
	}
	for _, id := range []int32{0, 2, 6, 99} {
		if got, _, err := first.Reject(t.Context(), id); got != nil || !errors.Is(err, ErrReviewChange) {
			t.Fatalf("invalid rejection %d: %v, %v", id, got, err)
		}
	}
	second, y := rejectZone(t, first, x)
	if y != 7-x {
		t.Fatalf("after rejecting 2 and %d, suggested %d", x, y)
	}
	checkZoneReport(t, second, 130*time.Second, 1, y, 5)
	exhausted, none := rejectZone(t, second, y)
	if none != 0 {
		t.Fatalf("reused rejected, selected or unpriced zone %d", none)
	}
	checkZoneReport(t, exhausted, 95*time.Second, 1, 5)
	undone, _, err := second.Undo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkNoZoneUndo(t, undone)
	if restored := checkZoneReport(t, undone, 130*time.Second, 1, x, 5); !reflect.DeepEqual(restored, after) {
		t.Fatal("undo changed the preceding selection")
	}
	// Undo makes y available again, but the earlier rejection of 2 survives.
	retry, id := rejectZone(t, undone, x)
	if id != y {
		t.Fatalf("undo did not restore exclusions: got %d, want %d", id, y)
	}
	checkZoneReport(t, retry, 130*time.Second, 1, y, 5)
	checkZoneReport(t, initial, 125*time.Second, 1, 2, 5)
	checkZoneReport(t, first, 130*time.Second, 1, x, 5)
	checkZoneReport(t, second, 130*time.Second, 1, y, 5)
}

func TestZoneReviewFastestRoad(t *testing.T) {
	// The checked ten-minute road costs two minutes over the eight-minute fastest.
	for _, delta := range []time.Duration{0, time.Nanosecond} {
		t.Run(delta.String(), func(t *testing.T) {
			a := slowerReviewOffer(t, 17*time.Second+delta)
			if a.Base.DrivingTime() != 10*time.Minute || a.JourneyTotal != 136*time.Second {
				t.Fatalf("wrong reference: %v, %v", a.Base.DrivingTime(), a.JourneyTotal)
			}
			r := startZoneReview(t, a)
			next, id := rejectZone(t, r, 1)
			if delta == 0 {
				if id != 2 {
					t.Fatalf("refused exact ceiling: %d", id)
				}
				checkZoneReport(t, next, 137*time.Second, 2)
			} else {
				if id != 0 {
					t.Fatal("accepted one nanosecond over ceiling")
				}
				checkZoneReport(t, next, 120*time.Second)
			}
			restored, _, err := next.Undo(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			checkZoneReport(t, restored, 136*time.Second, 1)
		})
	}
}

func TestZoneReviewRequiresEvidence(t *testing.T) {
	if NewZoneReview(PresentedAlternative{}) != nil {
		t.Fatal("review without classified evidence")
	}
	for name, change := range map[string]func(PresentedAlternative){
		"composite":             func(a PresentedAlternative) { a.Stops[1].additional = &walkCaptures{ids: []int32{3}} },
		"unverified other stop": func(a PresentedAlternative) { delete(a.review.candidates, 5) },
		"off route":             func(a PresentedAlternative) { a.Stops[0].At = Point{} },

		"detour": func(a PresentedAlternative) { a.Journey.Legs[0].Duration++ },
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := zoneReviewOffer(t)
			change(a)
			if NewZoneReview(a) != nil {
				t.Fatal("accepted unsupported presentation")
			}
		})
	}
}

func TestZoneReviewIndependentCopies(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	r := startZoneReview(t, a)
	corrupt := func(a PresentedAlternative) {
		a.Stops[0].Zone = 99
		a.Stops[1].AccessNotices[0] = ""
		a.Journey.Legs[0].Edges[0].Shape[0] = Point{}
		a.Base.Legs[0].Shape[0] = Point{}
		a.Journey.Locations[0] = Point{}
	}
	corrupt(a)
	report := checkZoneReport(t, r, 125*time.Second, 1, 2, 5)
	corrupt(report)
	next, id := rejectZone(t, r, 2)
	after := checkZoneReport(t, next, 130*time.Second, 1, id, 5)
	if after.Journey.Locations[0] != home || after.Base.Legs[0].Shape[0] != home || after.Journey.Legs[0].Edges[0].Shape[0] != home {
		t.Fatal("borrowed mutable geometry")
	}
	if a.Stops[0].Zone != 99 || report.Stops[1].AccessNotices[0] != "" {
		t.Fatal("rewrote caller slices")
	}
	checkZoneReport(t, r, 125*time.Second, 1, 2, 5)
}

func TestZoneReviewAccessChanges(t *testing.T) {
	// Lose the exact car position for just one visit on the same publication.
	// Probe the chosen replacement on an independent branch of the same state.
	a, _ := zoneReviewOffer(t)
	r := startZoneReview(t, a)
	next, suggested := rejectZone(t, r, 2)
	road := a.review.base.road
	resolve := road.resolve
	for _, id := range []int32{1, 2, suggested, 5} {
		blocked := a.review.candidates[id].candidate.reviewPosition
		road.resolve = func(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
			if pos == blocked {
				return nil, nil
			}
			return resolve(ctx, pos)
		}
		if got, _, err := r.Reject(t.Context(), 2); got != nil || !errors.Is(err, ErrReviewStale) {
			t.Errorf("reject with changed visit %d: %v, %v", id, got, err)
		}
		if got, _, err := next.Undo(t.Context()); got != nil || !errors.Is(err, ErrReviewStale) {
			t.Errorf("undo with changed visit %d: %v, %v", id, got, err)
		}
	}
	road.resolve = resolve
	checkZoneReport(t, r, 125*time.Second, 1, 2, 5)
	checkZoneReport(t, next, 130*time.Second, 1, suggested, 5)
}

func TestZoneReviewUnavailable(t *testing.T) {
	for _, want := range []error{context.Canceled, ErrReviewStale} {
		t.Run(want.Error(), func(t *testing.T) {
			a, source := zoneReviewOffer(t)
			r := startZoneReview(t, a)
			next, _ := rejectZone(t, r, 2)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if want == context.Canceled {
				cancel()
			} else {
				source.current.ID++
			}
			if got, err := next.Report(ctx); !errors.Is(err, want) || len(got.Stops) != 0 || len(got.Journey.Legs) != 0 {
				t.Errorf("report: %v, %v", got, err)
			}
			if got, _, err := next.Reject(ctx, 1); !errors.Is(err, want) || got != nil {
				t.Errorf("reject: %v, %v", got, err)
			}
			if got, _, err := next.Undo(ctx); !errors.Is(err, want) || got != nil {
				t.Errorf("undo: %v, %v", got, err)
			}
		})
	}
}

func TestZoneReviewWarnedRoad(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	r := startZoneReview(t, a)
	a.review.base.road.Route.Legs[0].Warned = true
	if got, _, err := r.Reject(t.Context(), 2); got != nil || !errors.Is(err, ErrReviewStale) {
		t.Fatalf("warned road: %v, %v", got, err)
	}
}

func TestZoneReviewRetainedCost(t *testing.T) {
	// Both replacements fit alone. Only one fits with the retained 95 seconds.
	const remaining = 42 * time.Second
	a, _ := zoneReviewWithPrices(t, remaining+time.Nanosecond, remaining)
	next, id := rejectZone(t, startZoneReview(t, a), 2)
	if id != 4 {
		t.Fatalf("want exact fit 4, got %d", id)
	}
	checkZoneReport(t, next, 137*time.Second, 1, 4, 5)
	dropped, id := rejectZone(t, next, 4)
	if id != 0 {
		t.Fatalf("over-budget suggestion %d", id)
	}
	checkZoneReport(t, dropped, 95*time.Second, 1, 5)
}

func TestZoneReviewAccessCount(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	r := startZoneReview(t, a)
	road := a.review.base.road
	resolve := road.resolve
	calls := make(map[StoppingPosition]int)
	road.resolve = func(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
		calls[pos]++
		return resolve(ctx, pos)
	}
	check := func(action string, report PresentedAlternative, err error, middle, replacement int32) {
		t.Helper()
		if err != nil || len(report.Stops) != 3 || report.Stops[1].Zone != middle {
			t.Fatalf("%s: wrong report %v, %v", action, report.Stops, err)
		}
		want := make(map[StoppingPosition]int)
		for _, id := range []int32{1, 2, 5, replacement} {
			want[a.review.candidates[id].candidate.reviewPosition]++
		}
		if !reflect.DeepEqual(calls, want) {
			t.Errorf("%s: resolve counts %v, want %v", action, calls, want)
		}
		clear(calls)
	}
	next, report, err := r.Reject(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	_, replacement, _ := next.Change()
	check("reject", report, err, replacement, replacement)
	_, report, err = next.Undo(t.Context())
	check("undo", report, err, 2, replacement)
}
