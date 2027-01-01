package planner

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func privateReviewFixture(t *testing.T) PresentedAlternative {
	t.Helper()
	b, _ := discoveryFixture(t, 3)
	b.selecting = true
	b.road.resolve = fixtureDrive
	x, y, mid, end := northBy(1000)(shops), northBy(2000)(shops), northBy(3000)(shops), northBy(4000)(shops)
	first, second := []Point{home, x, y, mid}, []Point{mid, shops, end}
	j := Journey{Locations: []Point{home, mid, end}, Legs: []Leg{
		{Shape: first, Edges: []Edge{{WayID: 1, Shape: first}}, Duration: time.Minute, Warned: true, Marked: []Marked{{Kind: "way", OSMType: "w", OSMID: 1, To: 3}}},
		{Shape: second, Edges: []Edge{{WayID: 2, Shape: second}}, Duration: time.Minute},
	}}
	j.ordinary = &warnedDrive{load: b.load, route: selectionCopy(j)}
	b.road.Route = j
	source := b.planner.markings.(roadSample)
	source.AccessMarkings = &tableFake{marked: map[int64]bool{1: true}}
	b.planner.markings = source
	b.road.halfWidths = []float64{0, 0}
	for i, pt := range []Point{x, y, shops} {
		b.road.Zones[i] = corridor.Zone{ID: int32(i + 1), Name: "Private review", Latitude: pt.Latitude, Longitude: pt.Longitude}
	}
	b.planner.zones = &promotionCopy{sets: [][]corridor.Zone{slices.Clone(b.road.Zones)}}
	checks := fixtureChecks(t, map[int32]AccessClass{1: AccessDirectRoad, 2: AccessDirectRoad, 3: AccessDirectRoad}).WithRouteServiceStops(sampleGround)
	ds, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil {
		t.Fatal(err)
	}
	stops, err := b.admittedStops(ds)
	if err != nil || len(stops) != 3 {
		t.Fatal(stops, err)
	}
	a := Alternative{Base: selectionCopy(j), Journey: selectionCopy(j), Stops: []Stop{stops[0], stops[2]}}
	budget, err := newTimeBudget(testLimit(t, "1800"), testMultiplier(t, "1"))
	if err != nil {
		t.Fatal(err)
	}
	var result PresentedAlternative
	view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error { result = offers[0]; return nil }}
	err = view.showWithReview(t.Context(), []Alternative{a}, "", []Promotion{*b.road}, []reviewPool{newReviewPool(b, ds)}, budget, func(int32) (float64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result.PrivateVisits(); !ok {
		t.Fatal("missing initial proof")
	}
	return result
}

func TestPrivateReplacementBarrier(t *testing.T) {
	ctx := t.Context()
	a := privateReviewFixture(t)
	z := NewPrivateZoneReview(a)
	replaced, report, err := z.Reject(ctx, 1)
	checkPrivateEdit(t, replaced, report, err, PrivateVisit{0, 2, 0}, PrivateVisit{1, 1, -1})
	if replaced.suggested != 2 {
		t.Fatal("expected replacement 2")
	}
	removed, report, err := replaced.Reject(ctx, 2)
	checkPrivateEdit(t, removed, report, err, PrivateVisit{1, 1, -1})

	source := a.review.base.planner.markings.(roadSample).AccessMarkings.(*tableFake)
	source.barriers = map[int64][]int64{1: {91}}
	if stale, err := replaced.Report(ctx); err != ErrReviewStale || len(stale.Stops) != 0 {
		t.Errorf("replacement report with new barrier: %v", err)
	}
	if next, stale, err := replaced.Reject(ctx, 3); err != ErrReviewStale || next != nil || len(stale.Stops) != 0 {
		t.Errorf("retained stale replacement: %v", err)
	}
	if next, stale, err := removed.Undo(ctx); err != ErrReviewStale || next != nil || len(stale.Stops) != 0 {
		t.Errorf("restored stale replacement: %v", err)
	}
	source.barriers = nil
	restored, report, err := removed.Undo(ctx)
	checkPrivateEdit(t, restored, report, err, PrivateVisit{0, 2, 0}, PrivateVisit{1, 1, -1})
}

func TestPrivateReviewBinding(t *testing.T) {
	a := privateReviewFixture(t)
	if a.review.terms == nil {
		t.Fatal("proved mixed singleton review withheld")
	}
}

func checkPrivateEdit(t *testing.T, z *ZoneReview, a PresentedAlternative, err error, want ...PrivateVisit) {
	t.Helper()
	visits, ok := a.PrivateVisits()
	zones, mapErr := a.MapZones()
	if err != nil || !z.IsPrivate() || !ok || visits == nil || !slices.Equal(visits, want) || mapErr != nil || len(zones) != len(z.selected.ids) || !a.Journey.sameCheckedDrive(z.index.terms.drive.route) || a.JourneyUpper != nil || NewPrivateZoneReview(a) != nil {
		t.Fatalf("edit: %v, visits %v (%v), zones %v (%v)", err, visits, ok, zones, mapErr)
	}
	if proposal, err := z.ReserveProposal(t.Context()); proposal != nil || err != nil || z.RequiresReserveMedia(true) {
		t.Fatal(proposal, err)
	}
}

func TestPrivateReviewReplacementUndoAndEmpty(t *testing.T) {
	a := privateReviewFixture(t)
	z := NewPrivateZoneReview(a)
	if !z.IsPrivate() || NewZoneReviewWithBound(a, ReserveBound{duration: time.Second}) != nil {
		t.Fatal("wrong review mode")
	}
	ctx := t.Context()
	first, second, clean := PrivateVisit{0, 1, 0}, PrivateVisit{0, 2, 0}, PrivateVisit{1, 1, -1}
	next, report, err := z.Reject(ctx, 1)
	checkPrivateEdit(t, next, report, err, second, clean)
	if removed, suggested, undo := next.Change(); removed != 1 || suggested != 2 || !undo {
		t.Fatal(removed, suggested, undo)
	}
	report.Stops = nil
	if _, ok := report.PrivateVisits(); ok {
		t.Fatal("truncated report accepted")
	}
	restored, report, err := next.Undo(ctx)
	checkPrivateEdit(t, restored, report, err, first, clean)
	if _, _, ok := restored.Change(); ok {
		t.Fatal("second undo")
	}
	next, report, err = restored.Reject(ctx, 1)
	checkPrivateEdit(t, next, report, err, second, clean)
	only, report, err := next.Reject(ctx, 2)
	checkPrivateEdit(t, only, report, err, clean)
	empty, report, err := only.Reject(ctx, 3)
	checkPrivateEdit(t, empty, report, err)
	if report.JourneyTotal != 0 || len(report.Stops) != 0 || len(report.Base.Legs[0].Marked) != 1 {
		t.Fatal("lost drive or nonempty")
	}
	if _, _, err := empty.AcceptReserve(ctx, 1); err != ErrReviewChange {
		t.Fatal(err)
	}
	restored, report, err = empty.Undo(ctx)
	checkPrivateEdit(t, restored, report, err, clean)
}

func TestPrivateReviewStale(t *testing.T) {
	for name, change := range map[string]func(*reviewIndex){
		"load": func(r *reviewIndex) { r.base.load.ID++ },
		"publication": func(r *reviewIndex) {
			b := r.base
			current := b.load
			current.ID++
			b.planner.markings = &changedPublication{b.planner.markings.(roadSample), current}
		},
		"ordinary identity":  func(r *reviewIndex) { j := &r.base.road.Route; j.ordinary = new(*j.ordinary) },
		"mark":               func(r *reviewIndex) { r.base.road.Route.Legs[0].Marked[0].OSMID++ },
		"clean geometry":     func(r *reviewIndex) { r.base.road.Route.Legs[1].Shape[1] = home },
		"outgoing target":    func(r *reviewIndex) { r.base.planner.zones.(*promotionCopy).sets[0][0].Latitude++ },
		"replacement target": func(r *reviewIndex) { r.base.planner.zones.(*promotionCopy).sets[0][1].Name += " moved" },
		"retained target":    func(r *reviewIndex) { r.base.planner.zones.(*promotionCopy).sets[0][2].Longitude++ },
		"ceiling":            func(r *reviewIndex) { r.terms.budget.ceiling.SetInt64(0) },
		"fresh shared node": func(r *reviewIndex) {
			r.base.road.resolve = func(ctx context.Context, p StoppingPosition) (*DrivingStop, error) {
				car, err := fixtureDrive(ctx, p)
				if p.At == r.candidates[2].candidate.position.At {
					car.NodeID = 1
					car.JoinedWays = []int64{car.WayID, 5}
				}
				return car, err
			}
		},
		"proof": func(r *reviewIndex) { r.candidates[1].candidate.estimate.stop.verified.visit.vertex++ },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateReviewFixture(t)
			z := NewPrivateZoneReview(a)
			change(a.review)
			if next, report, err := z.Reject(t.Context(), 1); err != ErrReviewStale || next != nil || len(report.Stops) != 0 {
				t.Fatal(next, err)
			}
		})
	}
}

