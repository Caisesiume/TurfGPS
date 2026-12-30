package config

import (
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestReserveSwitch(t *testing.T) {
	env := map[string]string{EnvUncertainBound: "90s", EnvUncertainBoundOrigin: "study"}
	lookup := func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
	want, err := LoadReserveBound(lookup)
	if err != nil {
		t.Fatal(err)
	}
	check := func(expected planner.ReserveBound, valid bool) {
		t.Helper()
		got, err := LoadReviewBound(lookup)
		if (err == nil) != valid || got != expected {
			t.Errorf("unexpected effective bound, error %v", err)
		}
	}
	check(want, true)
	env["TURFGPS_RESERVE_ENABLED"] = "true"
	check(want, true)
	var off planner.ReserveBound
	for _, value := range []string{"", "maybe"} {
		env["TURFGPS_RESERVE_ENABLED"] = value
		check(off, false)
	}
	env["TURFGPS_RESERVE_ENABLED"] = "false"
	check(off, true)
	delete(env, EnvUncertainBoundOrigin)
	check(off, false)
	env[EnvUncertainBoundOrigin] = "study"
	delete(env, EnvUncertainBound)
	check(off, false)
}
