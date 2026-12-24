package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestStartupRefusesInvalidCeilingMultiplier(t *testing.T) {
	t.Parallel()

	const origin = "test deployment record"
	for name, env := range map[string]map[string]string{
		"above maximum": {config.EnvCeilingMultiplier: planner.MaxCeilingMultiplier + "00000000000000000001", config.EnvCeilingMultiplierOrigin: origin},
		"exponent":      {config.EnvCeilingMultiplier: planner.MaxCeilingMultiplier + "e0", config.EnvCeilingMultiplierOrigin: origin},
		"no origin":     {config.EnvCeilingMultiplier: planner.MaxCeilingMultiplier},
		"blank origin":  {config.EnvCeilingMultiplier: planner.MaxCeilingMultiplier, config.EnvCeilingMultiplierOrigin: " "},
		"no value":      {config.EnvCeilingMultiplierOrigin: origin},
		"empty pair":    {config.EnvCeilingMultiplier: "", config.EnvCeilingMultiplierOrigin: ""},
	} {
		for _, router := range []bool{false, true} {
			if router {
				env[config.EnvValhallaURL] = "http://127.0.0.1:8002"
			}
			plans, err := newPlanner(lookupOnly(env), nil)
			if plans != nil || err == nil || !strings.Contains(err.Error(), config.EnvCeilingMultiplier) {
				t.Errorf("%s (router %t): got %v, %v, want startup refusal naming the setting", name, router, plans, err)
			}
		}
	}
}

func TestStartupLoadsCeilingMultiplierOnlyWhenConfigured(t *testing.T) {
	t.Parallel()

	env := map[string]string{config.EnvValhallaURL: "http://127.0.0.1:8002"}
	cfg, err := loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.ceiling != nil {
		t.Fatalf("no multiplier: got %+v, %v, want ordinary routing without a ceiling", cfg, err)
	}

	bounds := config.ZoneBounds{Feed: time.Minute, FullSync: time.Hour}
	lower := "0." + strings.ReplaceAll(planner.MaxCeilingMultiplier, ".", "")
	for _, value := range []string{planner.MaxCeilingMultiplier, lower} {
		env[config.EnvCeilingMultiplier] = value
		env[config.EnvCeilingMultiplierOrigin] = "test deployment record"
		cfg, err = loadPlanning(lookupOnly(env))
		if err != nil || cfg == nil || cfg.ceiling == nil {
			t.Fatalf("configured multiplier: got %+v, %v, want a ceiling", cfg, err)
		}
		if plans, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err != nil || plans == nil {
			t.Fatalf("building with a configured multiplier: got %v, %v", plans, err)
		}
	}

	// A present but unparsed policy must reach the planner option and fail.
	// This catches a build that reads the configuration and then ignores it.
	cfg.ceiling = &planner.CeilingMultiplier{}
	if plans, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err == nil || plans != nil {
		t.Errorf("building with an unparsed multiplier: got %v, %v, want refusal", plans, err)
	}
}
