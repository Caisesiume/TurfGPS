package planner_test

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var serveSample = flag.Bool("serve-sample", false, "serve the synthetic recommendation example on loopback")

func sampleHandler(t *testing.T, stale bool) http.Handler {
	t.Helper()
	return reportHandler(planner.ReportFixture(t, stale))
}

func reportHandler(req planner.Request, open func() *planner.Planner, evaluate planner.EvaluatePromoted, ranking planner.AttributeRanking) http.Handler {
	session := httpapi.WithRecommendations(func(_ context.Context, r planner.Request) (httpapi.RecommendationSession, error) {
		if r.Origin != req.Origin || r.Destination != req.Destination || len(r.Intermediates) != 0 || len(r.PlacedStops) != 0 {
			return httpapi.RecommendationSession{}, errors.New("sample journey only")
		}
		return httpapi.RecommendationSession{Planner: open(), Evaluate: evaluate, Ranking: ranking}, nil
	})
	return httpapi.NewHandler([]string{"http://127.0.0.1:5173", "http://localhost:5173"}, session, httpapi.WithPlanTimeout(5*time.Second))
}

func TestRecommendationHTTP(t *testing.T) {
	t.Run("direct ground coverage", func(t *testing.T) {
		for _, missing := range []bool{false, true} {
			handler := reportHandler(planner.DirectReportFixture(t, missing))
			request := httptest.NewRequest(http.MethodPost, "/recommendations", strings.NewReader(`{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.1},"additional_time_seconds":1800}`))
			request.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, request)
			var got struct {
				Routes [][]struct {
					Zone    int32
					Notices []string
				}
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Routes) == 0 {
				t.Fatalf("direct report %d %s", rec.Code, rec.Body)
			}
			offered := false
			for _, route := range got.Routes {
				for _, visit := range route {
					if visit.Zone != 1 || !slices.Equal(visit.Notices, []string{"We’re unsure whether you can stop here."}) {
						t.Fatalf("unexpected visit %s", rec.Body)
					}
					offered = true
				}
			}
			if offered == missing {
				t.Fatalf("missing node %v, report %s", missing, rec.Body)
			}
		}
	})
	for _, stale := range []bool{false, true} {
		handler := sampleHandler(t, stale)
		const journey = `{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.1},"additional_time_seconds":`
		// Synthetic budgets exercise the same road above, outside and within
		// the allowance. Repeat the first to catch leaked per-request state.
		for _, seconds := range []string{"540", "0.1", "1800", "540"} {
			request := httptest.NewRequest(http.MethodPost, "/recommendations", strings.NewReader(journey+seconds+"}"))
			request.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, request)
			var got struct {
				Routes [][]struct {
					Zone            int32
					AdditionalZones []int32
					Notices         []string
				}
				RouteInfo []struct {
					ZoneDataStale *bool
					Stretch       bool
					Gain          []int32
				}
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.RouteInfo) != len(got.Routes) || strings.Contains(rec.Body.String(), "latitude") {
				t.Fatalf("bad report %d %s", rec.Code, rec.Body)
			}
			shared, individual := false, false
			for i, route := range got.Routes {
				info := got.RouteInfo[i]
				if info.ZoneDataStale == nil || *info.ZoneDataStale != stale {
					t.Fatalf("lost currency (stale %v): %s", stale, rec.Body)
				}
				// The cheaper independent walk already covers the first zone.
				// Only the other captures are a gain from stretching.
				group := len(route) == 1 && len(route[0].AdditionalZones) > 0
				stretch := seconds == "540" && group
				if info.Stretch != stretch || (stretch && !slices.Equal(info.Gain, []int32{2, 3})) || (!stretch && len(info.Gain) > 0) {
					t.Fatalf("incorrect explanation %s", rec.Body)
				}
				for _, visit := range route {
					if !slices.Equal(visit.Notices, []string{"We’re unsure whether you can stop here."}) {
						t.Fatalf("missing service warning: %s", rec.Body)
					}
					if len(route) != 1 || visit.Zone != 1 || (group && !slices.Equal(visit.AdditionalZones, []int32{2, 3})) {
						t.Fatalf("unexpected walk: %s", rec.Body)
					}
					shared = shared || group
					individual = individual || !group
				}
			}
			if len(got.Routes) == 0 || shared != (seconds != "0.1") || individual != (seconds == "540") {
				t.Fatalf("unexpected captures %s", rec.Body)
			}
		}
	}
	if *serveSample {
		handler := sampleHandler(t, false)
		server := &http.Server{Addr: "127.0.0.1:8080", Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
		t.Log("Synthetic stop report at http://127.0.0.1:8080. No real driving directions.")
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Fatal(err)
		}
	}
}
