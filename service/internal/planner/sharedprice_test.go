package planner

import (
	"bytes"
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// Synthetic components scale with the session. No manoeuvre defaults.
func testTimings(_ context.Context, _ corridor.Zone, _ StoppingPosition, _ StoppingRoad, class AccessClass) (StopComponents, error) {
	d := takeoverTime(nil, false)
	c := StopComponents{Slowdown: d, Rejoin: d, Buffer: d}
	if class == AccessParkAndWalk {
		c.ParkAndWalk = &WalkComponents{ExitAndLock: d, UnlockAndEnter: d}
	}
	return c, nil
}

func TestSharedWalkPricing(t *testing.T) {
	t.Parallel()
	player := stopPlayer(t, "17", 101)
	for _, reverse := range []bool{false, true} {
		b, checks := chainFixture(t, 2)
		if reverse {
			slices.Reverse(b.road.Zones)
		}
		d := testDirectTolerance(t).metres
		// The farther zone's validated path consists of the same two
		// segments used to visit both zones.
		segment := WalkSegment{Metres: d, RiseMetres: new(float64)}
		approach := WalkSegment{Metres: d * 3, RiseMetres: new(float64)}
		checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
			v := supportedAccess(z, pos, AccessParkAndWalk)
			v.Connection.Profile = []WalkSegment{approach}
			if z.ID == 2 {
				v.Connection.Profile = append(v.Connection.Profile, segment)
			}
			return v, nil
		})
		allow := false
		between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
			link := verifiedLink(a, z)
			link.BarrierFree = allow
			link.Profile = []WalkSegment{segment}
			return link, nil
		}
		evaluate := WalkingRecommendations(checks, between, testTimings, player, true)
		price := func() []Stop {
			t.Helper()
			candidates, err := evaluate(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			stops, err := b.admittedStops(candidates)
			if err != nil {
				t.Fatal(err)
			}
			return stops
		}
		separate := price()
		if len(separate) != 2 {
			t.Fatal("barrier should retain both individual stops")
		}
		var far Stop
		for _, s := range separate {
			if s.Zone == 2 {
				far = s
			}
		}
		roundTrip, ok := checks.Walking.roundTrip([]WalkSegment{approach, segment})
		if !ok || far.walk.RoundTrip != roundTrip {
			t.Fatal("single walk did not return to car")
		}
		allow = true
		shared := price()
		if len(shared) != 1 || shared[0].Time >= separate[0].Time+separate[1].Time || shared[0].Time-far.Time != takeoverTime(player, true) || shared[0].walk != far.walk {
			t.Fatalf("shared %+v, separate %+v", shared, separate)
		}
		alt := Alternative{Journey: b.road.Route, Base: b.road.Route, Stops: shared}
		if added, err := alt.AdditionalTime(); err != nil || added != shared[0].Time {
			t.Fatalf("charged %v: %v", added, err)
		}
		if !slices.Equal(alt.Captured(), []int32{1, 2}) {
			t.Fatal("lost capture")
		}
		worth, err := alt.TurfValue(func(id int32) (float64, error) { return float64(id), nil })
		if err != nil || worth != 3 {
			t.Fatalf("value %v, %v", worth, err)
		}
		var buf bytes.Buffer
		view := RecommendationView{Show: WriteStopNotices(&buf)}
		if err := view.showOffers(t.Context(), []Alternative{alt}, ""); err != nil || !bytes.Contains(buf.Bytes(), []byte(`"additionalZones":[`)) {
			t.Fatalf("lost shared visit: %s %v", buf.String(), err)
		}
	}
}

// The path bends. Zone 2 is closer to 1 by coordinates, but the
// routed walk to 2 passes through 3. Test price, not visit order.
func TestSharedWalkIntermediateCaptureDoesNotBacktrack(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 3)
	d := testDirectTolerance(t).metres
	flat := func(metres float64) WalkSegment {
		return WalkSegment{Metres: metres, RiseMetres: new(float64)}
	}
	path := []WalkSegment{flat(3 * d), flat(3 * d), flat(2 * d)}
	index := map[int32]int{1: 1, 3: 2, 2: 3}
	blockOnward := false
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Connection.Profile = path[:index[z.ID]]
		return v, nil
	})
	between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		leg := verifiedLink(a, z)
		i, j := index[a.ID], index[z.ID]
		if blockOnward && a.ID == 3 && z.ID == 2 {
			leg.BarrierFree = false
		}
		leg.Profile = slices.Clone(path[min(i, j):max(i, j)])
		if i > j {
			slices.Reverse(leg.Profile)
		}
		return leg, nil
	}
	evaluate := WalkingRecommendations(checks, between, testTimings, nil, false)
	price := func(count int) Stop {
		road := *b.road
		road.Zones = road.Zones[:count]
		base := b
		base.road = &road
		candidates, err := evaluate(t.Context(), base)
		if err != nil {
			t.Fatal(err)
		}
		stops, err := base.admittedStops(candidates)
		if err != nil || len(stops) != 1 || len(stops[0].ZoneIDs()) != count {
			t.Fatalf("want one walk for %d zones, got %+v, %v", count, stops, err)
		}
		return stops[0]
	}
	before, after := price(2), price(3)
	if after.walk != before.walk || after.Time-before.Time != takeoverTime(nil, false) {
		t.Fatalf("walk %v -> %v, price %v -> %v", before.walk.RoundTrip, after.walk.RoundTrip, before.Time, after.Time)
	}
	blockOnward = true
	if alternate := price(3); alternate.walk.RoundTrip <= before.walk.RoundTrip {
		t.Fatal("used the shorter insertion despite a blocked onward leg")
	}
}

