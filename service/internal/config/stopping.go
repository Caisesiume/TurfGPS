package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	EnvStoppingMaximum = "TURFGPS_STOPPING_MAX_KPH"
	EnvStoppingOrigin  = "TURFGPS_STOPPING_MAX_ORIGIN"
)

// LoadStoppingMaximum reads the canonical file from the read-only release.
// When neither setting is present, only ordinary routing is available.
func LoadStoppingMaximum(lookup LookupFunc) (*planner.StoppingRoadPolicy, error) {
	raw, set := lookup(EnvStoppingMaximum)
	source, documented := lookup(EnvStoppingOrigin)
	if !set && !documented {
		return nil, nil
	}
	spec, err := os.ReadFile("docs/CalculationSpecification.md")
	if err != nil {
		return nil, fmt.Errorf("%s requires the release specification: %w", EnvStoppingMaximum, err)
	}
	policy, err := planner.ParseStoppingRoadPolicy(strings.TrimSpace(raw), source, string(spec))
	if err != nil {
		return nil, fmt.Errorf("%s and %s: %w", EnvStoppingMaximum, EnvStoppingOrigin, err)
	}
	return &policy, nil
}
