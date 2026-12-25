package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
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

// Keep the request incomplete until the response arrives. A cleared
// deadline would allow net/http's final body drain to wait on this client.
func TestRecommendationSlowUpload(t *testing.T) {
	t.Parallel()
	open := WithRecommendations(func(context.Context, planner.Request) (RecommendationSession, error) {
		t.Error("opened a session before the upload finished")
		return RecommendationSession{}, errors.New("unexpected call")
	})
	server := httptest.NewServer(NewHandler(nil, open, WithPlanTimeout(100*time.Millisecond)))
	defer server.Close()
	for media, want := range map[string]int{"application/json": http.StatusRequestTimeout, "text/plain": http.StatusUnsupportedMediaType} {
		t.Run(media, func(t *testing.T) {
			conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintf(conn, "POST /recommendations HTTP/1.1\r\nHost: localhost\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n{", media, len(directJourney)); err != nil {
				t.Fatal(err)
			}
			res, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			if res.StatusCode != want {
				t.Fatalf("got %d, want %d", res.StatusCode, want)
			}
		})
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