func TestSharedWalkComparesAllValidatedExtensions(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 4)
	d := testDirectTolerance(t).metres
	flat := func(metres float64) WalkSegment {
		return WalkSegment{Metres: metres, RiseMetres: new(float64)}
	}
	path := []WalkSegment{flat(3 * d), flat(4 * d), flat(2 * d), flat(2 * d)}
	index := map[int32]int{1: 1, 4: 2, 3: 3, 2: 4}
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Connection.Profile = path[:index[z.ID]]
		return v, nil
	})
	for _, missing := range []bool{false, true} {
		price := func(ids ...int32) Stop {
			t.Helper()
			road := *b.road
			road.Zones = nil
			for _, id := range ids {
				road.Zones = append(road.Zones, b.road.Zones[id-1])
			}
			base := b
			base.road = &road
			seen := map[[2]int32]bool{}
			between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
				key := [2]int32{a.ID, z.ID}
				if seen[key] {
					t.Fatalf("repeated directed leg %v", key)
				}
				seen[key] = true
				leg := verifiedLink(a, z)
				i, j := index[a.ID], index[z.ID]
				leg.Profile = slices.Clone(path[min(i, j):max(i, j)])
				if i > j {
					slices.Reverse(leg.Profile)
				}
				if min(a.ID, z.ID) == 1 && max(a.ID, z.ID) == 3 {
					leg.Profile = []WalkSegment{flat(11 * d)}
					leg.BarrierFree = !missing
				}
				return leg, nil
			}
			candidates, err := WalkingRecommendations(checks, between, testTimings, nil, false)(t.Context(), base)
			if err != nil {
				t.Fatal(err)
			}
			stops, err := base.admittedStops(candidates)
			if err != nil || len(stops) != 1 || len(stops[0].ZoneIDs()) != len(ids) {
				t.Fatalf("expected one walk for %v, got %+v %v", ids, stops, err)
			}
			return stops[0]
		}
		before := price(4, 2, 1)
		for _, after := range []Stop{price(4, 3, 2, 1), price(1, 2, 3, 4)} {
			if after.walk != before.walk || after.Time-before.Time != takeoverTime(nil, false) {
				t.Fatalf("walk %v -> %v, price %v -> %v", before.walk.RoundTrip, after.walk.RoundTrip, before.Time, after.Time)
			}
		}
	}
}

func TestSharedWalkReachesTheOfferAsOneStop(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 3)
	p, req := presentationFixture(t, nil, b.road.Zones, nil)
	setTestCap(t, p, len(b.road.Zones))
	p.direct, p.stopping = testDirectTolerance(t), testRoadPolicy(t)
	req.AdditionalTimeLimit = testLimit(t, strconv.FormatInt(math.MaxInt64/int64(time.Second), 10))
	evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		return verifiedLink(a, z), nil
	}, testTimings, nil, false)
	var scored []int32
	value := func(id int32) (float64, error) {
		scored = append(scored, id)
		return float64(id), nil
	}
	var shown []int32
	err := p.PresentRecommendations(t.Context(), req, nil, evaluate, value, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, offer := range offers {
			if len(offer.Stops) > 1 {
				t.Fatal("shared visit split")
			}
			for _, stop := range offer.Stops {
				shown = append(shown, stop.ZoneIDs()...)
			}
		}
		return nil
	}})
	slices.Sort(shown)
	want := []int32{1, 2, 3}
	if err != nil || !slices.Equal(scored, want) || !slices.Equal(shown, want) {
		t.Fatalf("scored %v, shown %v, err %v", scored, shown, err)
	}
}

func TestSharedWalkRejectsDuplicateCapturesAndUnhelpfulDetours(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	var circuitous bool
	evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) {
		link := verifiedLink(a, z)
		if circuitous {
			link.Profile[0].Metres = wgs84SemiMajorAxisMetres
		}
		return link, nil
	}, testTimings, nil, false)
	shared, err := evaluate(t.Context(), b)
	if err != nil || len(shared) != 1 {
		t.Fatal("expected one shared stop", err)
	}
	circuitous = true
	singles, err := evaluate(t.Context(), b)
	if err != nil || len(singles) != 2 {
		t.Fatal("expected separate stops on a circuitous link", err)
	}
	if _, err := b.admittedStops(append(shared, singles[1])); err == nil {
		t.Fatal("admitted a zone already captured on a shared walk")
	}
}

func TestSharedWalkOverflow(t *testing.T) {
	t.Parallel()
	b, checks := chainFixture(t, 2)
	between := func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) { return verifiedLink(a, z), nil }
	groups, err := b.FormWalkingStops(t.Context(), checks, between)
	if err != nil || len(groups) != 1 {
		t.Fatal(err)
	}
	groups[0].walk.RoundTrip = math.MaxInt64
	if _, err := groups[0].priced(takeoverTime(nil, false)); !errors.Is(err, ErrDurationOverflow) {
		t.Fatalf("overflow: %v", err)
	}
}
