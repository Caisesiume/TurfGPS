package planner

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func prefixReviewOffer(t *testing.T, b DetourBase, checks AccessChecks) PresentedAlternative {
	t.Helper()
	for _, leg := range b.road.Route.Legs {
		if leg.Warned {
			store := b.planner.markings.(struct {
				measuredStore
				stoppingWays
			})
			store.AccessMarkings = &tableFake{marked: map[int64]bool{leg.Edges[0].WayID: true}}
			b.planner.markings = store
		}
	}
	for i := range b.road.Zones {
		b.road.Zones[i].Name = "Walk"
	}
	b.planner.zones = &promotionCopy{sets: [][]corridor.Zone{b.road.Zones}}
	ds, err := CheckedPrefixRecommendations(checks, testTimings, nil, false)(t.Context(), b)
	if err != nil || len(ds) == 0 || len(ds[0].individuals) < 2 {
		t.Fatal(err)
	}
	road := b.road.Route
	a := Alternative{Base: road, Journey: road, Stops: []Stop{ds[0].candidate.estimate.stop}}
	budget := timeBudget{stated: big.NewRat(int64(time.Hour), 1), ceiling: big.NewRat(int64(time.Hour), 1)}
	var shown PresentedAlternative
	view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error { shown = offers[0]; return nil }}
	pool, _ := evaluatedReviewPool(b, ds)
	err = view.showWithReview(t.Context(), []Alternative{a}, "", []Promotion{*b.road}, []reviewPool{pool}, budget, func(int32) (float64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	return shown
}

func TestPrefixReview(t *testing.T) {
	b, checks := prefixFixture(t, "")
	shown := prefixReviewOffer(t, b, checks)
	z := NewZoneReview(shown)
	if z == nil {
		t.Fatal("indexed checked prefix rejected")
	}
	for _, id := range []int32{1, 2} {
		next, a, err := z.Reject(t.Context(), id)
		single, _ := z.index.priced(3 - id)
		if err != nil || len(a.Stops) != 1 || a.Stops[0].Stop != single || a.JourneyTotal != single.Time {
			t.Fatal(id, a.Stops, err)
		}
		_, restored, err := next.Undo(t.Context())
		if err != nil || len(restored.Stops) != 1 || restored.JourneyTotal != shown.Stops[0].Time || len(restored.Stops[0].ZoneIDs()) != 2 {
			t.Fatal(restored.Stops, err)
		}
	}
}

func threeMemberPrefix(t *testing.T) (DetourBase, AccessChecks) {
	b, checks := prefixFixture(t, "")
	z := b.road.Zones[1]
	far := Point{Latitude: z.Latitude, Longitude: z.Longitude}
	last := northBy(5)(far)
	b.road.Zones = append(b.road.Zones, corridor.Zone{ID: 3, Latitude: last.Latitude, Longitude: last.Longitude})
	engine := b.planner.routing.(walkEngine)
	b.planner.routing = walkEngine{engine, func(a, d Point) (PedestrianPath, error) {
		if a != last && d != last {
			return engine.path(a, d)
		}
		from, to := a, d
		if a == last {
			from = far
		} else {
			to = far
		}
		p, err := engine.path(from, to)
		p.RequestedFrom, p.RequestedTo = a, d
		if a == last {
			p.Edges[0].Shape = append([]Point{last}, p.Edges[0].Shape...)
		} else {
			p.Edges[0].Shape = append(p.Edges[0].Shape, last)
		}
		return p, err
	}}
	store := b.planner.markings.(struct {
		measuredStore
		stoppingWays
	})
	store.distances = func(_ AccessLoad, spans []WalkSpan) ([]float64, error) { return []float64{20, 10, 5}[:len(spans)], nil }
	b.planner.markings = store
	return b, checks
}

func TestPrefixReviewRetainedGroup(t *testing.T) {
	b, checks := threeMemberPrefix(t)
	shown := prefixReviewOffer(t, b, checks)
	review := startZoneReview(t, shown)
	for _, removed := range []int32{1, 2, 3} {
		ids := slices.DeleteFunc([]int32{1, 2, 3}, func(id int32) bool { return id == removed })
		_, a, err := review.Reject(t.Context(), removed)
		end, _ := review.index.priced(ids[1])
		if err != nil || len(a.Stops) != 1 || !slices.Equal(a.Stops[0].ZoneIDs(), ids) || a.JourneyTotal != end.Time+takeoverTime(nil, false) {
			t.Fatal(removed, a.Stops, err)
		}
		visits, err := a.MapZones()
		if err != nil || len(visits) != 2 {
			t.Fatal(visits, err)
		}
		for i, v := range visits {
			out, back := v.Walk()
			if metres, ok := v.OutboundMetres(); !ok || metres != [...]float64{0, 20, 30, 35}[ids[i]] {
				t.Fatalf("removed %d, zone %d has %g metres", removed, ids[i], metres)
			}
			if len(out) != int(ids[i])+1 || len(back) != len(out) {
				t.Fatal(v, out, back)
			}
		}
	}
}

func TestPrefixReviewFreshEvidence(t *testing.T) {
	for _, fault := range []string{"surface", "excluded", "publication", "undo", "outgoing", "visit", "mutated profile", "mutated paths", "unindexed"} {
		t.Run(fault, func(t *testing.T) {
			b, checks := prefixFixture(t, "")
			changed := false
			terrain := checks.walkTerrain
			checks.walkTerrain = func(ctx context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
				got, err := terrain(ctx, s, spans)
				if changed && s.ZoneID == 2 && (fault == "surface" || fault == "undo") {
					got.Samples[0].Surface = "gravel"
				}
				return got, err
			}
			checks.Excluded = func(_ context.Context, z corridor.Zone, _ StoppingPosition) (bool, error) {
				return changed && (fault == "excluded" && z.ID == 2 || fault == "outgoing" && z.ID == 1), nil
			}
			a := prefixReviewOffer(t, b, checks)
			r := startZoneReview(t, a)
			next, _, err := r.Reject(t.Context(), 2)
			if err != nil {
				t.Fatal(err)
			}
			changed = true
			c := a.review.candidates[2].candidate
			switch fault {
			case "undo":
				_, _, err = next.Undo(t.Context())
			case "publication":
				a.review.base.load.ID++
			case "visit":
				*c.estimate.stop.routeVertex++
			case "mutated profile":
				*c.outbound[0].RiseMetres = 1
			case "mutated paths":
				a.Stops[0].additional.paths[1] = a.Stops[0].path
			case "unindexed":
				delete(a.review.prefixes, a.Stops[0].additional)
			}
			if fault == "mutated paths" || fault == "unindexed" || fault == "mutated profile" || fault == "visit" {
				if NewZoneReview(a) != nil {
					t.Fatal("accepted altered prefix")
				}
				return
			}
			if fault != "undo" {
				_, _, err = r.Reject(t.Context(), 1)
			}
			if !errors.Is(err, ErrReviewStale) {
				t.Fatal(err)
			}
		})
	}
}

func TestPrefixReviewCeiling(t *testing.T) {
	for _, reserve := range []bool{false, true} {
		b, checks := prefixFixture(t, "")
		pt := northBy(10)(Point{Latitude: b.road.Zones[1].Latitude, Longitude: b.road.Zones[1].Longitude})
		b.road.Zones = append(b.road.Zones, corridor.Zone{ID: 3, Latitude: pt.Latitude, Longitude: pt.Longitude})
		changed := false
		terrain := checks.walkTerrain
		checks.walkTerrain = func(ctx context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
			got, err := terrain(ctx, s, spans)
			if changed && s.ZoneID == 2 {
				got.Samples[0].Surface = "gravel"
			}
			return got, err
		}
		if reserve {
			checks = checks.WithCoordinateScreen("copy", func(s GroundSite) CoordinateMeasurement {
				if s.ZoneID != 3 {
					return CoordinateMeasurement{}
				}
				return measuredCoordinate(s, endDistance(s.Stop.At, s.Target))
			}, reviewedCoordinate)
		}
		a := prefixReviewOffer(t, b, checks)
		r := startZoneReview(t, a)
		retained, _ := r.index.priced(2)
		other, priced := r.index.priced(3)
		if priced == reserve {
			t.Fatal("unexpected candidate", priced)
		}
		duration := other.Time
		if reserve {
			duration = retained.Time
		}
		bound := reserveCheckBound(t, duration)
		r.bound = bound
		for _, over := range []time.Duration{1, 0} {
			r.index.terms.budget.ceiling = big.NewRat(int64(retained.Time+duration-over), 1)
			if reserve {
				offer, err := r.CheckReserve(t.Context(), 1, 3, bound)
				if err != nil || (offer == OfferEligible) != (over == 0) {
					t.Fatal(over, offer, err)
				}
			}
			next, report, err := r.Reject(t.Context(), 1)
			if err != nil {
				t.Fatal(reserve, over, err)
			}
			got := next.suggested
			want := retained.Time
			if reserve {
				got, err = next.RecheckReserve(t.Context())
			} else if over == 0 {
				want += duration
			}
			if err != nil || (got == 3) != (over == 0) || report.JourneyTotal != want {
				t.Fatal(reserve, over, got, report.JourneyTotal, err)
			}
			if over == 0 {
				changed = true
				if reserve {
					_, err = next.RecheckReserve(t.Context())
				} else {
					_, err = next.Report(t.Context())
				}
				if !errors.Is(err, ErrReviewStale) {
					t.Fatal("retained walk changed", err)
				}
			}
		}
	}
}

func TestPrefixReviewPresentation(t *testing.T) {
	b, checks := prefixFixture(t, "")
	for i := range b.road.Zones {
		b.road.Zones[i].Name = "Walk"
	}
	b.planner.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{nil, b.road.Zones, nil}}
	engine := b.planner.routing.(walkEngine)
	b.planner.routing = struct {
		RouteOptions
		PedestrianRouter
	}{engine.RoutingProvider.(RouteOptions), engine}
	req := Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "3600")}
	var shown PresentedAlternative
	err := b.planner.PresentRecommendations(t.Context(), req, nil, CheckedPrefixRecommendations(checks, testTimings, nil, false),
		func(int32) (float64, error) { return 1, nil }, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
			for _, a := range offers {
				if len(a.Stops) == 1 && len(a.Stops[0].ZoneIDs()) == 2 {
					shown = a
				}
			}
			return nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	z := startZoneReview(t, shown)
	got, err := z.Report(t.Context())
	if err != nil || got.JourneyTotal != shown.JourneyTotal || len(got.Stops) != 1 || !slices.Equal(got.Stops[0].ZoneIDs(), []int32{1, 2}) {
		t.Fatal(got.Stops, err)
	}
}

func TestPrefixReviewRechecksAfterDrop(t *testing.T) {
	b, checks := prefixFixture(t, "")
	terrain := checks.walkTerrain
	replay := false
	reads := 0
	checks.walkTerrain = func(ctx context.Context, s GroundSite, spans []WalkSpan) (WalkTerrain, error) {
		got, err := terrain(ctx, s, spans)
		if replay && s.ZoneID == 2 {
			reads++
			if reads > 1 {
				got.Samples[0].Surface = "gravel"
			}
		}
		return got, err
	}
	z := startZoneReview(t, prefixReviewOffer(t, b, checks))
	replay = true
	next, _, err := z.Reject(t.Context(), 1)
	if next != nil || !errors.Is(err, ErrReviewStale) {
		t.Fatal("reused outgoing verification", reads, err)
	}
}
