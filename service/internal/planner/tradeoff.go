package planner

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Beaten returns an Offer removal rule for one user's zone values (FR-015,
// #14). A rival must be at least as good on both measures and strictly
// better on one. Exact ties and genuine tradeoffs stay in production order.
// The rule is stateless and may ask for the same zone's value repeatedly.
func Beaten(value ZoneValue) Removal {
	return func(produced []Alternative, i int) (bool, error) {
		cost, worth, err := tradeoff(produced[i], value)
		if err != nil {
			return false, err
		}

		for j, other := range produced {
			if j == i {
				continue
			}

			otherCost, otherWorth, err := tradeoff(other, value)
			if err != nil {
				return false, fmt.Errorf("comparing with alternative %d: %w", j, err)
			}

			if otherCost <= cost && otherWorth >= worth && (otherCost < cost || otherWorth > worth) {
				return true, nil
			}
		}

		return false, nil
	}
}

func tradeoff(a Alternative, value ZoneValue) (time.Duration, float64, error) {
	cost, err := a.AdditionalTime()
	if err != nil {
		return 0, 0, err
	}

	if value == nil && len(a.Stops) != 0 {
		return 0, 0, errors.New("missing zone value function")
	}

	worth, err := a.TurfValue(value)
	if err != nil {
		return 0, 0, err
	}

	// TurfValue checks each zone, but even finite values can overflow in sum.
	if math.IsInf(worth, 0) || math.IsNaN(worth) {
		return 0, 0, errors.New("non-finite total Turf value")
	}

	return cost, worth, nil
}
