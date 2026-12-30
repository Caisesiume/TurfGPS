package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type namedReportMap struct{ reportMap }

func (m namedReportMap) ZonesInCorridor(ctx context.Context, line []corridor.Point, width float64) ([]corridor.Zone, error) {
	// Only the final leg offers candidates, so its start determines the walk.
	if line[len(line)-1].Longitude != 18.01 {
		return nil, nil
	}
	zones, err := m.reportMap.ZonesInCorridor(ctx, line, width)
	for i, z := range zones {
		switch z.ID {
		case 7:
			zones[i].Name = "Road"
		case 8:
			zones[i].Name = "Sjöpark"
			if line[0].Longitude == 18.003 {
				zones[i].ID, zones[i].Name = 9, "East"
			}
		}
	}
	return zones, err
}

// A bend away from the stop distinguishes checked geometry from a line through pins.
func (m namedReportMap) Route(ctx context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	route, err := m.reportMap.Route(ctx, from, to, avoid)
	if err == nil && len(route.Edges[0].Shape) == 3 {
		route.Edges[0].Shape = slices.Insert(route.Edges[0].Shape, 1, planner.Point{Latitude: 59.0002, Longitude: 17.995})
	}
	return route, err
}

func TestMappedRankedRecommendation(t *testing.T) {
	in := reportInputs(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	must(err)
	policy, err := planner.ParseStoppingRoadPolicy("5", "test", string(spec))
	must(err)
	direct, err := planner.ParseDirectTolerance("0", "test")
	must(err)
	width, err := planner.ParseCorridor("25", "50", "1", "test")
	must(err)
	ceiling, err := planner.ParseCeilingMultiplier("1", "test")
	must(err)
	// Only one candidate can advance. The requested order must promote
	// the walk to zone 8 ahead of zone 7 at the driving stop.
	m := namedReportMap{}
	in.Planner, err = planner.New(m, m, m, m, planner.EndsWithin(1), planner.WithPromotionCap(1, "test"),
		planner.WithStoppingRoadPolicy(policy), planner.WithDirectTolerance(direct),
		planner.WithCorridor(width), planner.WithCeilingMultiplier(ceiling))
	must(err)
	open := openRecommendations(func(_ context.Context, r planner.Request) (recommendationInputs, error) {
		rank, err := planner.NewAttributeRanking(r.AttributeOrder, []float64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2}, 1, "test")
		in.Ranking, in.Choose = rank, rank.SelectCandidates
		return in, err
	})
	h := httpapi.NewHandler(nil, httpapi.WithPlanTimeout(time.Second), httpapi.WithRecommendations(open))
	const body = `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},
 "additional_time_seconds":120,"attribute_order":[6,3,8,9,13,14,15,16,21,22,23]}`
	const mapped = "application/vnd.turfgps.route+json, application/json"
	post := func(body, accept string) *httptest.ResponseRecorder {
		t.Helper()
		in.Walks.(*reportWalks).checked = 0
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		return w
	}
	w := post(body, mapped)
	var report struct {
		Routes [][]struct {
			Zone    int32
			Notices []string
		}
		RouteInfo []struct{ Map map[string]any }
	}
	must(json.Unmarshal(w.Body.Bytes(), &report))
	if len(report.Routes) != 1 || len(report.Routes[0]) != 1 || len(report.RouteInfo) != 1 {
		t.Fatalf("want one route with one stop: %s", w.Body)
	}
	stop := report.Routes[0][0]
	if stop.Zone != 8 || len(stop.Notices) == 0 || in.Walks.(*reportWalks).checked != 8 {
		t.Fatalf("want checked walk and stopping notice for zone 8: %s", w.Body)
	}
	const expected = `{
 "legs":[{"shape":[
  {"latitude":59,"longitude":17.99},{"latitude":59.0002,"longitude":17.995},
  {"latitude":59,"longitude":18},{"latitude":59,"longitude":18.01}]}],
 "zones":[{"id":8,"name":"Sjöpark","latitude":59.0001,"longitude":18,
 "stop":{"latitude":59,"longitude":18},
 "walk":{
  "outbound":[{"latitude":59,"longitude":18},{"latitude":59.0001,"longitude":18}],
  "return":[{"latitude":59.0001,"longitude":18},{"latitude":59,"longitude":18}]}}]}`
	var want map[string]any
	must(json.Unmarshal([]byte(expected), &want))
	if !reflect.DeepEqual(report.RouteInfo[0].Map, want) {
		t.Fatalf("want checked route map %s, got %s", expected, w.Body)
	}

	for _, tc := range []struct {
		point string
		zone  int32
	}{
		{`{"latitude":59,"longitude":18.002}`, 8},
		{`{"latitude":59,"longitude":18.003}`, 9},
	} {
		const via = `{"latitude":59,"longitude":17.998}`
		placed := strings.TrimSuffix(body, "}") + `,"intermediates":[` + via + `],"placed_stops":[{"after":1,"at":` + tc.point + `,"access_confirmed_at":` + tc.point + `}]}`
		w := post(placed, mapped)
		report.RouteInfo = nil
		must(json.Unmarshal(w.Body.Bytes(), &report))
		if len(report.RouteInfo) == 0 || in.Walks.(*reportWalks).checked != tc.zone {
			t.Fatalf("want freshly checked zone %d: %s", tc.zone, w.Body)
		}
		var locations []any
		must(json.Unmarshal([]byte(`[{"latitude":59,"longitude":17.99},`+via+`,`+tc.point+`,{"latitude":59,"longitude":18.01}]`), &locations))
		var suggested []int32
		for _, info := range report.RouteInfo {
			m := info.Map
			if len(m) != 4 || !reflect.DeepEqual(m["locations"], locations) || !reflect.DeepEqual(m["placed_stop_indices"], []any{float64(2)}) {
				t.Errorf("wrong checked visits: %v, %v", m["locations"], m["placed_stop_indices"])
			}
			for _, zone := range m["zones"].([]any) {
				suggested = append(suggested, int32(zone.(map[string]any)["id"].(float64)))
			}
		}
		if !slices.Equal(suggested, []int32{tc.zone}) {
			t.Fatalf("wrong suggested zones: %v", suggested)
		}
		plain := post(placed, "application/json").Body.String()
		for _, key := range []string{`"map"`, `"locations"`, `"placed_stop_indices"`, `"latitude"`, `"longitude"`} {
			if strings.Contains(plain, key) {
				t.Fatalf("unexpected %s in notice report: %s", key, plain)
			}
		}
	}
}
