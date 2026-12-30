package planner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func exhaustPriced(t *testing.T, z *ZoneReview) (*ZoneReview, int32) {
	t.Helper()
	first, x := rejectZone(t, z, 2)
	second, y := rejectZone(t, first, x)
	if first.reserve != 0 || second.reserve != 0 || y == 0 {
		t.Fatal("reserve competed with priced replacements")
	}
	return second, y
}

func TestReviewReserveFallback(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration time.Duration
		want     int32
	}{
		{"equal", 42 * time.Second, 6},
		{"over", 42*time.Second + 1, 0},
		{"disabled", 0, 0},
		{"excluded", 42 * time.Second, 0},
		{"incomplete", 42 * time.Second, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := reserveCheckOffer
			if tc.name == "incomplete" {
				fixture = zoneReviewOffer
			}
			a, _ := fixture(t)
			initial := NewZoneReview(a)
			if tc.duration > 0 {
				initial = NewZoneReviewWithBound(a, reserveCheckBound(t, tc.duration))
			}
			z, id := exhaustPriced(t, initial)
			if tc.name == "excluded" {
				z.selected.excluded[6] = true
			}
			road := z.index.base.road
			resolve := road.resolve
			calls := 0
			road.resolve = func(ctx context.Context, p StoppingPosition) (*DrivingStop, error) { calls++; return resolve(ctx, p) }
			next, suggested := rejectZone(t, z, id)
			wantCalls := 3
			if tc.want != 0 {
				wantCalls++
			}
			if suggested != 0 || next.reserve != tc.want || calls != wantCalls {
				t.Fatalf("suggested %d reserve %d checks %d", suggested, next.reserve, calls)
			}
			checkZoneReport(t, next, 95*time.Second, 1, 5)
			checkZoneReport(t, z, 130*time.Second, 1, id, 5)
			checkZoneReport(t, initial, 125*time.Second, 1, 2, 5)
			restored, _, err := next.Undo(t.Context())
			if err != nil || restored.reserve != 0 {
				t.Fatalf("undo: %v", err)
			}
			retry, _ := rejectZone(t, restored, id)
			if retry.reserve != tc.want {
				t.Fatalf("after undo: %d", retry.reserve)
			}
		})
	}
}

func TestReviewReserveFallbackOrder(t *testing.T) {
	// Classify both visits independently so each has its own reviewed screen and walk.
	a, source := reserveWithChecks(t, func(r *reviewIndex, checks *AccessChecks) {
		zone := r.candidates[6].candidate.zone
		zone.ID = 7
		r.base.road.Zones = append(r.base.road.Zones, zone)
		store := r.base.planner.zones.(*promotionCopy)
		store.sets[1] = append(store.sets[1], zone)
		target := r.terms.zones[6]
		target.ID = 7
		r.terms.zones[7] = target
		checks.Excluded = func(_ context.Context, z corridor.Zone, _ StoppingPosition) (bool, error) {
			return z.ID != 6 && z.ID != 7, nil
		}
	})
	a.review.order = append([]int32{7}, a.review.order...)
	z, id := exhaustPriced(t, NewZoneReviewWithBound(a, reserveCheckBound(t, 42*time.Second)))
	next, _ := rejectZone(t, z, id)
	if got, err := next.RecheckReserve(t.Context()); got != 7 || err != nil {
		t.Fatalf("first: %d %v", got, err)
	}
	road := z.index.base.road
	resolve := road.resolve
	calls := 0
	road.resolve = func(ctx context.Context, p StoppingPosition) (*DrivingStop, error) {
		calls++
		if calls == 4 {
			return nil, nil
		}
		return resolve(ctx, p)
	}
	if got, err := next.RecheckReserve(t.Context()); got != 0 || err != nil {
		t.Fatalf("lost visit: %d %v", got, err)
	}
	calls = 0
	retry, _ := rejectZone(t, z, id)
	if retry.reserve != 6 || calls != 5 {
		t.Fatalf("fallback %d after %d checks", retry.reserve, calls)
	}
	source.current.ID++
	if got, err := retry.RecheckReserve(t.Context()); got != 0 || !errors.Is(err, ErrReviewStale) {
		t.Fatalf("reload: %d %v", got, err)
	}
}

func TestReviewReserveFallbackErrors(t *testing.T) {
	for _, want := range []error{context.Canceled, ErrReviewStale} {
		t.Run(want.Error(), func(t *testing.T) {
			a, source := reserveCheckOffer(t)
			z, id := exhaustPriced(t, NewZoneReviewWithBound(a, reserveCheckBound(t, 42*time.Second)))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			road := z.index.base.road
			resolve := road.resolve
			calls := 0
			road.resolve = func(ctx context.Context, p StoppingPosition) (*DrivingStop, error) {
				calls++
				if calls == 4 {
					if want == context.Canceled {
						cancel()
					} else {
						source.current.ID++
					}
				}
				return resolve(ctx, p)
			}
			if next, _, err := z.Reject(ctx, id); next != nil || !errors.Is(err, want) {
				t.Fatalf("successor %v error %v", next != nil, err)
			}
		})
	}
}