func TestPrivateReviewUnsupported(t *testing.T) {
	clean, _ := zoneReviewOffer(t)
	if NewPrivateZoneReview(clean) != nil || NewPrivateZoneReview(mixedVisitReport(t, 0)) != nil || NewPrivateZoneReview(privateVisitReport(t)) != nil {
		t.Fatal("clean, unbound or unindexed review")
	}
	for name, change := range map[string]func(*PresentedAlternative){
		"warning":       func(a *PresentedAlternative) { a.Base.Legs[0].Marked = nil },
		"detour":        func(a *PresentedAlternative) { a.Journey.Legs[0].Duration++ },
		"placement":     func(a *PresentedAlternative) { a.Base.placed = []bool{false, true, false} },
		"missing proof": func(a *PresentedAlternative) { a.Stops[0].verified = nil },
		"reserve":       func(a *PresentedAlternative) { a.Stops[1].ReserveUpperBound = time.Second },
		"publication":   func(a *PresentedAlternative) { a.review.base.load.ID++ },
		"ordinary":      func(a *PresentedAlternative) { a.Base.ordinary = new(*a.Base.ordinary) },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateReviewFixture(t)
			change(&a)
			if NewPrivateZoneReview(a) != nil || NewZoneReview(a) != nil {
				t.Fatal("unsupported review")
			}
		})
	}
}

