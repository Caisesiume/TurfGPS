package planner

import (
	"math"
	"math/big"
	"testing"
	"time"
)

func TestReserveBoundRequiresEvidence(t *testing.T) {
	for _, tc := range []struct {
		d      time.Duration
		origin string
	}{
		{0, "study"}, {-1, "study"}, {1, " \t"},
	} {
		if b, err := NewReserveBound(tc.d, tc.origin); err == nil || b != (ReserveBound{}) {
			t.Errorf("accepted %v with origin %q", tc.d, tc.origin)
		}
	}
}

func TestReserveBoundFits(t *testing.T) {
	b, err := NewReserveBound(3, "study")
	if err != nil {
		t.Fatal(err)
	}
	budget := timeBudget{stated: big.NewRat(7, 1), ceiling: big.NewRat(8, 1)}
	if !b.fits(budget, 2, 2) {
		t.Fatal("exact ceiling above stated limit refused")
	}
	if b.fits(budget, 3, 2) || b.fits(budget, 2, 3) {
		t.Fatal("ignored retained time or cumulative count")
	}
	if b.fits(budget, 0, 0) || b.fits(budget, 0, -1) || b.fits(budget, -1, 1) || b.fits(timeBudget{}, 0, 1) || (ReserveBound{}).fits(budget, 0, 1) {
		t.Fatal("missing or invalid inputs passed")
	}
	budget.ceiling = big.NewRat(159, 20)
	if b.fits(budget, 2, 2) {
		t.Fatal("rounded up fractional ceiling")
	}
}

func TestReserveBoundBeyondDuration(t *testing.T) {
	b, err := NewReserveBound(math.MaxInt64, "study")
	if err != nil {
		t.Fatal(err)
	}
	budget := timeBudget{ceiling: new(big.Rat).SetUint64(math.MaxUint64)}
	if !b.fits(budget, 1, 2) || b.fits(budget, 2, 2) || b.fits(budget, 0, math.MaxInt) {
		t.Fatal("wrong comparison beyond duration range")
	}
}
