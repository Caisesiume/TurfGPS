package planner

import (
	"errors"
	"maps"
	"math"
	"testing"
	"time"
)

// The two routes for the same request each capture one distinct zone.
// Compare membership so a change of order alone cannot satisfy FR-011.
func recommendedZones(t *testing.T, routes []Alternative, types map[int32]*int16, prefs AttributePreferences) map[int32]bool {
	t.Helper()

	offered, err := prefs.Offer(routes, types, math.Ln2)
	if err != nil || len(offered) == 0 {
		t.Fatalf("expected recommendations, got %d, err %v", len(offered), err)
	}

	zones := make(map[int32]bool)
	for _, route := range offered {
		zones[route.Stops[0].Zone] = true
	}

	return zones
}

// #11 AC1. The two users disagree about the attribute on the costlier route.
// Only the relative values matter, even one representable step apart.
func TestOpposedPreferences(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Minute, time.Minute+time.Second)
	bridge, monument := int16(8), int16(21)
	types := map[int32]*int16{1: &bridge, 2: &monument}
	low := math.Pi
	high := math.Nextafter(low, math.Inf(1))
	first := AttributePreferences{bridge: low, monument: high}
	second := AttributePreferences{bridge: high, monument: low}

	a := recommendedZones(t, routes, types, first)
	b := recommendedZones(t, routes, types, second)
	if maps.Equal(a, b) {
		t.Fatalf("opposed preferences gave identical recommendations: %v", a)
	}
}

// #11 AC2. Replan the same alternatives after editing just one preference.
func TestReplanWithChangedPreferences(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Minute, time.Minute)
	bridge, monument := int16(8), int16(21)
	types := map[int32]*int16{1: &bridge, 2: &monument}
	prefs := AttributePreferences{bridge: math.Pi, monument: math.E}

	before := recommendedZones(t, routes, types, prefs)
	prefs[monument] = math.Nextafter(prefs[bridge], math.Inf(1))
	after := recommendedZones(t, routes, types, prefs)
	if maps.Equal(before, after) {
		t.Fatalf("replanning after preference change gave identical recommendations: %v", before)
	}
}

func TestPreferencesDistinguishOrdinaryFromMissing(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Minute)
	bridge := int16(8)
	prefs := AttributePreferences{}
	types := map[int32]*int16{1: nil}
	if got, err := prefs.Offer(routes, types, math.Ln2); err != nil || len(got) != 1 {
		t.Fatalf("ordinary zone with supplied value: got %d routes, err %v", len(got), err)
	}
	if got, err := prefs.Offer(routes, types, math.NaN()); got != nil || !errors.Is(err, ErrInvalidZoneValue) {
		t.Fatalf("invalid ordinary value: got %v, err %v", got, err)
	}

	for _, missing := range []map[int32]*int16{nil, {1: &bridge}} {
		if got, err := prefs.Offer(routes, missing, math.Ln2); err == nil || got != nil {
			t.Fatalf("missing type information or preference: got %v, err %v", got, err)
		}
	}
}