func TestPrivateReviewUndoRechecksBothSelections(t *testing.T) {
	for _, id := range []int32{1, 2, 3} {
		a := privateReviewFixture(t)
		z := NewPrivateZoneReview(a)
		next, _, err := z.Reject(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		a.review.base.planner.zones.(*promotionCopy).sets[0][id-1].Name += " moved"
		if restored, _, err := next.Undo(t.Context()); restored != nil || err != ErrReviewStale {
			t.Fatal(id, restored, err)
		}
	}
}

func TestPrivateReviewWithholdsUnprovedReplacement(t *testing.T) {
	a := privateReviewFixture(t)
	c := a.review.candidates[2]
	c.candidate.estimate.stop.verified = nil
	a.review.candidates[2] = c
	if got, err := a.CheckReviewAccess(t.Context(), 1, 2, ReviewReplacement); got != OfferWithheld || err != nil {
		t.Fatal(got, err)
	}
	z := NewPrivateZoneReview(a)
	next, report, err := z.Reject(t.Context(), 1)
	checkPrivateEdit(t, next, report, err, PrivateVisit{1, 1, -1})
	if _, suggested, _ := next.Change(); suggested != 0 {
		t.Fatal(suggested)
	}
}

func TestPrivateReviewIndexIdentity(t *testing.T) {
	a := privateReviewFixture(t)
	alt := Alternative{Base: a.Base, Journey: a.Journey}
	pool := a.review.reviewPool
	for _, change := range []func(*reviewPool){
		func(p *reviewPool) { p.base.load.ID++ },
		func(p *reviewPool) { j := &p.base.road.Route; j.ordinary = new(*j.ordinary) },
		func(p *reviewPool) { p.base.road.Route.Legs[0].Marked[0].OSMID++ },
	} {
		other := pool
		road := *pool.base.road
		road.Route = selectionCopy(road.Route)
		other.base.road = &road
		change(&other)
		if indexReview(alt, []reviewPool{other}) != nil || indexReview(alt, []reviewPool{other, pool}) == nil {
			t.Fatal("borrowed or ambiguous index")
		}
	}
}

// An independent singleton fallback can swap at the vacated vertex.
func TestPrivateReviewWalkFallback(t *testing.T) {
	b, checks := prefixFixture(t, "")
	b.road.resolve = fixtureDrive
	j := &b.road.Route
	way := j.Legs[0].Edges[0].WayID
	end := northBy(3000)(shops)
	shape := []Point{home, shops, end}
	j.Locations = []Point{home, end}
	j.Legs = []Leg{{Shape: shape, Edges: []Edge{{WayID: way, Shape: shape}}, Duration: time.Minute, Warned: true, Marked: []Marked{{Kind: "way", OSMType: "w", OSMID: way, To: 2}}}}
	j.ordinary = &warnedDrive{load: b.load, route: selectionCopy(*j)}
	grouped := prefixReviewOffer(t, b, checks)
	if _, ok := grouped.PrivateVisits(); !ok || NewPrivateZoneReview(grouped) == nil {
		t.Fatal("expected editable group")
	}
	s, ok := grouped.review.priced(1)
	if !ok {
		t.Fatal("missing fallback")
	}
	alt := Alternative{Base: *j, Journey: *j, Stops: []Stop{s}}
	budget, err := newTimeBudget(testLimit(t, "1800"), testMultiplier(t, "1"))
	if err != nil {
		t.Fatal(err)
	}
	var a PresentedAlternative
	view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error { a = offers[0]; return nil }}
	err = view.showWithReview(t.Context(), []Alternative{alt}, "", []Promotion{*b.road}, []reviewPool{grouped.review.reviewPool}, budget, func(int32) (float64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	z := NewPrivateZoneReview(a)
	next, report, err := z.Reject(t.Context(), 1)
	checkPrivateEdit(t, next, report, err, PrivateVisit{0, 1, 0})
	if report.Stops[0].Zone != 2 {
		t.Fatal("wrong fallback")
	}
	a.review.candidates[1].candidate.estimate.stop.path.site.Load.ID++
	if restored, _, err := next.Undo(t.Context()); restored != nil || err != ErrReviewStale {
		t.Fatal("stale walk", err)
	}
}

func privateGroupOffer(t *testing.T, warned int) PresentedAlternative {
	t.Helper()
	b, checks := threeMemberPrefix(t)
	mixedVisitRoad(b, warned)
	return prefixReviewOffer(t, b, checks)
}

func TestPrivateGroupReview(t *testing.T) {
	for warned := range 2 {
		a := privateGroupOffer(t, warned)
		z := NewPrivateZoneReview(a)
		if z == nil {
			t.Fatal("verified group withheld", warned)
		}
		want := []PrivateVisit{{0, 1, -1}, {1, 1, -1}}
		want[warned].Mark = 0
		for _, id := range []int32{1, 2, 3} {
			ids := slices.DeleteFunc([]int32{1, 2, 3}, func(i int32) bool { return i == id })
			next, report, err := z.Reject(t.Context(), id)
			checkPrivateEdit(t, next, report, err, want...)
			end, _ := z.index.priced(ids[1])
			replacement, _ := z.index.priced(4)
			if !slices.Equal(report.Stops[0].ZoneIDs(), ids) || report.Stops[1].Stop != replacement || report.JourneyTotal != end.Time+takeoverTime(nil, false)+replacement.Time {
				t.Fatal(report.Stops)
			}
			zones, _ := report.MapZones()
			for i, member := range ids {
				s, _ := z.index.priced(member)
				if zones[i].ID != member || zones[i].path != s.path {
					t.Fatal("lost member walk")
				}
			}
			single, short, err := next.Reject(t.Context(), ids[0])
			checkPrivateEdit(t, single, short, err, want...)
			if short.Stops[0].Stop != end || short.JourneyTotal != end.Time+replacement.Time {
				t.Fatal(short.Stops)
			}
			restored, full, err := next.Undo(t.Context())
			checkPrivateEdit(t, restored, full, err, want[0])
			if full.JourneyTotal != a.Stops[0].Time || !slices.Equal(full.Stops[0].ZoneIDs(), a.Stops[0].ZoneIDs()) {
				t.Fatal(full.Stops)
			}
		}
	}
}

func TestPrivateGroupStale(t *testing.T) {
	for name, change := range map[string]func(*reviewIndex){
		"outgoing target": func(r *reviewIndex) { r.base.planner.zones.(*promotionCopy).sets[0][1].Name += " moved" },
		"later member":    func(r *reviewIndex) { r.base.planner.zones.(*promotionCopy).sets[0][2].Latitude++ },
		"publication":     func(r *reviewIndex) { r.base.load.ID++ },
		"price":           func(r *reviewIndex) { d := r.candidates[3]; d.candidate.estimate.stop.Time++; r.candidates[3] = d },
		"walk proof":      func(r *reviewIndex) { d := r.candidates[2]; d.prefix = nil; r.candidates[2] = d },
		"walk replay": func(r *reviewIndex) {
			r.candidates[3].prefix.checks.Excluded = func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return true, nil }
		},
		"ceiling": func(r *reviewIndex) { r.terms.budget.ceiling.SetInt64(int64(r.terms.original[0].Time) - 1) },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateGroupOffer(t, 0)
			z := NewPrivateZoneReview(a)
			if z == nil {
				t.Fatal("missing review")
			}
			change(z.index)
			if next, report, err := z.Reject(t.Context(), 2); err != ErrReviewStale || next != nil || len(report.Stops) != 0 {
				t.Fatal(next, err)
			}
		})
	}
}

