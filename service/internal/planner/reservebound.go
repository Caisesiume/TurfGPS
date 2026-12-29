package planner

import (
	"errors"
	"math/big"
	"strings"
	"time"
)

// ReserveBound is the configured conservative upper bound for one unpriced stop.
type ReserveBound struct {
	duration time.Duration
	origin   string
}

// NewReserveBound requires a positive duration and its provenance.
func NewReserveBound(d time.Duration, origin string) (ReserveBound, error) {
	origin = strings.TrimSpace(origin)
	if d <= 0 || origin == "" {
		return ReserveBound{}, errors.New("reserve bound requires a positive duration and origin")
	}
	return ReserveBound{duration: d, origin: origin}, nil
}

// fits checks the absolute ceiling for all unpriced stops, including the proposal.
// Use exact nanoseconds throughout, even when the total exceeds time.Duration.
func (b ReserveBound) fits(budget timeBudget, retained time.Duration, count int) bool {
	if b.duration <= 0 || b.origin == "" || budget.ceiling == nil || retained < 0 || count <= 0 {
		return false
	}
	total := big.NewRat(int64(b.duration), 1)
	total.Mul(total, big.NewRat(int64(count), 1))
	total.Add(total, big.NewRat(int64(retained), 1))
	return total.Cmp(budget.ceiling) <= 0
}
