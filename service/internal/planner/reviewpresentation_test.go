package planner

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestPresentedReviewAccess(t *testing.T) {
	near := northBy(3 * testDirectTolerance(t).metres)(shops)
	zones := []corridor.Zone{
		{ID: 1, Latitude: home.Latitude, Longitude: home.Longitude},
		{ID: 2, Latitude: shops.Latitude, Longitude: shops.Longitude},
		{ID: 3, Latitude: near.Latitude, Longitude: near.Longitude},
		{ID: 4, Latitude: shops.Latitude, Longitude: shops.Longitude},
	}
	p, req := presentationFixture(t, nil, zones, nil)
	setTestCap(t, p, len(zones))
	b, _ := discoveryFixture(t, 1)
	p.markings, p.stopping, p.direct = b.planner.markings, b.road.stopping, b.road.direct
	checks := fixtureChecks(t, nil).WithRouteServiceStops(sampleGround)
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Terrain.CompleteProfile = false
		return v, nil
	})
	checks.Excluded = func(_ context.Context, z corridor.Zone, _ StoppingPosition) (bool, error) { return z.ID == 4, nil }
	prices := 0
	checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, _ AccessClass) (Stop, error) {
		prices++
		return Stop{Zone: z.ID, At: pos.At, Time: 90 * time.Second}, nil
	}
	var shown PresentedAlternative
	var scratch []DetourCandidate
	err := p.PresentRecommendations(t.Context(), req, nil, func(ctx context.Context, base DetourBase) ([]DetourCandidate, error) {
		clear(scratch)
		cs, err := base.ClassifyAccess(ctx, checks)
		scratch = cs
		return cs, err
	}, func(id int32) (float64, error) {
		if id > 2 {
			t.Fatal("scored a reserve or excluded zone")
		}
		return float64(id), nil
	}, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, a := range offers {
			if len(a.Stops) == 1 {
				shown = a
			}
		}
		return nil
	}})
	if err != nil || len(shown.Stops) != 1 || prices != 2 {
		t.Fatalf("presentation: %v, stops %d, prices %d", err, len(shown.Stops), prices)
	}
	rejected := shown.Stops[0].Zone
	candidate := 3 - rejected
	if len(shown.Stops[0].AccessNotices) != 1 {
		t.Fatal("missing stopping warning")
	}
	data, err := json.Marshal(shown)
	if err != nil {
		t.Fatal(err)
	}
	var decoded PresentedAlternative
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if got, err := shown.CheckReviewAccess(t.Context(), rejected, candidate, ReviewReplacement); got != OfferEligible || err != nil {
		t.Fatalf("before mutation: %v %v", got, err)
	}
	shown.Stops[0].Zone = candidate
	shown.Journey.Legs[0].Edges[0].WayID = 0
	clear(shown.Gain)
	shown.Base.Legs[0].Shape[0] = Point{}
	for _, tc := range []struct {
		a        PresentedAlternative
		from, to int32
		use      ReviewUse
		want     StopOffer
	}{
		{shown, rejected, candidate, ReviewReplacement, OfferEligible},
		{shown, candidate, rejected, ReviewReplacement, OfferWithheld},
		{shown, rejected, rejected, ReviewReplacement, OfferWithheld},
		{shown, rejected, candidate, ReviewReserve, OfferWithheld},
		{shown, rejected, 3, ReviewReserve, OfferEligible},
		{shown, rejected, 3, ReviewReplacement, OfferWithheld},
		{shown, rejected, 4, ReviewReserve, OfferWithheld},
		{shown, rejected, 4, ReviewReplacement, OfferWithheld},
		{decoded, rejected, candidate, ReviewReplacement, OfferWithheld},
	} {
		got, err := tc.a.CheckReviewAccess(t.Context(), tc.from, tc.to, tc.use)
		if got != tc.want || (got == OfferEligible && err != nil) {
			t.Errorf("%d -> %d use %d: got %d, %v, want %d", tc.from, tc.to, tc.use, got, err, tc.want)
		}
	}
	if prices != 2 {
		t.Fatal("review repriced a stop")
	}
}

func TestReviewIndexAmbiguity(t *testing.T) {
	b, checks := discoveryFixture(t, 3)
	cs, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(cs) != 3 {
		t.Fatalf("classifications %d: %v", len(cs), err)
	}
	group := cs[0]
	group.individuals = cs
	pool := newReviewPool(b, independentCandidates([]DetourCandidate{group}))
	alt := Alternative{Base: b.Promotion().Route, Stops: []Stop{{Zone: 1, additional: &walkCaptures{ids: []int32{2}}}}}
	presented := PresentedAlternative{review: indexReview(alt, []reviewPool{pool})}
	if got, err := presented.CheckReviewAccess(t.Context(), 2, 3, ReviewReplacement); got != OfferEligible || err != nil {
		t.Fatalf("independent walk from shared visit: %v %v", got, err)
	}
	if got, err := presented.CheckReviewAccess(t.Context(), 1, 2, ReviewReplacement); got != OfferWithheld || err != nil {
		t.Fatalf("already shown: %v %v", got, err)
	}
	duplicate := b.Promotion()
	other := b
	other.road = &duplicate
	if indexReview(alt, []reviewPool{pool, newReviewPool(other, nil)}) != nil {
		t.Fatal("matched ambiguous promotion")
	}
	repeated := newReviewPool(b, append(cs, cs[2]))
	presented.review = indexReview(alt, []reviewPool{repeated})
	if got, err := presented.CheckReviewAccess(t.Context(), 2, 3, ReviewReplacement); got != OfferWithheld || err != nil {
		t.Fatalf("duplicate candidate: %v %v", got, err)
	}
	alt.Stops = append(alt.Stops, Stop{Zone: 2})
	presented.review = indexReview(alt, []reviewPool{pool})
	if got, err := presented.CheckReviewAccess(t.Context(), 2, 3, ReviewReplacement); got != OfferWithheld || err != nil {
		t.Fatalf("ambiguous rejection: %v %v", got, err)
	}
}
