package planner

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func terrainLimits(t *testing.T, distance, gain, gradient float64) WalkingLimit {
	t.Helper()
	l, err := NewWalkingLimit(distance)
	if err != nil {
		t.Fatal(err)
	}
	l, err = l.WithMaximumGain(gain)
	if err != nil {
		t.Fatal(err)
	}
	l, err = l.WithMaximumGradient(gradient)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestTerrainLimitsRecheckTheEntireOutAndBack(t *testing.T) {
	t.Parallel()
	d := testDirectTolerance(t).metres
	segment := func(rise float64) []WalkSegment {
		return []WalkSegment{{Metres: d, RiseMetres: &rise}}
	}
	link := &AccessConnection{
		ToFootway: &FootwayConnection{Profile: segment(d / 2)},
		Profile:   segment(0),
		Unmapped:  &FinalApproach{Profile: segment(-d)},
	}
	walk := fixtureWalking(t).measure(link)
	stop := Stop{access: AccessParkAndWalk, walk: walk}
	gain, grade := d/2+d, d/d
	for _, tc := range []struct {
		name        string
		gain, grade float64
		want        int
	}{
		{"inclusive", gain, grade, 1},
		{"return ascent", math.Nextafter(gain, 0), grade, 0},
		{"steepest section", gain, math.Nextafter(grade, 0), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limits := terrainLimits(t, walk.OutboundMetres, tc.gain, tc.grade)
			got, err := limits.admit([]Stop{stop})
			if err != nil || len(got) != tc.want {
				t.Fatalf("admitted %d, want %d, err=%v", len(got), tc.want, err)
			}
		})
	}
}

func TestWalkingBoundBeforeValue(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	target := northBy(tol.metres * 2)(shops)
	zone := func(id int32) []corridor.Zone {
		return []corridor.Zone{{ID: id, Latitude: target.Latitude, Longitude: target.Longitude}}
	}
	// Walks are on different roads. The longer eligible walk uses the
	// quickest road, and wins on both total cost and Turf value.
	p, req := presentationFixture(t, zone(7), zone(8), zone(9))
	p.stopping = testRoadPolicy(t)
	p.direct = tol
	d := endDistance(shops, target)
	lengths := map[int32]float64{7: math.Nextafter(d+d, math.Inf(1)), 8: d + d, 9: d}
	bound, err := NewWalkingLimit(lengths[8])
	if err != nil {
		t.Fatal(err)
	}
	req.MaximumWalk = bound
	req.AdditionalTimeLimit = testLimit(t, "1800")
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk, 8: AccessParkAndWalk, 9: AccessParkAndWalk})
	checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		v := supportedAccess(z, pos, AccessParkAndWalk)
		v.Connection.Profile = []WalkSegment{{Metres: lengths[z.ID], RiseMetres: new(float64)}}
		return v, nil
	})
	checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, _ AccessClass) (Stop, error) {
		if z.ID == 7 {
			t.Fatal("priced beyond maximum")
		}
		return Stop{Zone: z.ID, At: pos.At, Time: time.Second}, nil
	}
	evaluate := func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		return b.ClassifyAccess(ctx, checks)
	}
	valued := map[int32]bool{}
	value := func(id int32) (float64, error) {
		valued[id] = true
		if id == 8 {
			return 2, nil
		}
		return 1, nil
	}
	var shown []int32
	err = p.PresentRecommendations(t.Context(), req, nil, evaluate, value, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, a := range offers {
			for _, s := range a.Stops {
				shown = append(shown, s.Zone)
			}
		}
		return nil
	}})
	if err != nil || valued[7] || !valued[8] || !valued[9] || len(shown) != 1 || shown[0] != 8 {
		t.Fatalf("valued %v, offered %v, err %v", valued, shown, err)
	}
}

func TestWalkingLimitIsOptionalAndInclusive(t *testing.T) {
	t.Parallel()
	for _, v := range []float64{-1, math.Inf(1), math.NaN()} {
		if _, err := (WalkingLimit{}).WithMaximumGradient(v); err == nil {
			t.Fatalf("accepted gradient %v", v)
		}
		if _, err := (WalkingLimit{}).WithMaximumGain(v); err == nil {
			t.Fatalf("accepted gain %v", v)
		}
		if _, err := NewWalkingLimit(v); err == nil {
			t.Fatalf("accepted %v", v)
		}
	}
	zero, err := NewWalkingLimit(0)
	walk := WalkMeasurement{OutboundMetres: testDirectTolerance(t).metres, RoundTrip: time.Second}
	if err != nil || zero.permits(walk) || !(WalkingLimit{}).permits(walk) {
		t.Fatal("explicit zero confused with absence")
	}
	for _, with := range []func(float64) (WalkingLimit, error){WalkingLimit{}.WithMaximumGain, WalkingLimit{}.WithMaximumGradient} {
		flat, err := with(0)
		if err != nil || !flat.permits(walk) {
			t.Fatal("zero terrain tolerance must allow level paths")
		}
		if _, err := flat.admit([]Stop{{Time: time.Second}}); err == nil {
			t.Fatal("terrain limit accepted an unclassified stop")
		}
	}
}

func TestWalkingLimitRechecksOnRouteStops(t *testing.T) {
	t.Parallel()
	p, req := presentationFixture(t, nil, nil, nil)
	limit, err := NewWalkingLimit(0)
	if err != nil {
		t.Fatal(err)
	}
	req.MaximumWalk = limit
	direct, err := PriceStop(shops, 7, StopComponents{Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	previous := Stop{Zone: 8, At: shops, Time: time.Minute, access: AccessParkAndWalk, walk: WalkMeasurement{OutboundMetres: testDirectTolerance(t).metres, RoundTrip: time.Second}}
	results, err := p.Alternatives(t.Context(), req, func(context.Context, Journey) ([]Stop, error) { return []Stop{direct, previous}, nil })
	if err != nil || len(results) == 0 {
		t.Fatal(err)
	}
	for _, a := range results {
		if len(a.Stops) != 1 || a.Stops[0] != direct {
			t.Fatalf("expected direct only: %+v", a.Stops)
		}
	}
	if _, err := limit.admit([]Stop{{Zone: 8, At: shops, Time: time.Minute}}); err == nil {
		t.Fatal("unverified stop accepted")
	}
}
