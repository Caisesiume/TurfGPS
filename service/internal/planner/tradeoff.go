package planner

import (
	"errors"
	"math"
	"time"
)

type tradeoffScore struct {
	cost  time.Duration
	worth float64
}

func (s tradeoffScore) beats(other tradeoffScore) bool {
	return s.cost <= other.cost && s.worth >= other.worth && (s.cost < other.cost || s.worth > other.worth)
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
