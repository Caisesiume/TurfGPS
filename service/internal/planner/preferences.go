package planner

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// AttributePreferences holds one request's stated values by zone type ID
// (FR-011, #11). The caller supplies values directly so selection depends
// on no particular rank-to-weight curve.
type AttributePreferences map[int16]float64

// ZoneValue binds the request's preferences for use in early selection or
// later curation with checked whole costs. zoneTypes maps each captured zone
// ID to its nullable TypeID. An explicit nil identifies an ordinary zone.
// Every capture must contribute positive value, even on the cheapest road
// where a stopless alternative might otherwise displace it (#47).
func (p AttributePreferences) ZoneValue(zoneTypes map[int32]*int16, ordinary float64) ZoneValue {
	return func(zone int32) (float64, error) {
		id, known := zoneTypes[zone]
		if !known {
			return 0, errors.New("missing zone type information")
		}

		worth := ordinary
		if id != nil {
			var stated bool
			worth, stated = p[*id]
			if !stated {
				return 0, fmt.Errorf("missing preference for zone type %d", *id)
			}
		}

		if math.IsNaN(worth) || math.IsInf(worth, 0) {
			return 0, ErrInvalidZoneValue
		}
		if worth <= 0 {
			return 0, errors.New("a captured zone must have positive value")
		}
		return worth, nil
	}
}

// filterByPreference compares eligible alternatives for the same journey. Beaten uses
// AdditionalTime relative to each alternative's own road, so only equal
// baseline driving times are comparable here. Leave cross-baseline decisions
// to the caller with checked whole costs (#71).
func (p AttributePreferences) filterByPreference(produced []Alternative, zoneTypes map[int32]*int16, ordinary float64) ([]Alternative, error) {
	byBaseline := make(map[time.Duration][]Alternative)
	position := make([]int, len(produced))
	for i, alt := range produced {
		baseline := alt.Base.DrivingTime()
		position[i] = len(byBaseline[baseline])
		byBaseline[baseline] = append(byBaseline[baseline], alt)
	}

	beaten := Beaten(p.ZoneValue(zoneTypes, ordinary))
	return filterEligible(produced, func(all []Alternative, i int) (bool, error) {
		return beaten(byBaseline[all[i].Base.DrivingTime()], position[i])
	})
}
