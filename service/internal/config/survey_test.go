package config

import (
	"strings"
	"testing"
)

func TestLoadGroundSurvey(t *testing.T) {
	t.Parallel()
	const file = "TURFGPS_GROUND_SURVEY_FILE"
	const pin = "TURFGPS_GROUND_SURVEY_SHA256"
	const path = "reviewed grades.tsv"
	digest := strings.Repeat("ab", 32)
	if got, err := LoadGroundSurvey(lookupMap(nil)); got != nil || err != nil {
		t.Fatalf("unset: %v, %v", got, err)
	}
	got, err := LoadGroundSurvey(lookupMap(map[string]string{file: path, pin: digest}))
	if err != nil || got == nil || *got != (EvidenceFile{Path: path, SHA256: digest}) {
		t.Fatalf("configured: %v, %v", got, err)
	}
	for name, env := range map[string]map[string]string{
		"path only":  {file: path},
		"pin only":   {pin: digest},
		"blank path": {file: "  ", pin: digest},
		"empty pin":  {file: path, pin: ""},
		"short":      {file: path, pin: digest[:63]},
		"long":       {file: path, pin: digest + "0"},
		"uppercase":  {file: path, pin: strings.ToUpper(digest)},
		"nonhex":     {file: path, pin: digest[:63] + "g"},
		"padded":     {file: path, pin: digest + " "},
	} {
		if got, err := LoadGroundSurvey(lookupMap(env)); got != nil || err == nil {
			t.Errorf("%s: got %v, %v, want refusal", name, got, err)
		}
	}
}
