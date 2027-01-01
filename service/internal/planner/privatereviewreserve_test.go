package planner

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func privateReserveOffer(t *testing.T, id int32, extra ...int32) PresentedAlternative {
	t.Helper()
	b := privateReviewFixture(t).review.base
	if len(extra) > 0 {
		z := b.road.Zones[extra[0]-1]
		z.ID = 4
		b.road.Zones = append(b.road.Zones, z)
		b.planner.zones = &promotionCopy{sets: [][]corridor.Zone{slices.Clone(b.road.Zones)}}
	}
	candidates, err := b.ClassifyAccess(t.Context(), fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad, 3: AccessDirectRoad, 4: AccessDirectRoad}).WithRouteServiceStops(sampleGround).WithCoordinateScreen("copy", func(site GroundSite) CoordinateMeasurement {
		if site.ZoneID == id || site.ZoneID == 4 {
			return measuredCoordinate(site, b.road.direct.metres+1)
		}
		return CoordinateMeasurement{}
	}, reviewedCoordinate))
	if err != nil {
		t.Fatal(err)
	}

	stops, err := b.admittedStops(candidates)
	if err != nil || len(stops) != 2 {
		t.Fatal(stops, err)
	}
	j := b.road.Route
	budget, err := newTimeBudget(testLimit(t, "1800"), testMultiplier(t, "1"))
	if err != nil {
		t.Fatal(err)
	}
	var result PresentedAlternative
	view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error { result = offers[0]; return nil }}
	err = view.showWithReview(t.Context(), []Alternative{{Base: j, Journey: j, Stops: stops}}, "", []Promotion{*b.road}, []reviewPool{newReviewPool(b, candidates)}, budget, func(zone int32) (float64, error) {
		if zone == id || zone == 4 {
			t.Fatal("valued reserve")
		}
		return 1, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPrivateReserveLifecycle(t *testing.T) {
	for _, id := range []int32{2, 3} {
		ctx := t.Context()
		a := privateReserveOffer(t, id)
		bound := reserveCheckBound(t, time.Minute)
		z := NewPrivateZoneReviewWithBound(a, bound)
		pending, drop, err := z.Reject(ctx, 1)
		if err != nil || pending.reserve != id || drop.JourneyUpper != nil {
			t.Fatalf("missing proposal %v %v", pending, err)
		}
		want := []PrivateVisit{{0, 2, 0}, {1, 1, -1}}
		p, err := pending.ReserveProposal(ctx)
		if err != nil || p == nil || p.Zone.ID != id || p.PrivateVisit == nil || *p.PrivateVisit != want[id-2] || p.UpperBoundSeconds != "60" {
			t.Fatal(p, err)
		}
		p.PrivateVisit.Mark = 99
		accepted, report, err := pending.AcceptReserve(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		check := func(a PresentedAlternative) {
			t.Helper()
			got, ok := a.PrivateVisits()
			if !ok || !slices.Equal(got, want) || a.JourneyTotal != drop.JourneyTotal || a.JourneyUpper == nil || *a.JourneyUpper != a.JourneyTotal+time.Minute || a.Stops[id-2].ReserveUpperBound != time.Minute || a.Stops[id-2].Time != 0 {
				t.Fatal(got, ok, a.Stops)
			}
		}
		check(report)
		report, err = accepted.Report(ctx)
		if err != nil {
			t.Fatal(err)
		}
		check(report)
		retained, only, err := accepted.Reject(ctx, 5-id)
		if err != nil || retained.reserve != 0 || !retained.RequiresReserveMedia(false) || only.JourneyTotal != 0 || only.JourneyUpper == nil || *only.JourneyUpper != time.Minute {
			t.Fatal(err)
		}
		if got, ok := only.PrivateVisits(); !ok || !slices.Equal(got, want[id-2:id-1]) {
			t.Fatal(got)
		}
		_, restored, err := retained.Undo(ctx)
		if err != nil {
			t.Fatal(err)
		}
		check(restored)
		removed, empty, err := accepted.Reject(ctx, id)
		if err != nil || removed.reserve != 0 || empty.JourneyUpper != nil || !removed.RequiresReserveMedia(true) {
			t.Fatal(err)
		}
		_, report, err = removed.Undo(ctx)
		if err != nil {
			t.Fatal(err)
		}
		check(report)
		_, report, err = accepted.Undo(ctx)
		if err != nil || report.JourneyUpper != nil || len(report.Stops) != 1 {
			t.Fatal(err)
		}
	}
}

func TestPrivateReserveBoundary(t *testing.T) {
	ctx := t.Context()
	a := privateReserveOffer(t, 2, 3)
	bound := reserveCheckBound(t, 10*time.Minute)
	z := NewPrivateZoneReviewWithBound(a, bound)
	plain, drop, err := NewPrivateZoneReview(a).Reject(ctx, 1)
	if err != nil || plain.reserve != 0 {
		t.Fatal(err)
	}
	ceiling := drop.JourneyTotal + bound.duration
	z.index.terms.budget.ceiling.SetInt64(int64(ceiling - 1))
	tooMuch, _, err := z.Reject(ctx, 1)
	if err != nil || tooMuch.reserve != 0 {
		t.Fatal(err)
	}
	z.index.terms.budget.ceiling.SetInt64(int64(ceiling))
	pending, _, err := z.Reject(ctx, 1)
	if err != nil || pending.reserve != 2 {
		t.Fatal(err)
	}
	accepted, _, err := pending.AcceptReserve(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := accepted.Reject(ctx, 3)
	if err != nil || next.reserve != 0 {
		t.Fatal("second reserve", err)
	}
	z.selected.excluded[2] = true
	occupied, _, err := z.Reject(ctx, 1)
	if err != nil || occupied.reserve != 0 {
		t.Fatal("shared vertex", err)
	}
	freed, _, err := z.Reject(ctx, 3)
	if err != nil || freed.reserve != 4 {
		t.Fatal("vacated vertex", err)
	}
}

func TestPrivateReserveStale(t *testing.T) {
	for name, change := range map[string]func(*ZoneReview){
		"stale initial copy": func(z *ZoneReview) { z.index.terms.staleCopy = true },
		"stale copy":         func(z *ZoneReview) { z.index.base.road.Route.ZoneDataStale = true },
		"target":             func(z *ZoneReview) { z.index.base.planner.zones.(*promotionCopy).sets[0][1].Name += " moved" },
		"mark":               func(z *ZoneReview) { z.index.base.road.Route.Legs[0].Marked[0].OSMID++ },
		"exclusion": func(z *ZoneReview) {
			z.index.candidates[2].candidate.traversal.coordinate.checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
		},
		"review":   func(z *ZoneReview) { z.index.candidates[2].candidate.traversal.coordinate.review.Source += " changed" },
		"bound":    func(z *ZoneReview) { z.bound.duration++ },
		"ceiling":  func(z *ZoneReview) { z.index.terms.budget.ceiling.SetInt64(0) },
		"identity": func(z *ZoneReview) { z.index.candidates[2].candidate.traversal.coordinate.identity.way++ },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			z := NewPrivateZoneReviewWithBound(privateReserveOffer(t, 2), reserveCheckBound(t, time.Minute))
			pending, _, err := z.Reject(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			accepted, _, err := pending.AcceptReserve(ctx, 2)
			if err != nil {
				t.Fatal(err)
			}
			removed, _, err := accepted.Reject(ctx, 2)
			if err != nil {
				t.Fatal(err)
			}
			change(pending)
			accepted.bound, removed.bound = pending.bound, pending.bound
			if p, _ := pending.ReserveProposal(ctx); p != nil {
				t.Fatal(p)
			}
			if next, _, err := pending.AcceptReserve(ctx, 2); err == nil || next != nil {
				t.Fatal("stale acceptance")
			}
			if _, err := accepted.Report(ctx); err == nil {
				t.Fatal("stale report")
			}
			if next, _, err := removed.Undo(ctx); err == nil || next != nil {
				t.Fatal("stale restore")
			}
		})
	}
}

func TestPrivateReserveTampering(t *testing.T) {
	ctx := t.Context()
	z := NewPrivateZoneReviewWithBound(privateReserveOffer(t, 2), reserveCheckBound(t, time.Minute))
	pending, _, err := z.Reject(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	accepted, _, err := pending.AcceptReserve(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*PresentedAlternative){
		"stale journey": func(a *PresentedAlternative) { a.Journey.ZoneDataStale = true },
		"missing proof": func(a *PresentedAlternative) { a.privateReserve = nil },
		"visit":         func(a *PresentedAlternative) { a.privateReserve.binding.visit.Mark = -1 },
		"bound":         func(a *PresentedAlternative) { a.Stops[0].ReserveUpperBound++ },
		"range":         func(a *PresentedAlternative) { *a.JourneyUpper++ },
		"map":           func(a *PresentedAlternative) { a.Stops[0].mapZones[0].ID++ },
		"price":         func(a *PresentedAlternative) { a.Stops[0].Time++ },
		"wrong stop":    func(a *PresentedAlternative) { a.Stops[1].ReserveUpperBound = time.Minute },
	} {
		report, err := accepted.Report(ctx)
		if err != nil {
			t.Fatal(err)
		}
		change(&report)
		if _, ok := report.PrivateVisits(); ok {
			t.Fatal(name)
		}
	}
	pending.pending = nil
	if next, _, err := pending.AcceptReserve(ctx, 2); err == nil || next != nil {
		t.Fatal("fabricated acceptance")
	}
	accepted.selected.private = nil
	if _, err := accepted.Report(ctx); err == nil {
		t.Fatal("fabricated selection")
	}
}

func TestPrivateReserveAfterGroupReplacement(t *testing.T) {
	ctx := t.Context()
	b, checks := threeMemberPrefix(t)
	b.road.Route.ZoneDataStale = false
	mixedVisitRoad(b, 1)
	other := b.road.Zones[3]
	other.ID = 5
	b.road.Zones = append(b.road.Zones, other)
	checks = checks.WithCoordinateScreen("copy", func(site GroundSite) CoordinateMeasurement {
		if site.ZoneID == 4 {
			return measuredCoordinate(site, b.road.direct.metres+1)
		}
		return CoordinateMeasurement{}
	}, reviewedCoordinate)
	a := prefixReviewOffer(t, b, checks)
	z := NewPrivateZoneReviewWithBound(a, reserveCheckBound(t, time.Minute))
	priced, _, err := z.Reject(ctx, 2)
	if err != nil || priced.suggested != 5 || priced.reserve != 0 {
		t.Fatal(priced, err)
	}
	pending, _, err := priced.Reject(ctx, 5)
	if err != nil || pending.reserve != 4 {
		t.Fatal(pending, err)
	}
	accepted, report, err := pending.AcceptReserve(ctx, 4)
	if err != nil {
		t.Fatal(err)
	}
	visits, ok := report.PrivateVisits()
	if !ok || !slices.Equal(visits, []PrivateVisit{{0, 1, -1}, {1, 1, 0}}) || !slices.Equal(report.Stops[0].ZoneIDs(), []int32{1, 3}) {
		t.Fatal(visits, report.Stops)
	}
	_, single, err := accepted.Reject(ctx, 1)
	if err != nil || len(single.Stops) != 2 || single.Stops[0].Zone != 3 || single.Stops[1].Zone != 4 {
		t.Fatal(err)
	}
}

func TestPrivateReserveStaleCopy(t *testing.T) {
	ctx := t.Context()
	bound := reserveCheckBound(t, time.Minute)
	for name, change := range map[string]func(*PresentedAlternative){
		"base":      func(a *PresentedAlternative) { a.Base.ZoneDataStale = true },
		"journey":   func(a *PresentedAlternative) { a.Journey.ZoneDataStale = true },
		"promotion": func(a *PresentedAlternative) { a.review.base.road.Route.ZoneDataStale = true },
		"drive":     func(a *PresentedAlternative) { a.Journey.ordinary.route.ZoneDataStale = true },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateReserveOffer(t, 2)
			change(&a)
			z := NewPrivateZoneReviewWithBound(a, bound)
			if got, err := z.CheckReserve(ctx, 1, 2, bound); err != nil || got != OfferWithheld {
				t.Fatal(got, err)
			}
			drop, _, err := z.Reject(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if p, err := drop.ReserveProposal(ctx); err != nil || p != nil || drop.reserve != 0 {
				t.Fatal("stale proposal", p, err)
			}
			if accepted, _, err := drop.AcceptReserve(ctx, 2); accepted != nil || err == nil {
				t.Fatal("stale acceptance")
			}
			priced := privateReviewFixture(t)
			change(&priced)
			next, _, err := NewPrivateZoneReviewWithBound(priced, bound).Reject(ctx, 1)
			if err != nil || next.suggested != 2 {
				t.Fatal("lost priced edit", err)
			}
		})
	}
}
