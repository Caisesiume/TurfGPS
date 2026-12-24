package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type unexpectedZoneCopy struct{ t *testing.T }

func (z unexpectedZoneCopy) Snapshot(context.Context) (planner.ZoneSnapshot, error) {
	z.t.Error("planning consulted the zone copy for a refused request")
	return planner.ZoneSnapshot{}, nil
}

func requireLimitRefusal(t *testing.T, body, reason string) {
	t.Helper()

	rec := postJourney(t, body, withPlannerOver(t, straightRouting{}, unexpectedZoneCopy{t}))
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), `"locations"`) {
		t.Errorf("want refusal without a journey, got %d %q", rec.Code, rec.Body.String())
	}

	if reason != "" && !strings.Contains(rec.Body.String(), reason) {
		t.Errorf("refusal %q, want reason containing %q", rec.Body.String(), reason)
	}

	// AC2: even on refusal the decoder must not supply a substitute.
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/journeys", strings.NewReader(body))
	req, ok := decodeJourneyRequest(httptest.NewRecorder(), r)
	if ok || req.AdditionalTimeLimit != (planner.TimeLimit{}) {
		t.Errorf("decoder supplied a request on refusal: %+v, ok=%t", req, ok)
	}
}

// #41 (FR-038): no limit entered.
func TestJourneyRequiresEnteredTimeLimit(t *testing.T) {
	t.Parallel()
	t.Run("absent", func(t *testing.T) {
		requireLimitRefusal(t, "{"+journeyLocations+"}", "requires additional_time_seconds")
	})
	t.Run("null", func(t *testing.T) {
		requireLimitRefusal(t, "{"+journeyLocations+`,"additional_time_seconds":null}`, "requires additional_time_seconds")
	})
}

// #58 (FR-056): a limit was entered but is not positive.
func TestJourneyRefusesNonpositiveTimeLimit(t *testing.T) {
	t.Parallel()
	for _, seconds := range []string{"0", "-0", "0.000", "-0.00", "-1", "-0.001"} {
		t.Run(seconds, func(t *testing.T) {
			requireLimitRefusal(t, "{"+journeyLocations+`,"additional_time_seconds":`+seconds+"}", "positive")
		})
	}
}

func TestJourneyAcceptsPlainDecimalTimeLimit(t *testing.T) {
	t.Parallel()
	for _, seconds := range []string{"1", "1.2300", strings.Repeat("9", 400), "0." + strings.Repeat("0", 400) + "1", "1.23000000000000000001"} {
		body := "{" + journeyLocations + `,"additional_time_seconds":` + seconds + "}"
		rec := postJourney(t, body, withFakePlanner(t, straightRouting{}))
		if rec.Code != http.StatusOK {
			t.Errorf("positive plain decimal refused: %d %q", rec.Code, rec.Body.String())
		}

		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/journeys", strings.NewReader(body))
		req, ok := decodeJourneyRequest(httptest.NewRecorder(), r)
		want, err := planner.ParseTimeLimit(seconds)
		if !ok || err != nil || req.AdditionalTimeLimit != want {
			t.Errorf("decoder did not preserve the entered seconds: %+v, ok=%t", req.AdditionalTimeLimit, ok)
		}
	}
}

func TestJourneyRejectsMalformedTimeLimit(t *testing.T) {
	t.Parallel()
	for _, value := range []string{`"1"`, "true", "[]", "{}", "1e2", "1E-2", "+1", "01", ".1", "1."} {
		t.Run(value, func(t *testing.T) {
			requireLimitRefusal(t, "{"+journeyLocations+`,"additional_time_seconds":`+value+"}", "")
		})
	}
}

func TestJourneyRejectsAmbiguousFields(t *testing.T) {
	t.Parallel()
	for _, fields := range []string{
		`"Additional_Time_Seconds":1`,
		`"additional_time_seconds":null,"additional_time_seconds":1`,
		`"additional_time_seconds":1,"additional_time_seconds":0`,
		`"additional_time_seconds":1,"additional_time_seconds":1`,
		`"additional_time_seconds":0,"ADDITIONAL_TIME_SECONDS":1`,
		`"additional_time_seconds":1,"additional_time_\u0073econds":2`,
		`"additional_time_seconds":1,"origin":{"latitude":1,"longitude":2}`,
		`"additional_time_seconds":1,"intermediates":[{"latitude":1,"latitude":2,"longitude":3}]`,
		`"additional_time_seconds":1,"intermediates":[{"Latitude":1,"longitude":2}]`,
	} {
		t.Run(fields, func(t *testing.T) {
			requireLimitRefusal(t, "{"+journeyLocations+","+fields+"}", "not a journey request")
		})
	}
}
