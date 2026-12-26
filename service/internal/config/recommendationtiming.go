package config

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	EnvExitAndLock        = "TURFGPS_EXIT_AND_LOCK"
	EnvUnlockAndEnter     = "TURFGPS_UNLOCK_AND_ENTER"
	EnvCarTimingOrigin    = "TURFGPS_CAR_TIMING_ORIGIN"
	EnvWalkingMPS         = "TURFGPS_WALKING_MPS"
	EnvWalkingCalibration = "TURFGPS_WALKING_CALIBRATION"
	EnvWalkingOrigin      = "TURFGPS_WALKING_ORIGIN"
)

// RecommendationTiming leaves the provider's gradient threshold to session setup.
type RecommendationTiming struct {
	Timings planner.StopTimings
	Walking planner.WalkingModel
}

// LoadRecommendationTiming enables pricing only with complete operator inputs
// and the same release document used by LoadStoppingMaximum.
func LoadRecommendationTiming(lookup LookupFunc, policy *planner.StoppingRoadPolicy) (*RecommendationTiming, error) {
	names := []string{EnvExitAndLock, EnvUnlockAndEnter, EnvCarTimingOrigin, EnvWalkingMPS, EnvWalkingCalibration, EnvWalkingOrigin}
	settings := make(map[string]string)
	for _, name := range names {
		if raw, set := lookup(name); set {
			settings[name] = strings.TrimSpace(raw)
		}
	}
	if len(settings) == 0 {
		return nil, nil
	}
	for _, name := range names {
		if settings[name] == "" {
			return nil, fmt.Errorf("%s is required for recommendation timing", name)
		}
	}
	if policy == nil {
		return nil, fmt.Errorf("recommendation timing requires %s", EnvStoppingMaximum)
	}
	value := func(name string) (string, bool) {
		v, ok := settings[name]
		return v, ok
	}
	exit, err := positiveDuration(value, EnvExitAndLock, 0)
	if err != nil {
		return nil, err
	}
	entry, err := positiveDuration(value, EnvUnlockAndEnter, 0)
	if err != nil {
		return nil, err
	}
	base, err := strconv.ParseFloat(settings[EnvWalkingMPS], 64)
	if err != nil || !validWalkingSpeed(base) {
		return nil, fmt.Errorf("%s must be positive and finite", EnvWalkingMPS)
	}
	calibration, err := parseWalkingCalibration(settings[EnvWalkingCalibration], base)
	if err != nil {
		return nil, err
	}

	spec, err := os.ReadFile("docs/CalculationSpecification.md")
	if err != nil {
		return nil, fmt.Errorf("recommendation timing requires the release specification: %w", err)
	}
	timings, err := planner.ProposedStopTimings(string(spec), *policy, exit, entry, settings[EnvCarTimingOrigin])
	if err != nil {
		return nil, fmt.Errorf("recommendation timing: %w", err)
	}
	return &RecommendationTiming{
		Timings: timings,
		Walking: planner.WalkingModel{ConfiguredMPS: base, SegmentMPS: calibration.speed},
	}, nil
}

// Match the uniform material labels in docs/guides/clearance.md.
var walkingMaterial = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")

type walkingBand struct{ upper, down, up float64 }
type walkingCalibration map[string][]walkingBand

func (b walkingBand) validAt(base float64) bool {
	return validWalkingSpeed(base*b.down) && validWalkingSpeed(base*b.up)
}

func validWalkingSpeed(speed float64) bool { return speed > 0 && !math.IsInf(speed, 0) }

// Each inclusive upper bound extends the preceding band for both directions.
// A separate flat row makes zero unambiguous. See docs/guides/timing.md.
func parseWalkingCalibration(raw string, base float64) (walkingCalibration, error) {
	table := make(walkingCalibration)
	for i, row := range strings.Split(raw, ";") {
		fields := strings.Split(row, ":")
		material := fields[0]
		if len(fields) != 4 || !walkingMaterial.MatchString(material) || material == "unknown" || material == "mixed" {
			return nil, fmt.Errorf("%s row %d: expected material:grade:down:up for a verified material", EnvWalkingCalibration, i+1)
		}
		upper, e1 := strconv.ParseFloat(fields[1], 64)
		down, e2 := strconv.ParseFloat(fields[2], 64)
		up, e3 := strconv.ParseFloat(fields[3], 64)
		band := walkingBand{upper, down, up}
		if e1 != nil || e2 != nil || e3 != nil || math.IsNaN(upper) || math.IsInf(upper, 0) || !band.validAt(base) {
			return nil, fmt.Errorf("%s row %d: expected finite grade and positive finite speeds", EnvWalkingCalibration, i+1)
		}
		bands := table[material]
		if len(bands) == 0 {
			if upper != 0 || down != up {
				return nil, fmt.Errorf("%s row %d: first row for each material must specify one flat speed", EnvWalkingCalibration, i+1)
			}
		} else if upper <= bands[len(bands)-1].upper {
			return nil, fmt.Errorf("%s row %d: grade bounds must increase for each material", EnvWalkingCalibration, i+1)
		}
		table[material] = append(bands, band)
	}
	return table, nil
}

func (table walkingCalibration) speed(base, grade float64, material string) float64 {
	for _, band := range table[material] {
		if math.Abs(grade) <= band.upper {
			if !band.validAt(base) {
				return 0
			}
			if grade < 0 {
				return base * band.down
			}
			return base * band.up
		}
	}
	return 0
}