func TestPrivateGroupEditedProof(t *testing.T) {
	for name, change := range map[string]func(*Stop){
		"price":         func(s *Stop) { s.Time++ },
		"path":          func(s *Stop) { s.additional.paths[1] = new(*s.additional.paths[1]) },
		"missing paths": func(s *Stop) { s.additional.paths = nil },
		"member":        func(s *Stop) { s.additional.ids[0] = 2 },
		"copy":          func(s *Stop) { s.additional = new(*s.additional) },
	} {
		t.Run(name, func(t *testing.T) {
			a := privateGroupOffer(t, 1)
			z := NewPrivateZoneReview(a)
			next, report, err := z.Reject(t.Context(), 2)
			checkPrivateEdit(t, next, report, err, PrivateVisit{0, 1, -1}, PrivateVisit{1, 1, 0})
			change(&report.Stops[0].Stop)
			if _, ok := report.PrivateVisits(); ok {
				t.Fatal("accepted altered group")
			}
		})
	}
}

func TestPrivateGroupReplacementBoundary(t *testing.T) {
	b, checks := threeMemberPrefix(t)
	mixedVisitRoad(b, 0)
	other := b.road.Zones[0]
	other.ID = 5
	b.road.Zones = append(b.road.Zones, other)
	a := prefixReviewOffer(t, b, checks)
	z := NewPrivateZoneReview(a)
	if z == nil || !slices.Equal(a.Stops[0].ZoneIDs(), []int32{1, 2, 3}) {
		t.Fatal("missing group")
	}
	if _, ok := z.index.terms.options[5]; !ok {
		t.Fatal("missing independent same-visit option")
	}
	if got, err := a.CheckReviewAccess(t.Context(), 2, 5, ReviewReplacement); err != nil || got != OfferWithheld {
		t.Fatal("offered replacement at retained visit", got, err)
	}
	replacement, _ := z.index.priced(4)
	ceiling := a.Stops[0].Time - takeoverTime(nil, false) + replacement.Time
	for _, delta := range []time.Duration{0, -1} {
		z.index.terms.budget.ceiling.SetInt64(int64(ceiling + delta))
		next, report, err := z.Reject(t.Context(), 2)
		want := []PrivateVisit{{0, 1, 0}}
		if delta == 0 {
			want = append(want, PrivateVisit{1, 1, -1})
		}
		checkPrivateEdit(t, next, report, err, want...)
		if !slices.Equal(report.Stops[0].ZoneIDs(), []int32{1, 3}) || report.JourneyTotal > ceiling+delta {
			t.Fatal(report.Stops)
		}
	}
}
