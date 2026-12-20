package planner

import (
	"errors"
	"fmt"
)

// AttributePreferences holds one request's stated values by zone type ID
// (FR-011, #11). The caller supplies values directly so selection depends
// on no particular rank-to-weight curve.
type AttributePreferences map[int16]float64

// Offer compares eligible alternatives for the same journey using this
// request's preferences. The survivors can feed further curation in order.
// zoneTypes maps each captured zone ID to its nullable TypeID. An explicit
// nil identifies an ordinary zone, whose value the caller also supplies.
func (p AttributePreferences) Offer(produced []Alternative, zoneTypes map[int32]*int16, ordinary float64) ([]Alternative, error) {
	var value ZoneValue = func(zone int32) (float64, error) {
		id, known := zoneTypes[zone]
		if !known {
			return 0, errors.New("missing zone type information")
		}
		if id == nil {
			return ordinary, nil
		}

		worth, stated := p[*id]
		if !stated {
			return 0, fmt.Errorf("missing preference for zone type %d", *id)
		}
		return worth, nil
	}

	return Offer(produced, Beaten(value))
}
