package planner

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Beaten returns a curation rule for one user's zone values (FR-015,
// #14). A rival must be at least as good on both measures and strictly
// better on one. Exact ties and genuine tradeoffs stay in production order.
// The rule is stateless and may ask for the same zone's value repeatedly.
func Beaten(value ZoneValue) Removal {
	return func(produced []Alternative, i int) (bool, error) {
		candidate, err := tradeoff(produced[i], value)
		if err != nil {
			return false, err
		}

		for j, other := range produced {
			if j == i {
				continue
			}

			rival, err := tradeoff(other, value)
			if err != nil {
				return false, fmt.Errorf("comparing with alternative %d: %w", j, err)
			}

			if rival.beats(candidate) {
				return true, nil
			}
		}

		return false, nil
	}
}

type tradeoffScore struct {
	cost  time.Duration
	worth float64
}

func (s tradeoffScore) beats(other tradeoffScore) bool {
	return s.cost <= other.cost && s.worth >= other.worth && (s.cost < other.cost || s.worth > other.worth)
}

func tradeoff(a Alternative, value ZoneValue) (tradeoffScore, error) {
	cost, err := a.AdditionalTime()
	if err != nil {
		return tradeoffScore{}, err
	}

	worth, err := checkedWorth(a, value)
	return tradeoffScore{cost: cost, worth: worth}, err
}

func checkedWorth(a Alternative, value ZoneValue) (float64, error) {
	if value == nil && len(a.Stops) != 0 {
		return 0, errors.New("missing zone value function")
	}
	worth, err := a.TurfValue(value)
	if err != nil {
		return 0, err
	}

	// TurfValue checks each zone, but even finite values can overflow in sum.
	if math.IsInf(worth, 0) || math.IsNaN(worth) {
		return 0, errors.New("non-finite total Turf value")
	}

	return worth, nil
}
