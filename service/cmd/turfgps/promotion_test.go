package main

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
)

func TestPromotionCapStartup(t *testing.T) {
	t.Parallel()
	const key = config.EnvPromotionCap
	const source = config.EnvPromotionCapOrigin
	const origin = "test record"
	valid := strconv.Itoa(len(origin))
	for _, env := range []map[string]string{
		{key: valid}, {source: origin}, {key: valid, source: " "}, {key: "", source: origin}, {key: "-1", source: origin}, {key: "0", source: origin},
		{key: "1.2", source: origin}, {key: strings.Repeat("9", 80), source: origin},
	} {
		if cfg, err := loadPlanning(lookupOnly(env)); cfg != nil || err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("accepted malformed cap: %+v, %v", cfg, err)
		}
	}
	env := map[string]string{config.EnvValhallaURL: "http://127.0.0.1:8002"}
	cfg, err := loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.promotion != nil {
		t.Fatalf("defaulted cap: %+v, %v", cfg, err)
	}
	env[key] = valid
	env[source] = origin
	cfg, err = loadPlanning(lookupOnly(env))
	if err != nil || cfg == nil || cfg.promotion == nil || cfg.promotion.Count != len(origin) || cfg.promotion.Origin != origin {
		t.Fatalf("lost settings: %+v, %v", cfg, err)
	}
	bounds := config.ZoneBounds{Feed: time.Minute, FullSync: time.Hour}
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err != nil {
		t.Fatal(err)
	}
	cfg.promotion.Count = 0
	if _, err := cfg.build(heldZoneCopy{}, clearAccess{}, bounds); err == nil {
		t.Fatal("planner did not receive configured cap")
	}
}
