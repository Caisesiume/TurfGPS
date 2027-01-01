package planner

import (
	"errors"
	"maps"
	"math"
	"reflect"
	"testing"
	"time"
)

// The two routes for the same request each capture one distinct zone.
// Compare membership so a change of order alone cannot satisfy FR-011.
func recommendedZones(t *testing.T, routes []Alternative, types map[int32]*int16, prefs AttributePreferences) map[int32]bool {
	t.Helper()

	offered, err := assessedOffers(t, routes, "3600", prefs.ZoneValue(types, math.Ln2))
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
	if got, err := assessedOffers(t, routes, "3600", prefs.ZoneValue(types, math.Ln2)); err != nil || len(got) != 1 {
		t.Fatalf("ordinary zone with supplied value: got %d routes, err %v", len(got), err)
	}
	if got, err := assessedOffers(t, routes, "3600", prefs.ZoneValue(types, math.NaN())); got != nil || !errors.Is(err, ErrInvalidZoneValue) {
		t.Fatalf("invalid ordinary value: got %v, err %v", got, err)
	}

	for _, missing := range []map[int32]*int16{nil, {1: &bridge}} {
		if got, err := assessedOffers(t, routes, "3600", prefs.ZoneValue(missing, math.Ln2)); err == nil || got != nil {
			t.Fatalf("missing type information or preference: got %v, err %v", got, err)
		}
	}
}

// A slower road survives only when its extra value justifies the tradeoff (#47, #71).
func TestPreferencesCompareWholeJourneyCosts(t *testing.T) {
	t.Parallel()

	routes := tradeoffRoutes(t, time.Minute, time.Minute, time.Minute+time.Second)
	for i := range routes {
		// The stops lie on the road, so Journey and Base share their legs.
		routes[i].Base.Legs[0].Duration = time.Hour
	}
	routes[1].Base.Legs[0].Duration += time.Second

	bridge := int16(8)
	types := map[int32]*int16{1: nil, 2: &bridge, 3: nil}
	prefs := AttributePreferences{bridge: math.Pi}
	got, err := assessedOffers(t, routes, "3600", prefs.ZoneValue(types, math.E))
	// The third costs as much as the second and delivers less value.
	want := []Alternative{routes[0], routes[1]}
	want[0].JourneyTotal, want[1].JourneyTotal = time.Minute, time.Minute+time.Second
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("want both baselines in production order, got %d routes, err %v", len(got), err)
	}
	prefs[bridge] = math.E
	got, err = assessedOffers(t, routes, "3600", prefs.ZoneValue(types, math.E))
	if err != nil || !reflect.DeepEqual(got, want[:1]) {
		t.Fatalf("equal value should leave only the cheaper journey, got %d routes, err %v", len(got), err)
	}
}

func TestPreferencesRequirePositiveValues(t *testing.T) {
	t.Parallel()

	capture := tradeoffRoutes(t, time.Minute)[0]
	base := capture
	base.Stops = nil
	routes := []Alternative{base, capture}
	bridge := int16(8)
	for _, id := range []*int16{nil, &bridge} {
		types := map[int32]*int16{1: id}
		for _, v := range []float64{0, -math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64} {
			// Leave the unused value unset even for a valid capture.
			var ordinary float64
			prefs := AttributePreferences{}
			if id == nil {
				ordinary = v
			} else {
				prefs[bridge] = v
			}

			got, err := assessedOffers(t, routes, "3600", prefs.ZoneValue(types, ordinary))
			if v <= 0 {
				if err == nil || got != nil {
					t.Errorf("ordinary=%t value=%g: want rejection, got %d routes, err %v", id == nil, v, len(got), err)
				}
			} else if err != nil || len(got) != len(routes) {
				t.Errorf("ordinary=%t: positive capture lost, got %d routes, err %v", id == nil, len(got), err)
			}
		}
	}
}

func TestPreferencesZoneValueForWholeCostCuration(t *testing.T) {
	t.Parallel()

	bridge := int16(8)
	types := map[int32]*int16{1: nil, 2: &bridge}
	prefs := AttributePreferences{bridge: math.Pi}
	value := prefs.ZoneValue(types, math.E)
	for zone, want := range map[int32]float64{1: math.E, 2: math.Pi} {
		if got, err := value(zone); err != nil || got != want {
			t.Errorf("zone %d: got %g, err %v, want %g", zone, got, err, want)
		}
	}
}
