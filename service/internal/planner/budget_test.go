package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

func testMultiplier(t *testing.T, value string) CeilingMultiplier {
	t.Helper()
	m, err := ParseCeilingMultiplier(value, "planner test")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func testLimit(t *testing.T, seconds string) TimeLimit {
	t.Helper()
	limit, err := ParseTimeLimit(seconds)
	if err != nil {
		t.Fatal(err)
	}
	return limit
}

func TestAssessBothBoundsOnEveryRoad(t *testing.T) {
	t.Parallel()
	// Stop time exactly fills the stated allowance on the quickest road.
	stop := time.Duration(137) * time.Second
	req := Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, "137")}
	p := plannerOn(t, baselineBatch(), &tableFake{}, WithCeilingMultiplier(testMultiplier(t, MaxCeilingMultiplier)))
	got, err := p.AssessAlternatives(t.Context(), req, func(_ context.Context, base Journey) ([]Stop, error) {
		return []Stop{{At: base.Legs[0].Shape[1], Zone: 7, Time: stop}}, nil
	})
	if err != nil || len(got) != 3 {
		t.Fatalf("assessed %d routes: %v", len(got), err)
	}
	fast := got[1]
	if !fast.WithinLimit || !fast.WithinCeiling || fast.RoadDeviation != 0 || fast.Total != stop || fast.TurfTime != stop {
		t.Fatalf("fastest assessment %+v", fast)
	}
	for _, slow := range []TimeAssessment{got[0], got[2]} {
		if slow.WithinLimit || slow.WithinCeiling || slow.RoadDeviation <= 0 || slow.TurfTime != fast.TurfTime || slow.Total <= fast.Total || slow.RoadDeviation != slow.Total-slow.TurfTime {
			t.Errorf("wrong road cost or decision %+v", slow)
		}
	}
}

func TestBudgetIndependentOfDriveAndExactAtBoundary(t *testing.T) {
	t.Parallel()
	// An explicitly stricter deployment. Keep the fractional edge exact.
	limit := testLimit(t, "100.000000001")
	b, err := newTimeBudget(limit, testMultiplier(t, "1.01"))
	if err != nil {
		t.Fatal(err)
	}
	for _, drive := range []time.Duration{time.Minute, time.Hour} {
		for _, tc := range []struct {
			cost            time.Duration
			within, allowed bool
		}{
			{100*time.Second + time.Nanosecond, true, true},
			{100*time.Second + 2*time.Nanosecond, false, true},
			{101*time.Second + time.Nanosecond, false, true},
			{101*time.Second + 2*time.Nanosecond, false, false},
		} {
			routes := tradeoffRoutes(t, tc.cost)
			routes[0].Base.Legs[0].Duration = drive
			got, err := b.assess(t.Context(), routes)
			if err != nil || len(got) != 1 || got[0].WithinLimit != tc.within || got[0].WithinCeiling != tc.allowed {
				t.Fatalf("drive %v cost %v: got %+v, %v", drive, tc.cost, got, err)
			}
		}
	}
}

func TestAssessChecksWholeJourneyBeforeCuration(t *testing.T) {
	t.Parallel()
	// Each leg's variation is affordable by itself.
	b, err := newTimeBudget(testLimit(t, "73"), testMultiplier(t, MaxCeilingMultiplier))
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Origin: home, Intermediates: []Point{shops}, Destination: home}
	base := plannedThrough(t, &fakeRouting{shape: func(from, to Point) []Point { return []Point{from, to} }}, req)
	for i := range base.Legs {
		base.Legs[i].Duration = time.Minute
	}
	slow := base
	slow.Legs = slices.Clone(base.Legs)
	for i := range slow.Legs {
		slow.Legs[i].Duration += time.Minute
	}
	got, err := b.assess(t.Context(), []Alternative{{Base: slow, Journey: slow}, {Base: base, Journey: base}})
	if err != nil || len(got) != 2 || got[0].WithinLimit || got[0].WithinCeiling || got[0].TurfTime != 0 || !got[1].WithinCeiling {
		t.Fatalf("plain roads: %+v, %v", got, err)
	}
}

func TestAssessKeepsSignedCost(t *testing.T) {
	t.Parallel()
	b, err := newTimeBudget(testLimit(t, "37"), testMultiplier(t, MaxCeilingMultiplier))
	if err != nil {
		t.Fatal(err)
	}
	routes := tradeoffRoutes(t, time.Second, time.Second)
	routes[0].Base.Legs[0].Duration = time.Minute
	routes[1].Base.Legs[0].Duration = time.Hour
	routes[1].Journey.Legs = slices.Clone(routes[1].Base.Legs)
	routes[1].Journey.Legs[0].Duration = time.Second
	got, err := b.assess(t.Context(), routes)
	if err != nil || len(got) != 2 || got[1].TurfTime >= 0 || got[1].Total >= 0 || !got[1].WithinLimit || !got[1].WithinCeiling {
		t.Fatalf("signed cost lost: %+v, %v", got, err)
	}
}

func TestAssessRejectsInvalidInputs(t *testing.T) {
	t.Parallel()
	req := Request{Origin: home, Destination: shops}
	p := plannerOn(t, baselineBatch(), &tableFake{}, WithCeilingMultiplier(testMultiplier(t, MaxCeilingMultiplier)))
	never := func(context.Context, Journey) ([]Stop, error) {
		t.Fatal("selector ran without bounds")
		return nil, nil
	}
	if got, err := p.AssessAlternatives(t.Context(), req, never); err == nil || got != nil {
		t.Fatal("accepted missing limit")
	}
	req.AdditionalTimeLimit = testLimit(t, "47")
	if got, err := plannerOn(t, baselineBatch(), &tableFake{}).AssessAlternatives(t.Context(), req, never); err == nil || got != nil {
		t.Fatal("accepted missing policy")
	}
	b, err := newTimeBudget(req.AdditionalTimeLimit, p.ceiling)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		want    error
		breakIt func(*Alternative)
	}{
		{ErrNotCorresponding, func(a *Alternative) { a.Base.Locations = nil }},
		{ErrUnpricedStop, func(a *Alternative) { a.Stops[0].Time = 0 }},
		{ErrDurationOverflow, func(a *Alternative) { a.Stops = append(a.Stops, Stop{Time: math.MaxInt64}) }},
	} {
		routes := tradeoffRoutes(t, time.Second, time.Second)
		tc.breakIt(&routes[1])
		if got, err := b.assess(t.Context(), routes); !errors.Is(err, tc.want) || got != nil {
			t.Errorf("want %v, got %+v, %v", tc.want, got, err)
		}
	}
}

func TestBudgetDoesNotCapOrRoundInput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		seconds string
		cost    time.Duration
		fits    bool
	}{
		{"999999999999999999999999999999", math.MaxInt64, true},
		{"0.00000000001", time.Nanosecond, false},
		{"0.000000001", time.Nanosecond, true},
	} {
		b, err := newTimeBudget(testLimit(t, tc.seconds), testMultiplier(t, "1"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := b.assess(t.Context(), tradeoffRoutes(t, tc.cost))
		if err != nil || len(got) != 1 || got[0].WithinLimit != tc.fits || got[0].WithinCeiling != tc.fits {
			t.Errorf("limit %q, cost %v: got %+v, %v", tc.seconds, tc.cost, got, err)
		}
	}
}
