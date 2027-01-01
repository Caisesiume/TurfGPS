package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const editAccept = "application/vnd.turfgps.review+json, " + mapAccept

func TestZoneEditPreflight(t *testing.T) {
	const origin = "https://example.org"
	handler := NewHandler([]string{origin})
	for _, tc := range []struct {
		origin, method, headers string
		want                    int
	}{
		{origin, "POST", "content-type", 204},
		{origin, "POST", "accept,content-type", 204},
		{origin, "POST", "Accept, Content-Type, X-Token", 403},
		{origin, "GET", "", 403},
		{origin, "POST", "Content-Type, X-Token", 403},
		{"https://other.example", "POST", "Content-Type", 403},
	} {
		r := httptest.NewRequest(http.MethodOptions, "/recommendations/review", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Access-Control-Request-Method", tc.method)
		r.Header.Set("Access-Control-Request-Headers", tc.headers)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		h := w.Header()
		if w.Code != tc.want || (tc.want == 204 && (h.Get("Access-Control-Allow-Origin") != origin || h.Get("Access-Control-Allow-Methods") != "POST" || h.Get("Access-Control-Allow-Headers") != "Content-Type, Accept")) ||
			(tc.want == 403 && (h.Get("Access-Control-Allow-Origin") != "" || h.Get("Access-Control-Allow-Methods") != "" || h.Get("Access-Control-Allow-Headers") != "")) {
			t.Errorf("%+v: %d %v", tc, w.Code, h)
		}
	}
}

func TestZoneEditRequests(t *testing.T) {
	handler := NewMux(WithPlanTimeout(time.Second), WithReviewLifetime(time.Minute))
	token := strings.Repeat("A", 43)
	prefix := `{"token":"` + token + `","revision":0,"route":0,`
	reject := prefix + `"action":"reject","zone":1}`
	undo := prefix + `"action":"undo"}`
	check := func(t *testing.T, ctx context.Context, body, accept, media string, want int) {
		t.Helper()
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/recommendations/review", strings.NewReader(body))
		r.Header.Set("Accept", accept)
		r.Header.Set("Content-Type", media)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), token) {
			t.Errorf("expected %d, got %d or unsafe response", want, w.Code)
		}
	}
	for _, body := range []string{reject, undo} {
		check(t, t.Context(), body, editAccept, "application/json", 410)
	}
	for i, body := range []string{
		"", "null", "[]", "{}", reject + "{}", reject + "!", reject[:len(reject)-1],
		strings.Replace(reject, token, "short", 1), strings.Replace(reject, token, strings.Repeat("!", 43), 1),
		strings.Replace(reject, `"revision":0,`, "", 1), strings.Replace(reject, `"route":0,`, "", 1),
		strings.Replace(reject, "revision", "Revision", 1), strings.Replace(reject, ":0", ":null", 1),
		strings.Replace(reject, ":0", ":-1", 1), strings.Replace(reject, ":0", `:"0"`, 1),
		prefix + `"action":"reject"}`, prefix + `"action":"keep"}`,
		prefix + `"action":"undo","zone":null}`, prefix + `"action":"undo","zone":1}`,
		prefix + `"action":"undo","extra":1}`, prefix + `"action":"undo","rou\u0074e":0}`,
		prefix + `"action":"undo","action":"undo"}`,
	} {
		t.Run(fmt.Sprintf("invalid-%d", i), func(t *testing.T) { check(t, t.Context(), body, editAccept, "application/json", 400) })
	}
	for _, zone := range []string{"0", "-1", "null", "1.0", "2147483648", "true", `"1"`} {
		check(t, t.Context(), prefix+`"action":"reject","zone":`+zone+"}", editAccept, "application/json", 400)
	}
	check(t, t.Context(), undo+strings.Repeat(" ", maxJourneyRequestBytes), editAccept, "application/json", 413)
	check(t, t.Context(), undo, editAccept, "text/plain", 415)
	for _, accept := range []string{mapAccept, "*/*", "application/vnd.turfgps.review+json", "application/vnd.turfgps.review+json;q=0, " + mapAccept} {
		check(t, t.Context(), undo, accept, "application/json", 400)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check(t, ctx, reject, editAccept, "application/json", 504)
}

func TestUnsupportedReviewReturnsOriginalMap(t *testing.T) {
	a, b := planner.Point{}, planner.Point{Latitude: 58}
	offers := []planner.PresentedAlternative{{Journey: planner.Journey{
		Locations: []planner.Point{a, b}, Legs: []planner.Leg{{Shape: []planner.Point{a, b}}},
	}}}
	var want, got bytes.Buffer
	if err := mappedReport(&want, 0, mapFeatures{})(t.Context(), offers, "limit"); err != nil {
		t.Fatal(err)
	}
	// A nil store catches any attempted allocation for unsupported routes.
	if err := startReview(&got, 0, nil, planner.ReserveBound{}, mapFeatures{})(t.Context(), offers, "limit"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatal("unsupported route changed the report")
	}
}
