package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

// Routes arrive in provider order, with the quickest drive in the middle.
// The selector sees the geometry of each particular road, not just its ends.
func baselineBatch() routeBatch {
	return routeBatch{&network{}, func(from, to Point) []Route {
		var routes []Route
		for i, minutes := range []time.Duration{12, 8, 10} {
			pivot := Point{Latitude: 57.01 + float64(i)/100, Longitude: 11.05}
			edge := Edge{WayID: int64(i + 1), Shape: []Point{from, pivot, to}}
			routes = append(routes, Route{Edges: []Edge{edge}, Duration: minutes * time.Minute})
		}
		return routes
	}}
}

func TestAlternativesBuildOnEveryRoad(t *testing.T) {
	t.Parallel()
	p := plannerOn(t, baselineBatch(), &tableFake{})
	req := Request{Origin: home, Destination: shops}
	var scratch [1]Stop
	got, err := p.Alternatives(t.Context(), req, func(_ context.Context, base Journey) ([]Stop, error) {
		leg := base.Legs[0]
		stop, err := PriceStop(leg.Shape[1], int32(leg.Edges[0].WayID), StopComponents{
			Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second,
		}, nil, false)
		scratch[0] = stop
		return scratch[:], err
	})
	if err != nil || len(got) != 3 {
		t.Fatalf("got %d alternatives, want all road bases: %v", len(got), err)
	}
	for i, minutes := range []time.Duration{12, 8, 10} {
		a := got[i]
		if !slices.Equal(a.Captured(), []int32{int32(i + 1)}) || a.Stops[0].At != a.Base.Legs[0].Shape[1] ||
			a.Base.DrivingTime() != minutes*time.Minute || !a.Base.same(a.Journey) || !a.Journey.ZoneDataStale {
			t.Errorf("alternative %d lost its road, timing or capture: %+v", i, a)
		}
		if added, err := a.AdditionalTime(); err != nil || added != a.Stops[0].Time {
			t.Errorf("own-base cost %v, %v", added, err)
		}
	}
}

func TestAlternativesKeepPlainReferenceAndWaypoints(t *testing.T) {
	t.Parallel()
	p := plannerOn(t, baselineBatch(), &tableFake{})
	req := Request{Origin: home, Intermediates: []Point{shops, home}, Destination: shops}
	got, err := p.Alternatives(t.Context(), req, func(_ context.Context, base Journey) ([]Stop, error) {
		// The second choice for the first leg has no eligible stop.
		if base.Legs[0].Edges[0].WayID == 2 {
			return nil, nil
		}
		return []Stop{{At: base.Legs[1].Shape[1], Zone: 5, Time: time.Minute}}, nil
	})
	if err != nil || len(got) != 8 {
		t.Fatalf("got %d alternatives, err %v", len(got), err)
	}
	for _, a := range got {
		if !slices.Equal(a.Journey.Locations, []Point{home, shops, home, shops}) || len(a.Journey.Legs) != 3 {
			t.Fatalf("changed mandatory locations: %+v", a)
		}
		if (a.Base.Legs[0].Edges[0].WayID == 2) != (len(a.Stops) == 0) {
			t.Fatalf("wrong plain route: %+v", a)
		}
	}
}

func TestAlternativesRejectPartialResults(t *testing.T) {
	t.Parallel()
	failed := errors.New("stop source failed")
	for _, tc := range []struct {
		name       string
		stops      []Stop
		fail, want error
	}{
		{"off route", []Stop{{At: Point{}, Zone: 4, Time: time.Minute}}, nil, ErrStopNotOnRoute},
		{"out of order", []Stop{{At: shops, Zone: 4, Time: time.Minute}, {At: home, Zone: 5, Time: time.Minute}}, nil, ErrStopNotOnRoute},
		{"unpriced", []Stop{{At: shops, Zone: 4}}, nil, ErrUnpricedStop},
		{"duration overflow", []Stop{{At: shops, Zone: 4, Time: math.MaxInt64}}, nil, ErrDurationOverflow},
		{"source", nil, failed, failed},
		{"canceled", nil, nil, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			p := plannerOn(t, baselineBatch(), &tableFake{})
			calls := 0
			got, err := p.Alternatives(ctx, Request{Origin: home, Destination: shops}, func(_ context.Context, _ Journey) ([]Stop, error) {
				calls++
				if calls == 1 {
					return nil, nil
				}
				if tc.want == context.Canceled {
					cancel()
				}
				return tc.stops, tc.fail
			})
			if !errors.Is(err, tc.want) || len(got) != 0 || calls != 2 {
				t.Fatalf("got %d after %d calls: %v", len(got), calls, err)
			}
		})
	}
}

