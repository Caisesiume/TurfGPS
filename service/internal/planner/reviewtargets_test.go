package planner

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (c *promotionCopy) ReviewTargetsCurrent(ctx context.Context, targets []MapZone) (bool, error) {
	for _, z := range targets {
		found := false
		for _, set := range c.sets {
			for _, current := range set {
				if current.ID != z.ID {
					continue
				}
				if current.Name != z.Name || current.Latitude != z.Point.Latitude || current.Longitude != z.Point.Longitude {
					return false, nil
				}
				found = true
			}
		}
		if !found {
			return false, nil
		}
	}
	return true, ctx.Err()
}

func TestReviewMovedTargets(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	r := startZoneReview(t, a)
	next, suggested := rejectZone(t, r, 2)
	zones := r.index.base.planner.zones.(*promotionCopy)
	// An unrelated insertion leaves the visits and their ranking unchanged.
	extra := zones.sets[0][0]
	extra.ID = 777
	zones.sets[0] = append(zones.sets[0], extra)
	if _, err := next.Report(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{1, 2, suggested} {
		for i, z := range zones.sets[0] {
			if z.ID != id {
				continue
			}
			zones.sets[0][i].Latitude++
			if got, report, err := r.Reject(t.Context(), 2); got != nil || !errors.Is(err, ErrReviewStale) || len(report.Stops) > 0 {
				t.Errorf("rejection returned changed zone %d: %v", id, err)
			}
			if got, report, err := next.Undo(t.Context()); got != nil || !errors.Is(err, ErrReviewStale) || len(report.Stops) > 0 {
				t.Errorf("undo returned changed zone %d: %v", id, err)
			}
			zones.sets[0][i] = z
		}
	}
	if _, _, err := next.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestReviewMovedReserve(t *testing.T) {
	a, _ := reserveCheckOffer(t)
	bound := reserveCheckBound(t, 42*time.Second)
	z, id := exhaustPriced(t, NewZoneReviewWithBound(a, bound))
	next, _ := rejectZone(t, z, id)
	if next.reserve != 6 {
		t.Fatal(next.reserve)
	}
	zones := z.index.base.planner.zones.(*promotionCopy)
	for i, zone := range zones.sets[1] {
		if zone.ID == 6 {
			zones.sets[1][i].Longitude++
		}
	}
	if got, err := next.RecheckReserve(t.Context()); !errors.Is(err, ErrReviewStale) || got != 0 {
		t.Fatal(got, err)
	}
	if got, _, err := z.Reject(t.Context(), id); !errors.Is(err, ErrReviewStale) || got != nil {
		t.Fatal(got, err)
	}
}

func TestReviewMissingVerifier(t *testing.T) {
	a, _ := zoneReviewOffer(t)
	r := startZoneReview(t, a)
	r.index.base.planner.zones = copyHeld
	if got, _, err := r.Reject(t.Context(), 2); !errors.Is(err, ErrReviewStale) || got != nil {
		t.Fatal(got, err)
	}
}
