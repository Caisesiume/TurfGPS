package config

import (
	"strings"
	"testing"
)

// TestTheSkipMarginHasNoDefault (ADR-0009, the Owner's decision on PR #306):
// with nothing set there is no margin, so no load goes current once any load
// has been made current —
// never a value from here.
func TestTheSkipMarginHasNoDefault(t *testing.T) {
	t.Parallel()

	got, err := LoadAccessSkipMargin(lookupMap(nil))
	if err != nil || got != nil {
		t.Fatalf("LoadAccessSkipMargin with nothing set gave %+v, %v; want no configuration and no error", got, err)
	}
}

// TestTheSkipMarginArrivesWithItsOrigin: a margin is taken only with its
// origin, zero among them, and a malformed one is refused rather than read as
// another number.
func TestTheSkipMarginArrivesWithItsOrigin(t *testing.T) {
	t.Parallel()

	const origin = "the Owner's choice, #306"

	for raw, want := range map[string]int64{" 25 ": 25, "0": 0} {
		got, err := LoadAccessSkipMargin(lookupMap(map[string]string{
			EnvAccessSkipMargin:       raw,
			EnvAccessSkipMarginOrigin: origin,
		}))
		if err != nil || got == nil || got.Count != want || got.Origin != origin {
			t.Errorf("LoadAccessSkipMargin of %q gave %+v, %v; want %d with its origin", raw, got, err, want)
		}
	}

	for name, env := range map[string]map[string]string{
		"a margin without an origin": {EnvAccessSkipMargin: "25"},
		"a blank origin":             {EnvAccessSkipMargin: "25", EnvAccessSkipMarginOrigin: " "},
		"an origin without a margin": {EnvAccessSkipMarginOrigin: origin},
		"a blank margin":             {EnvAccessSkipMargin: " ", EnvAccessSkipMarginOrigin: origin},
		"a negative margin":          {EnvAccessSkipMargin: "-1", EnvAccessSkipMarginOrigin: origin},
		"a fraction":                 {EnvAccessSkipMargin: "2.5", EnvAccessSkipMarginOrigin: origin},
		"a word":                     {EnvAccessSkipMargin: "many", EnvAccessSkipMarginOrigin: origin},
	} {
		got, err := LoadAccessSkipMargin(lookupMap(env))
		if err == nil || got != nil {
			t.Errorf("%s: LoadAccessSkipMargin gave %+v, %v; want a refusal", name, got, err)

			continue
		}

		if !strings.Contains(err.Error(), EnvAccessSkipMargin) {
			t.Errorf("%s: the refusal %q names no variable", name, err)
		}
	}
}
