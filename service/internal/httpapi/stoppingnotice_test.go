package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type noticeAccess struct {
	clearAccess
	lookup func(context.Context, planner.Point) (bool, error)
}

func (a noticeAccess) RestrictedParking(ctx context.Context, at planner.Point) (bool, planner.AccessLoad, error) {
	notice, err := a.lookup(ctx, at)
	return notice, planner.AccessLoad{ID: 1, SHA256: "digest"}, err
}

func (a noticeAccess) NoticePublication(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: 1, SHA256: "digest"}, nil
}

type noNoticeRouting struct{ t *testing.T }

func (r noNoticeRouting) Route(context.Context, planner.Point, planner.Point, []planner.Point) (planner.Route, error) {
	r.t.Fatal("notice routed a draft point")
	return planner.Route{}, nil
}

const noticePoint = `{"latitude":0,"longitude":-180}`

func TestStoppingNotice(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"inside", 200, `{"uncertain":true}`},
		{"outside", 200, `{"uncertain":false}`},
		{"unknown", 503, ""},
		{"missing planner", 503, ""},
		{"missing provider", 503, ""},
		{"missing timeout", 503, ""},
		{"expired", 504, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			access := noticeAccess{lookup: func(ctx context.Context, at planner.Point) (bool, error) {
				called = true
				if _, ok := ctx.Deadline(); !ok || at != (planner.Point{Longitude: -180}) {
					t.Fatal("missing deadline or wrong point")
				}
				if tc.name == "unknown" {
					return false, errors.New("customers at -180")
				}
				return tc.name == "inside", nil
			}}
			p, err := planner.New(noNoticeRouting{t}, zoneCopy{}, access, clearAccess{})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/stopping-notice", strings.NewReader(noticePoint))
			opts := []Option{WithPlanner(p), WithPlanTimeout(time.Second)}
			switch tc.name {
			case "missing planner":
				opts[0] = WithPlanner(nil)
			case "missing provider":
				opts[0] = withFakePlanner(t, noNoticeRouting{t})
			case "missing timeout":
				opts[1] = WithPlanTimeout(0)
			case "expired":
				ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
				defer cancel()
				req = req.WithContext(ctx)
			}
			req.Header.Set("Content-Type", "application/json; charset=utf-8")
			if tc.name == "inside" {
				req.Header.Set("Origin", "https://client.test")
			}
			rec := httptest.NewRecorder()
			NewHandler([]string{"https://client.test"}, opts...).ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Access-Control-Allow-Origin") != req.Header.Get("Origin") {
				t.Fatalf("status %d headers %v", rec.Code, rec.Header())
			}
			if called != (tc.status == 200 || tc.name == "unknown") {
				t.Fatal("unexpected lookup count")
			}
			body := strings.TrimSpace(rec.Body.String())
			if tc.status == 200 {
				if body != tc.body || rec.Header().Get("Content-Type") != "application/json" {
					t.Fatalf("response %q", body)
				}
			} else if strings.Contains(body, "uncertain") || strings.Contains(body, "customers") || strings.Contains(body, "-180") {
				t.Fatalf("unsafe error %q", body)
			}
		})
	}
}

func TestStoppingNoticeRejectsInvalidRequests(t *testing.T) {
	p, err := planner.New(noNoticeRouting{t}, zoneCopy{}, noticeAccess{lookup: func(context.Context, planner.Point) (bool, error) {
		t.Fatal("invalid request reached lookup")
		return false, nil
	}}, clearAccess{})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(nil, WithPlanner(p), WithPlanTimeout(time.Second))
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"missing", `{"latitude":0}`, 400},
		{"null", `{"latitude":null,"longitude":0}`, 400},
		{"wrong case", `{"Latitude":0,"longitude":0}`, 400},
		{"duplicate", `{"latitude":0,"latitu\u0064e":1,"longitude":0}`, 400},
		{"extra", `{"latitude":0,"longitude":0,"zone":1}`, 400},
		{"string", `{"latitude":"0","longitude":0}`, 400},
		{"latitude", `{"latitude":91,"longitude":0}`, 400},
		{"longitude", `{"latitude":0,"longitude":-181}`, 400},
		{"trailing", noticePoint + "{}", 400},
		{"query", noticePoint, 400},
		{"oversize", noticePoint + strings.Repeat(" ", maxJourneyRequestBytes), 413},
		{"media", noticePoint, 415},
		{"duplicate media", noticePoint, 415},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/stopping-notice", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			switch tc.name {
			case "query":
				req.URL.RawQuery = "zone=1"
			case "media":
				req.Header.Set("Content-Type", "text/plain")
			case "duplicate media":
				req.Header.Add("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status %d headers %v", rec.Code, rec.Header())
			}
		})
	}
}

func TestStoppingNoticePreflight(t *testing.T) {
	h := NewHandler([]string{"https://client.test"})
	for _, tc := range []struct {
		origin, method, header string
		status                 int
	}{
		{"https://client.test", "POST", "content-type", 204},
		{"https://other.test", "POST", "content-type", 403},
		{"https://client.test", "GET", "content-type", 403},
		{"https://client.test", "POST", "X-Other", 403},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/stopping-notice", nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Access-Control-Request-Method", tc.method)
		req.Header.Set("Access-Control-Request-Headers", tc.header)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.status || (rec.Header().Get("Access-Control-Allow-Origin") == tc.origin) != (tc.status == 204) {
			t.Errorf("%+v: %d %v", tc, rec.Code, rec.Header())
		}
	}
}
