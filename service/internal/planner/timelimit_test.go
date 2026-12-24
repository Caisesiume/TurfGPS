package planner

import (
	"strings"
	"testing"
)

func TestParseTimeLimitPreservesSeconds(t *testing.T) {
	t.Parallel()
	for _, seconds := range []string{"1", "1.2300", strings.Repeat("9", 400), "0." + strings.Repeat("0", 400) + "1"} {
		got, err := ParseTimeLimit(seconds)
		if err != nil || !got.Valid() || got.seconds != seconds {
			t.Errorf("ParseTimeLimit(%q) = %+v, %v, want the exact input", seconds, got, err)
		}
	}
}

func TestParseTimeLimitRejectsInvalidSeconds(t *testing.T) {
	t.Parallel()
	for _, seconds := range []string{
		"", "0", "0.00", "-0", "-1", "-0.01", "+1", "01", ".1", "1.", "1.2.3",
		"1e2", "1E-2", "NaN", "Inf", " 1", "1\n", "１", `"1"`, "null",
	} {
		got, err := ParseTimeLimit(seconds)
		if err == nil || got != (TimeLimit{}) || got.Valid() {
			t.Errorf("ParseTimeLimit(%q) = %+v, %v, want no limit and an error", seconds, got, err)
		}
	}
}
