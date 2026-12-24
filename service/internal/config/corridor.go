package config

import (
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	EnvCorridorFloor  = "TURFGPS_CORRIDOR_FLOOR_METRES"
	EnvCorridorCap    = "TURFGPS_CORRIDOR_CAP_METRES"
	EnvCorridorGrowth = "TURFGPS_CORRIDOR_GROWTH_METRES_PER_SECOND"
	EnvCorridorOrigin = "TURFGPS_CORRIDOR_ORIGIN"
)

// LoadCorridor leaves ordinary routing available without a corridor policy.
// A deployment that supplies any setting must document and supply them all.
func LoadCorridor(lookup LookupFunc) (*planner.CorridorPolicy, error) {
	floor, hasFloor := lookup(EnvCorridorFloor)
	cap, hasCap := lookup(EnvCorridorCap)
	growth, hasGrowth := lookup(EnvCorridorGrowth)
	origin, hasOrigin := lookup(EnvCorridorOrigin)
	if !hasFloor && !hasCap && !hasGrowth && !hasOrigin {
		return nil, nil
	}
	policy, err := planner.ParseCorridor(floor, cap, growth, origin)
	if err != nil {
		return nil, fmt.Errorf("%s, %s, %s and %s: %w", EnvCorridorFloor, EnvCorridorCap, EnvCorridorGrowth, EnvCorridorOrigin, err)
	}
	return &policy, nil
}
