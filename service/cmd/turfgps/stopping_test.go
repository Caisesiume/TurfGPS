package main

import (
	"math/big"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestStoppingMaximumStartup(t *testing.T) {
	const key = "TURFGPS_STOPPING_MAX_KPH"
	const origin = "TURFGPS_STOPPING_MAX_ORIGIN"
	t.Chdir("../../..")
	spec, err := os.ReadFile("docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile("The constant is \\*\\*([0-9.]+) km/h").FindSubmatch(spec)
	if len(match) != 2 {
		t.Fatal("missing bound")
	}
	limit, ok := new(big.Rat).SetString(string(match[1]))
	if !ok {
		t.Fatal("invalid bound")
	}
	above := new(big.Rat).Add(limit, big.NewRat(1, 1)).FloatString(len(match[1]))
	tight := new(big.Rat).Quo(limit, big.NewRat(2, 1)).FloatString(len(match[1]) + 1)
	for _, env := range []map[string]string{{key: above, origin: "decision"}, {key: tight}, {origin: "orphan"}, {key: tight, origin: " "}, {key: "NaN", origin: "decision"}} {
		if cfg, err := loadPlanning(lookupOnly(env)); err == nil || cfg != nil {
			t.Fatal("invalid maximum accepted")
		}
	}
	env := map[string]string{config.EnvValhallaURL: "http://127.0.0.1:8002"}
	cfg, err := loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.stopping != nil {
		t.Fatal("unexpected default")
	}
	env[key], env[origin] = tight, "decision"
	cfg, err = loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.stopping == nil {
		t.Fatal("valid tightening lost", err)
	}
	bounds := config.ZoneBounds{Feed: time.Minute, FullSync: time.Hour}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err != nil {
		t.Fatal(err)
	}
	cfg.stopping = &planner.StoppingRoadPolicy{}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err == nil {
		t.Fatal("invalid policy not passed to planner")
	}
	t.Chdir(t.TempDir())
	if _, err := loadPlanning(lookupOnly(env)); err == nil {
		t.Fatal("missing release specification accepted")
	}
}