func TestAlternativesRejectLoadChangeDuringSelection(t *testing.T) {
	t.Parallel()
	m := &reloadAtCheck{current: AccessLoad{ID: 1, SHA256: testExtract}}
	p, err := New(baselineBatch(), copyHeld, m, clearAccess{}, endsAnywhere)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Alternatives(t.Context(), Request{Origin: home, Destination: shops}, func(context.Context, Journey) ([]Stop, error) {
		m.current.ID++
		return nil, nil
	})
	if len(got) != 0 || !errors.Is(err, ErrExtractMismatch) {
		t.Fatalf("returned %d after reload: %v", len(got), err)
	}
}

func TestAlternativesIncludeFastestCombination(t *testing.T) {
	t.Parallel()
	p := plannerOn(t, baselineBatch(), &tableFake{})
	got, err := p.Alternatives(t.Context(), Request{Origin: home, Intermediates: []Point{shops}, Destination: home}, func(_ context.Context, base Journey) ([]Stop, error) {
		return []Stop{{At: base.Legs[0].Shape[1], Zone: 11, Time: time.Minute}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fastest := 0
	for _, a := range got {
		if a.Base.DrivingTime() == 16*time.Minute {
			fastest++
		}
	}
	if fastest != 1 || len(got) < 2 {
		t.Fatalf("built on the quickest combination %d times in %d routes", fastest, len(got))
	}
}

func TestAlternativesPreserveWarningEvidence(t *testing.T) {
	t.Parallel()
	m := &tableFake{barriers: barrierOn(9)}
	n := &network{table: m, connections: [][]int64{{1, 9, 2}}}
	p := plannerOn(t, n, m, AvoidUpTo(3))
	got, err := p.Alternatives(t.Context(), Request{Origin: home, Destination: shops}, func(_ context.Context, base Journey) ([]Stop, error) {
		// Mutating the input cannot alter the accepted route or its warnings.
		base.Locations[0] = Point{}
		leg := &base.Legs[0]
		leg.Shape[0] = Point{}
		leg.Edges[0].Shape[0] = Point{}
		leg.Edges[0].WayID = 0
		leg.Warned = false
		leg.Marked[0].OSMID = 0
		return nil, nil
	})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %d, err %v", len(got), err)
	}
	for _, j := range []Journey{got[0].Base, got[0].Journey} {
		l := j.Legs[0]
		if j.Locations[0] != home || l.Shape[0] != home || l.Edges[0].Shape[0] != home || l.Edges[0].WayID != 1 ||
			!l.Warned || len(l.Marked) != 1 || l.Marked[0].OSMID != 50 {
			t.Fatalf("lost checked route: %+v", j)
		}
	}
}

func TestAlternativesRequireCheckedDrive(t *testing.T) {
	t.Parallel()
	m := &tableFake{barriers: barrierOn(9)}
	n := &network{table: m, connections: [][]int64{{1, 9, 2}}}
	p := plannerOn(t, n, m)
	got, err := p.Alternatives(t.Context(), Request{Origin: home, Destination: shops}, func(context.Context, Journey) ([]Stop, error) {
		t.Fatal("attempted to build on a refused route")
		return nil, nil
	})
	if !errors.Is(err, ErrCrossesMarking) || len(got) != 0 {
		t.Fatalf("got %d, err %v", len(got), err)
	}
}
