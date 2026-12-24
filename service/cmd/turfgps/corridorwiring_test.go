package main

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestCorridorConfiguration(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		config.EnvCorridorFloor: "5.25", config.EnvCorridorCap: "860",
		config.EnvCorridorGrowth: "3.75", config.EnvCorridorOrigin: "deployment record",
	}
	reject := func(bad map[string]string) {
		t.Helper()
		if cfg, err := loadPlanning(lookupOnly(bad)); cfg != nil || err == nil || !strings.Contains(err.Error(), config.EnvCorridorFloor) {
			t.Errorf("expected invalid corridor to stop startup without an engine: %v, %v", bad, err)
		}
	}
	for k := range env {
		bad := maps.Clone(env)
		delete(bad, k)
		reject(bad)
		bad[k] = " "
		reject(bad)
	}
	for k, values := range map[string][]string{
		config.EnvCorridorFloor:  {"0", "861", "860", "0." + strings.Repeat("0", 420) + "9"},
		config.EnvCorridorCap:    {"-3", "NaN", "Inf", strings.Repeat("9", 420)},
		config.EnvCorridorGrowth: {"0", "-7", "1/2", "4e5"},
	} {
		for _, v := range values {
			bad := maps.Clone(env)
			bad[k] = v
			reject(bad)
		}
	}
	const engine = "http://127.0.0.1:8002"
	cfg, err := loadPlanning(lookupOnly(map[string]string{config.EnvValhallaURL: engine}))
	if err != nil || cfg == nil || cfg.corridor != nil {
		t.Fatalf("expected unconfigured corridors: %+v, %v", cfg, err)
	}
	env[config.EnvValhallaURL] = engine
	cfg, err = loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.corridor == nil {
		t.Fatalf("expected corridor policy: %+v, %v", cfg, err)
	}
	bounds := config.ZoneBounds{Feed: time.Minute, FullSync: time.Hour}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err != nil {
		t.Fatal(err)
	}
	cfg.corridor = &planner.CorridorPolicy{}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err == nil {
		t.Fatal("planner build ignored the corridor option")
	}
}
