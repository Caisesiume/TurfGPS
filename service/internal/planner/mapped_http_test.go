package planner_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestMappedWalkingHTTP(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		missingReturn, barred bool
	}{
		{name: "complete"},
		{name: "missing return", missingReturn: true},
		{name: "prohibited return connector", barred: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := !tc.missingReturn && !tc.barred
			req, open, evaluate, ranking, path := planner.MappedHTTPFixture(t, tc.missingReturn, tc.barred)
			// Inspect the actual evaluation used by the report.
			evaluated := false
			handler := reportHandler(req, open, func(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
				candidates, err := evaluate(ctx, b)
				for _, candidate := range candidates {
					evaluated = true
					c := candidate.Candidate()
					walk, measured := c.MeasuredWalk()
					_, priced := c.Estimate()
					if want {
						if c.Class() != planner.AccessParkAndWalk || !priced || !measured || walk.OutboundMetres != 12 || walk.RoundTrip != 24*time.Second {
							t.Errorf("class %v, priced %v, walk %+v", c.Class(), priced, walk)
						}
					} else if c.Class() != planner.AccessExcluded || priced || measured {
						t.Errorf("unexpected candidate %+v", c)
					}
				}
				return candidates, err
			}, ranking)
			request := httptest.NewRequest(http.MethodPost, "/recommendations", strings.NewReader(`{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.1},"additional_time_seconds":1800}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "application/vnd.turfgps.route+json, application/vnd.turfgps.walk-distance+json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, request)
			var got struct {
				RouteInfo []struct {
					Map struct {
						Zones []struct {
							ID   int32
							Walk *struct {
								Outbound, Return []planner.Point
								OutboundMetres   float64 `json:"outbound_metres"`
								ReturnMetres     float64 `json:"return_metres"`
							}
						}
					}
				}
				Routes [][]struct {
					Zone            int32
					AdditionalZones []int32
					Notices         []string
				}
			}
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Routes) == 0 || len(got.RouteInfo) != len(got.Routes) || !evaluated {
				t.Fatalf("report %d %s", rec.Code, rec.Body)
			}
			offered := false
			for i, route := range got.Routes {
				zones := got.RouteInfo[i].Map.Zones
				if len(zones) != len(route) {
					t.Fatal(rec.Body)
				}
				for _, z := range zones {
					back := slices.Clone(path)
					slices.Reverse(back)
					if z.ID != 1 || z.Walk == nil || z.Walk.OutboundMetres != 12 || z.Walk.ReturnMetres != 12 || !slices.Equal(z.Walk.Outbound, path) || !slices.Equal(z.Walk.Return, back) {
						t.Fatal(rec.Body)
					}
				}
				for _, visit := range route {
					if visit.Zone != 1 || len(visit.AdditionalZones) != 0 || !slices.Equal(visit.Notices, []string{"We’re unsure whether you can stop here."}) {
						t.Fatalf("unexpected visit %s", rec.Body)
					}
					offered = true
				}
			}
			if offered != want {
				t.Fatalf("offered %v, want %v: %s", offered, want, rec.Body)
			}
		})
	}
}
