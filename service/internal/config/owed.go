package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// The registry tracks the full class in CalculationSpecification.md, checked against
// that section and the operator table by owed_corpus_test.go. No defaults.
type owedConstant struct {
	documentedName string
	envVar         string
}

const (
	EnvUncertainBound       = "TURFGPS_UNCERTAIN_STOP_UPPER_BOUND"
	EnvGradient             = "TURFGPS_IMPLAUSIBLE_GRADIENT_THRESHOLD"
	EnvUncertainBoundOrigin = EnvUncertainBound + "_ORIGIN"
	EnvGradientOrigin       = EnvGradient + "_ORIGIN"
)

var owed = []owedConstant{
	{"The conservative upper bound for an uncertain stop", EnvUncertainBound},
	{`The "implausibly steep" gradient threshold`, EnvGradient},
	{"The leg-end tolerance", EnvEndTolerance},
}

// ValidateEnforcement runs even on a service without a routing engine. No
// value is calibrated here. The reserve pool remains a separate feature.
func ValidateEnforcement(lookup LookupFunc) error {
	if err := requireOwed(lookup); err != nil {
		return err
	}
	if _, err := LoadEndTolerance(lookup); err != nil {
		return err
	}
	raw, _ := lookup(EnvGradient)
	origin, _ := lookup(EnvGradientOrigin)
	if _, err := planner.ParseGradientThreshold(strings.TrimSpace(raw), origin); err != nil {
		return fmt.Errorf("%s and %s: %w", EnvGradient, EnvGradientOrigin, err)
	}
	_, err := LoadReserveBound(lookup)
	return err
}

// LoadReserveBound reads the same enforcement constant validated at startup.
func LoadReserveBound(lookup LookupFunc) (planner.ReserveBound, error) {
	raw, haveValue := lookup(EnvUncertainBound)
	origin, haveOrigin := lookup(EnvUncertainBoundOrigin)
	duration, parseErr := time.ParseDuration(strings.TrimSpace(raw))
	bound, err := planner.NewReserveBound(duration, origin)
	if !haveValue || !haveOrigin || parseErr != nil || err != nil {
		return planner.ReserveBound{}, fmt.Errorf("%s requires a positive duration and %s", EnvUncertainBound, EnvUncertainBoundOrigin)
	}
	return bound, nil
}

// requireOwed reports all missing entries together before parsing their values.
func requireOwed(lookup LookupFunc) error {
	var missing []string

	for _, constant := range owed {
		if value, set := lookup(constant.envVar); !set || strings.TrimSpace(value) == "" {
			missing = append(missing, constant.documentedName+" ("+constant.envVar+")")
		}
	}

	if len(missing) == 0 {
		return nil
	}

	return fmt.Errorf(
		"no configured value for %d of the %d enforcement constants recorded as owed under `CalculationSpecification.md § Enforcement constants that do not yet exist`: %s. No journey is planned under this configuration",
		len(missing), len(owed), strings.Join(missing, "; "))
}
