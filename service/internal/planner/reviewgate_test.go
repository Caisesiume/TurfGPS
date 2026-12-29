package planner

import (
	"context"
	"errors"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func uncertainReviewWalk(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
	v := supportedAccess(z, pos, AccessParkAndWalk)
	v.Terrain.CompleteProfile = false
	return v, nil
}

func TestReviewMarkedApproachBeforeUncertainWalk(t *testing.T) {
	b, checks := discoveryFixture(t, 1)
	source := b.planner.markings.(roadSample)
	way := b.road.Route.Legs[0].Edges[0].WayID
	source.AccessMarkings = &tableFake{areas: map[int64]bool{way: true}}
	b.planner.markings = source
	checks.Walk = singleWalk(func(context.Context, corridor.Zone, StoppingPosition) (AccessValidation, error) {
		return AccessValidation{}, errors.New("marked approach reached walking validation")
	})
	got, err := b.ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 1 || got[0].Candidate().Class() != AccessExcluded {
		t.Fatalf("marked approach: %v, %v", got, err)
	}
}

func TestReviewWalkingGate(t *testing.T) {
	for _, tc := range []string{"priced", "uncertain", "excluded", "unchecked"} {
		t.Run(tc, func(t *testing.T) {
			b, checks := discoveryFixture(t, 1)
			switch tc {
			case "uncertain":
				checks.Walk = singleWalk(uncertainReviewWalk)
			case "excluded":
				checks.Walk = singleWalk(func(context.Context, corridor.Zone, StoppingPosition) (AccessValidation, error) {
					return AccessValidation{Class: AccessExcluded}, nil
				})
			case "unchecked":
				b.road.resolve = func(context.Context, StoppingPosition) (*DrivingStop, error) { return nil, nil }
			}
			got, err := b.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 {
				t.Fatal(got, err)
			}
			c := got[0].Candidate()
			want := ReviewUse(0)
			switch tc {
			case "priced":
				want = ReviewReplacement
			case "uncertain":
				want = ReviewReserve
				if !c.Uncertainty().IncompleteProfile {
					t.Fatal("lost walk uncertainty")
				}
			}
			_, priced := c.Estimate()
			_, located := c.Position()
			if priced != (want == ReviewReplacement) || located != priced {
				t.Fatalf("unexpected estimate or location: %+v", c)
			}
			if want == 0 {
				if c.reviewPosition != (StoppingPosition{}) {
					t.Fatal("retained unchecked or excluded stop")
				}
			} else if c.reviewPosition.At != shops || !c.Uncertainty().StoppingUnverified {
				t.Fatalf("lost checked stop or warning: %+v", c)
			}
			for _, use := range []ReviewUse{ReviewReplacement, ReviewReserve} {
				offer, err := b.CheckReviewAccess(t.Context(), got[0], use)
				if err != nil || (offer == OfferEligible) != (want == use) {
					t.Fatalf("use %v: %v, %v", use, offer, err)
				}
			}
		})
	}
}

func TestReviewLiveOfferCheckedOnce(t *testing.T) {
	b, checks := discoveryFixture(t, 1)
	checks.road = publishedRoad(b.planner.markings.(stoppingWays), b.load)
	selection := b.roadOffers()
	calls := 0
	checks.selectOffer = func(ctx context.Context, pos StoppingPosition, car *DrivingStop) (StopOffer, error) {
		calls++
		return selection.selectOffer(ctx, pos, car)
	}
	got, err := b.Promotion().ClassifyAccess(t.Context(), checks)
	if err != nil || len(got) != 1 || got[0].Class() != AccessParkAndWalk || calls != 1 {
		t.Fatalf("offer checks %d, classification %v, %v", calls, got, err)
	}
}
