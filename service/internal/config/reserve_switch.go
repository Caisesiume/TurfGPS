package config

import (
	"errors"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// LoadReviewBound validates the mandatory bound even when proposals are disabled.
func LoadReviewBound(lookup LookupFunc) (planner.ReserveBound, error) {
	bound, err := LoadReserveBound(lookup)
	if err != nil {
		return planner.ReserveBound{}, err
	}
	raw, set := lookup("TURFGPS_RESERVE_ENABLED")
	if !set {
		return bound, nil
	}
	switch strings.TrimSpace(raw) {
	case "true":
		return bound, nil
	case "false":
		return planner.ReserveBound{}, nil
	default:
		return planner.ReserveBound{}, errors.New("TURFGPS_RESERVE_ENABLED requires true or false")
	}
}
