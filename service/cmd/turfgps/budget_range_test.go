package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// FR-040: interior examples near both ends of SPECIFICATION.md § User time constraints.
func TestRecommendationOrdinaryBudgets(t *testing.T) {
	checkRecommendationBudgets(t, "673.125", "10387.875")
}

// FR-057: beyond the ordinary range, then seven times as much.
func TestRecommendationLargeBudgets(t *testing.T) {
	checkRecommendationBudgets(t, "90060.126000003", "630420.882000021")
}

func checkRecommendationBudgets(t *testing.T, limits ...string) {
	t.Helper()
	for _, seconds := range limits {
		t.Run(seconds, func(t *testing.T) {
			target, err := time.ParseDuration(seconds + "s")
			if err != nil {
				t.Fatal(err)
			}
			// reportInputs uses a unit ceiling multiplier. Only the stop cost
			// changes between requests, so even a one-tick adjustment matters.
			fit := planWithStopCost(t, seconds, target)
			if len(fit.Routes) != 1 || len(fit.Routes[0]) != 1 || fit.Routes[0][0].Zone != 8 ||
				len(fit.RouteInfo) != 1 || fit.RouteInfo[0].AdditionalTimeSeconds != seconds || fit.RouteInfo[0].Stretch {
				t.Fatalf("expected exact fit, got %+v", fit)
			}
			over := planWithStopCost(t, seconds, target+time.Nanosecond)
			if len(over.Routes) != 0 || len(over.RouteInfo) != 0 {
				t.Fatalf("over-budget stop offered: %+v", over)
			}
		})
	}
}

type budgetReport struct {
	Routes    [][]struct{ Zone int32 }
	RouteInfo []struct {
		AdditionalTimeSeconds string
		Stretch               bool
	}
}

func planWithStopCost(t *testing.T, seconds string, cost time.Duration) budgetReport {
	t.Helper()
	want, err := planner.ParseTimeLimit(seconds)
	if err != nil {
		t.Fatal(err)
	}

	in := reportInputs(t)
	timings := in.Timings
	in.Timings = func(ctx context.Context, z corridor.Zone, pos planner.StoppingPosition, road planner.StoppingRoad, class planner.AccessClass) (planner.StopComponents, error) {
		parts, err := timings(ctx, z, pos, road, class)

		// Zone 8 costs 53s in reportInputs before we extend its buffer.
		const fixtureCost = 53 * time.Second
		parts.Buffer += cost - fixtureCost
		return parts, err
	}
	open := openRecommendations(func(_ context.Context, req planner.Request) (recommendationInputs, error) {
		if req.AdditionalTimeLimit != want {
			t.Fatalf("planner received %+v, want %+v", req.AdditionalTimeLimit, want)
		}
		return in, nil
	})
	h := httpapi.NewHandler(nil, httpapi.WithPlanTimeout(time.Second), httpapi.WithRecommendations(open))
	body := `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},"additional_time_seconds":` + seconds + "}"
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var report budgetReport
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Routes == nil || report.RouteInfo == nil {
		t.Fatalf("stop cost %v: %d %s", cost, w.Code, w.Body)
	}
	return report
}
