package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func postRecommendations(t *testing.T, body, media string, opts ...Option) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(body))
	r.Header.Set("Content-Type", media)
	w := httptest.NewRecorder()
	NewHandler(nil, opts...).ServeHTTP(w, r)
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("cacheable response %d", w.Code)
	}
	return w
}

func TestRecommendationsUnavailable(t *testing.T) {
	w := postRecommendations(t, directJourney, "application/json", withFakePlanner(t, straightRouting{}))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing recommendation provider: %d", w.Code)
	}
}

func TestRecommendationRefusesWholeWarnedReport(t *testing.T) {
	var out bytes.Buffer
	offers := []planner.PresentedAlternative{{}, {Journey: planner.Journey{Legs: []planner.Leg{{Warned: true}}}}}
	if err := safeReport(&out)(t.Context(), offers, ""); !errors.Is(err, errWarning) || out.Len() != 0 {
		t.Fatalf("warning lost or partial report written: %v %q", err, out.String())
	}
}

func TestRecommendationBoundary(t *testing.T) {
	const jsonType = "application/json"
	secret := errors.New("private provider detail")
	expected, err := planner.ParseTimeLimit("0.012345678901234567890")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	provider := WithRecommendations(func(ctx context.Context, r planner.Request) (RecommendationSession, error) {
		calls++
		if r.AdditionalTimeLimit != expected {
			t.Error("changed limit")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("unbounded search")
		}
		return RecommendationSession{}, secret
	})
	for _, tc := range []struct {
		body, media string
		status      int
	}{
		{directJourney, "text/plain", 415},
		{directJourney + "{}", jsonType, 400},
		{journeyStart + journeyLocations + `,"stops":[]}`, jsonType, 400},
		{journeyStart + journeyLocations + `,"additional_time_seconds":1}`, jsonType, 400},
		{strings.Repeat(" ", maxJourneyRequestBytes) + directJourney, jsonType, 413},
		{directJourney, jsonType + "; charset=utf-8", 503},
	} {
		w := postRecommendations(t, tc.body, tc.media, provider, WithPlanTimeout(time.Second))
		if w.Code != tc.status || strings.Contains(w.Body.String(), secret.Error()) {
			t.Errorf("status %d, want %d, body %s", w.Code, tc.status, w.Body)
		}
	}
	if calls != 1 {
		t.Errorf("opened %d sessions", calls)
	}
	expired := WithRecommendations(func(ctx context.Context, _ planner.Request) (RecommendationSession, error) {
		<-ctx.Done()
		return RecommendationSession{}, secret
	})
	if w := postRecommendations(t, directJourney, jsonType, expired, WithPlanTimeout(time.Millisecond)); w.Code != 504 {
		t.Fatal(w.Code)
	}
}
