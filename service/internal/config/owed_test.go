package config

import (
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Exercise every missing subset independently of the shape each parser
// requires. A setting containing only whitespace supplies no value.
func TestRequireOwedSubsets(t *testing.T) {
	if len(owed) == 0 || len(owed) > 12 {
		t.Fatal("check coverage before changing the exhaustive subset limit")
	}
	names := map[string]bool{}
	for _, c := range owed {
		if names[c.envVar] || strings.TrimSpace(c.envVar) == "" {
			t.Fatalf("invalid or duplicate variable %q", c.envVar)
		}
		names[c.envVar] = true
	}
	for mask := 0; mask < 1<<len(owed); mask++ {
		for _, blank := range []string{"", " ", "\t\n\u2003"} {
			values := map[string]string{}
			missing := map[string]bool{}
			for i, c := range owed {
				if mask&(1<<i) != 0 {
					values[c.envVar] = "present"
				} else {
					missing[c.envVar] = true
					if blank != "" {
						values[c.envVar] = blank
					}
				}
			}
			asked := map[string]bool{}
			err := requireOwed(func(name string) (string, bool) {
				if !names[name] {
					t.Errorf("unknown variable %q", name)
				}
				asked[name] = true
				v, ok := values[name]
				return v, ok
			})
			if len(asked) != len(names) || (err != nil) != (len(missing) > 0) {
				t.Fatalf("missing %v, checked %v, got %v", missing, asked, err)
			}
			for _, c := range owed {
				if err != nil && (strings.Contains(err.Error(), "("+c.envVar+")") != missing[c.envVar] || strings.Contains(err.Error(), c.documentedName) != missing[c.envVar]) {
					t.Errorf("expected only %v to be reported, got %v", missing, err)
				}
			}
		}
	}
}

func TestLoadReserveBound(t *testing.T) {
	want, err := planner.NewReserveBound(90*time.Second, "study")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		raw, origin string
		valid       bool
	}{
		{" 1m30s ", " study ", true},
		{"", "study", false},
		{"1", "study", false},
		{"0s", "study", false},
		{"-1s", "study", false},
		{"1s", " ", false},
		{"1s", "", false},
		{"9223372036854775808ns", "study", false},
	} {
		values := map[string]string{
			EnvUncertainBound:       tc.raw,
			EnvUncertainBoundOrigin: tc.origin,
			EnvGradient:             "0.1",
			EnvGradientOrigin:       "study",
			EnvEndTolerance:         "1",
			EnvEndToleranceOrigin:   "study",
		}
		lookup := func(key string) (string, bool) {
			v := values[key]
			return v, v != ""
		}
		got, err := LoadReserveBound(lookup)
		if validationErr := ValidateEnforcement(lookup); (validationErr == nil) != tc.valid {
			t.Errorf("validation for %+v: %v", tc, validationErr)
		}
		if tc.valid {
			if err != nil || got != want {
				t.Errorf("valid bound mismatch: %v", err)
			}
		} else if err == nil || got != (planner.ReserveBound{}) {
			t.Errorf("accepted %+v", tc)
		}
	}
}
