package main

import (
	"math/big"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestDirectToleranceStartup(t *testing.T) {
	t.Parallel()
	const key = "TURFGPS_DIRECT_TOLERANCE_METRES"
	const origin = "TURFGPS_DIRECT_TOLERANCE_ORIGIN"
	doc, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`coordinate lies within \*\*([0-9.]+) metres\*\*`).FindStringSubmatch(string(doc))
	if len(match) != 2 {
		t.Fatal("missing bound")
	}
	maximum, ok := new(big.Rat).SetString(match[1])
	if !ok {
		t.Fatal("invalid bound")
	}
	above := new(big.Rat).Add(maximum, big.NewRat(1, 1)).FloatString(len(match[1]))
	for _, env := range []map[string]string{
		{key: above, origin: "decision"},
		{key: match[1]},
		{origin: "orphan"},
		{key: "NaN", origin: "decision"},
		{key: match[1], origin: "  "},
	} {
		if cfg, err := loadPlanning(lookupOnly(env)); cfg != nil || err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("invalid direct tolerance accepted: %+v %v", cfg, err)
		}
	}
	env := map[string]string{config.EnvValhallaURL: "http://127.0.0.1:8002"}
	cfg, err := loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.direct != nil {
		t.Fatal("unexpected default")
	}
	env[key] = new(big.Rat).Quo(maximum, big.NewRat(2, 1)).FloatString(len(match[1]) + 1)
	env[origin] = "decision"
	cfg, err = loadPlanning(lookupOnly(env))
	want, parseErr := planner.ParseDirectTolerance(env[key], env[origin])
	if err != nil || parseErr != nil || cfg == nil || cfg.direct == nil || *cfg.direct != want {
		t.Fatal("tighter setting lost")
	}
	bounds := config.ZoneBounds{Feed: time.Minute, FullSync: time.Hour}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err != nil {
		t.Fatal(err)
	}
	cfg.direct = &planner.DirectTolerance{}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err == nil {
		t.Fatal("planner missed invalid setting")
	}
}
