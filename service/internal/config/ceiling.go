package config

import (
	"fmt"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	EnvCeilingMultiplier       = "TURFGPS_CEILING_MULTIPLIER"
	EnvCeilingMultiplierOrigin = "TURFGPS_CEILING_MULTIPLIER_ORIGIN"
)

// LoadCeilingMultiplier leaves budget assessment unavailable only when
// both variables are absent. An incomplete or invalid pair stops startup.
func LoadCeilingMultiplier(lookup LookupFunc) (*planner.CeilingMultiplier, error) {
	value, haveValue := lookup(EnvCeilingMultiplier)
	origin, haveOrigin := lookup(EnvCeilingMultiplierOrigin)
	if !haveValue && !haveOrigin {
		return nil, nil
	}

	m, err := planner.ParseCeilingMultiplier(strings.TrimSpace(value), origin)
	if err != nil {
		return nil, fmt.Errorf("%s and %s: %w", EnvCeilingMultiplier, EnvCeilingMultiplierOrigin, err)
	}
	return &m, nil
}
