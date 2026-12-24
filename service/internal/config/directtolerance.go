package config

import (
	"fmt"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	EnvDirectTolerance       = "TURFGPS_DIRECT_TOLERANCE_METRES"
	EnvDirectToleranceOrigin = "TURFGPS_DIRECT_TOLERANCE_ORIGIN"
)

// LoadDirectTolerance leaves access classification unavailable only when
// both variables are absent. An incomplete or invalid pair stops startup.
func LoadDirectTolerance(lookup LookupFunc) (*planner.DirectTolerance, error) {
	value, haveValue := lookup(EnvDirectTolerance)
	origin, haveOrigin := lookup(EnvDirectToleranceOrigin)
	if !haveValue && !haveOrigin {
		return nil, nil
	}

	m, err := planner.ParseDirectTolerance(strings.TrimSpace(value), origin)
	if err != nil {
		return nil, fmt.Errorf("%s and %s: %w", EnvDirectTolerance, EnvDirectToleranceOrigin, err)
	}
	return &m, nil
}
