package planner

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestCostRefusesUnrepresentableTotals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		base, driven []Leg
		stops        []Stop
	}{
		{"stops", []Leg{{}}, []Leg{{}}, []Stop{{Time: math.MaxInt64}, {Time: time.Nanosecond}}},
		{"drive and stop", []Leg{{}}, []Leg{{Duration: math.MaxInt64}}, []Stop{{Time: time.Nanosecond}}},
		{"driving legs", []Leg{{}, {}}, []Leg{{Duration: math.MaxInt64}, {Duration: time.Nanosecond}}, []Stop{{Time: time.Nanosecond}}},
		{"base", []Leg{{Duration: math.MaxInt64}, {Duration: time.Nanosecond}}, []Leg{{}, {}}, []Stop{{Time: time.Nanosecond}}},
	} {
		locations := make([]Point, len(tc.base)+1)
		a := Alternative{Base: Journey{Locations: locations, Legs: tc.base}, Journey: Journey{Locations: locations, Legs: tc.driven}, Stops: tc.stops}
		if got, err := a.AdditionalTime(); !errors.Is(err, ErrDurationOverflow) {
			t.Errorf("%s returned %v, %v, want overflow refusal", tc.name, got, err)
		}
	}
}
