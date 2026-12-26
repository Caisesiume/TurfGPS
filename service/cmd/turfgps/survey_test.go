package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestOpenGroundSurvey(t *testing.T) {
	t.Parallel()
	load := planner.AccessLoad{ID: 8, SHA256: strings.Repeat("a", 64)}
	if got, err := openGroundSurvey(nil, load); got != nil || err != nil {
		t.Fatalf("disabled: %v, %v", got, err)
	}
	path := filepath.Join(t.TempDir(), "survey.tsv")
	data := "ground-grade-v1\t8\t" + load.SHA256 + "\tEGM2008\n42\t57\t11\t57.001\t11\t-3\t0\tfield-27\n"
	env := map[string]string{
		"TURFGPS_GROUND_SURVEY_FILE":   path,
		"TURFGPS_GROUND_SURVEY_SHA256": fmt.Sprintf("%x", sha256.Sum256([]byte(data))),
	}
	cfg, err := config.LoadGroundSurvey(func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	})
	if err != nil || cfg == nil {
		t.Fatalf("configuration: %v, %v", cfg, err)
	}
	reject := func(reason string, publication planner.AccessLoad) {
		t.Helper()
		if got, err := openGroundSurvey(cfg, publication); err == nil || got != nil {
			t.Fatalf("%s: got %v, %v, want refusal", reason, got, err)
		}
	}
	reject("missing file", load)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := openGroundSurvey(cfg, load); err != nil || got == nil {
		t.Fatalf("matching publication: %v, %v", got, err)
	}
	reject("same extract reloaded", planner.AccessLoad{ID: 9, SHA256: load.SHA256})
	reject("different extract", planner.AccessLoad{ID: load.ID, SHA256: strings.Repeat("b", 64)})
	if err := os.WriteFile(path, []byte(strings.Replace(data, "field-27", "field-28", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	reject("modified file", load)
}
