package planner

import (
	"math/big"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// StoppingRoadFromWay takes the complete tags of the resolved driving way.
// Both checks use that same way. The provider still owes stop context.
func StoppingRoadFromWay(way osmpbf.Way, manoeuvre Manoeuvre) StoppingRoad {
	return StoppingRoad{WayID: way.ID, ClassAdmitted: stoppingClass(way.Tags), Manoeuvre: manoeuvre, EstablishedLimitKPH: wayLimit(way.Tags)}
}

// SPECIFICATION.md § Enforceable exclusions. This check is only for
// stopping. It neither restricts traversal nor establishes drivability.
func stoppingClass(tags map[string]string) bool {
	switch tags["highway"] {
	case "primary", "secondary", "tertiary", "primary_link", "secondary_link", "tertiary_link",
		"unclassified", "residential", "living_street", "service", "track":
	default:
		// Includes motorway and trunk roads and their ramps (#397),
		// as well as unknown or ambiguous classes.
		return false
	}
	for k, v := range tags {
		switch k {
		case "motorroad", "expressway":
			if v != "no" {
				return false
			}
		default:
			// A directional or conditional flag can apply at the stop.
			if strings.HasPrefix(k, "motorroad:") || strings.HasPrefix(k, "expressway:") || strings.HasPrefix(k, "highway:") {
				return false
			}
		}
	}
	return true
}

// SPECIFICATION.md § An unknown speed limit fails the check. Cover both
// directions and retain the largest possible value. Unresolved variations
// (including lanes, conditions and vehicle classes) invalidate the result.
func wayLimit(tags map[string]string) string {
	_, base := tags["maxspeed"]
	_, forward := tags["maxspeed:forward"]
	_, backward := tags["maxspeed:backward"]
	if !base && (!forward || !backward) {
		return ""
	}
	var highest *big.Rat
	var result string
	for key, value := range tags {
		switch key {
		case "maxspeed", "maxspeed:forward", "maxspeed:backward":
			speed, decimal := speedKPH(value)
			if speed == nil {
				return ""
			}
			if highest == nil || speed.Cmp(highest) > 0 {
				highest, result = speed, decimal
			}
		case "maxspeed:type":
			// Describes the source of the limit. It cannot supply a number.
		default:
			if strings.HasPrefix(key, "maxspeed:") {
				return ""
			}
		}
	}
	return result
}

// OSM Key:maxspeed uses bare km/h. Conversion factors are exact
// (NIST Handbook 133, Appendix E). Keep all decimal places through
// comparison with the admission and manoeuvre thresholds.
func speedKPH(value string) (*big.Rat, string) {
	number, unit, suffix := strings.Cut(value, " ")
	speed := positiveDecimal(number)
	if speed == nil {
		return nil, ""
	}
	_, fraction, _ := strings.Cut(number, ".")
	places := len(fraction)
	if suffix {
		switch unit {
		case "km/h":
		case "mph":
			speed.Mul(speed, big.NewRat(1609344, 1000000))
			places += 6
		case "knots":
			speed.Mul(speed, big.NewRat(1852, 1000))
			places += 3
		default:
			return nil, ""
		}
	}
	decimal := speed.FloatString(places)
	if places > 0 {
		decimal = strings.TrimRight(strings.TrimRight(decimal, "0"), ".")
	}
	return speed, decimal
}
