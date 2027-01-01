package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// One unavoidable marked way between two public ways. The parking
// position is a shape vertex inside the marked edge, not a junction.
type visitRoad struct {
	gatedRouting
	clearAccess
	zoneCopy
	unmarked bool
	mixed    bool
}

var visitAt = planner.Point{Latitude: 57, Longitude: 11.002}

var clearVisitAt = planner.Point{Latitude: 57, Longitude: 11.006}

func (visitRoad) Route(ctx context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	if len(avoid) > 0 {
		return gatedRouting{}.Route(ctx, from, to, avoid)
	}
	if to.Longitude == 11.008 {
		return planner.Route{Duration: time.Minute, Edges: []planner.Edge{{WayID: 10, Shape: []planner.Point{from, clearVisitAt, to}}}}, nil
	}
	a, b := planner.Point{Latitude: 57, Longitude: 11.001}, planner.Point{Latitude: 57, Longitude: 11.003}
	return planner.Route{Duration: time.Minute, Edges: []planner.Edge{
		{WayID: 1, Shape: []planner.Point{from, a}},
		{WayID: 9, Shape: []planner.Point{a, visitAt, b}},
		{WayID: 2, Shape: []planner.Point{b, to}},
	}}, nil
}

func (road visitRoad) Crossings(_ context.Context, edges []planner.Edge) ([]planner.Crossing, error) {
	if road.unmarked {
		return nil, nil
	}
	for i, e := range edges {
		if e.WayID == 9 {
			return []planner.Crossing{{Edge: i, Kind: "way", OSMType: "w", OSMID: 9}}, nil
		}
	}
	return nil, nil
}

func (road visitRoad) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	zones := []corridor.Zone{{ID: 7, Name: "VisitPark", Latitude: visitAt.Latitude, Longitude: visitAt.Longitude}}
	if road.mixed {
		zones = append(zones, corridor.Zone{ID: 8, Name: "PublicPark", Latitude: clearVisitAt.Latitude, Longitude: clearVisitAt.Longitude})
	}
	return zones, nil
}

func (visitRoad) ResolveDrivingStop(_ context.Context, pos planner.StoppingPosition) (*planner.DrivingStop, error) {
	return &planner.DrivingStop{At: pos.At, WayID: visitWay(pos.At)}, nil
}

func visitWay(at planner.Point) int64 {
	if at == clearVisitAt {
		return 10
	}
	return 9
}

func (visitRoad) StoppingWay(_ context.Context, _ planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	return planner.StoppingWayEvidence{Way: osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": "20"}}, ServiceRestriction: planner.NoRestrictionRecorded, LevelTagsComplete: true}, nil
}

func (road visitRoad) visitCandidates(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
	checks := planner.AccessChecks{
		Labels: planner.ConfidenceLabels{Supported: "supported", Uncertain: "uncertain"},
		Identify: func(context.Context, corridor.Zone) (planner.StopFeature, *planner.Point, error) {
			at := visitAt
			return planner.StopFeature{Kind: planner.MappedParking, OSMType: "w", OSMID: 42, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}, &at, nil
		},
		WalkingPosition: func(context.Context, corridor.Zone, planner.StoppingPosition) (planner.StopFeature, *planner.Point, error) {
			return planner.StopFeature{}, nil, nil
		},
		Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) { return false, nil },
		Direct: func(_ context.Context, _ corridor.Zone, pos planner.StoppingPosition) (planner.AccessValidation, error) {
			return planner.AccessValidation{
				Class: planner.AccessDirectRoad, Drivable: true, DirectWayID: 9, LevelsCompatible: true, BarrierFree: true,
				Connection: &planner.AccessConnection{From: pos, To: visitAt},
				Terrain: planner.TerrainEvidence{
					MappedTerrain: true, KnownSurface: true, KnownBarriers: true, ClearStructures: true,
					KnownLevels: true, ConnectedPath: true, CompleteProfile: true, RoutedDistance: true,
				},
			}, nil
		},
		BasePrice: func(_ context.Context, z corridor.Zone, pos planner.StoppingPosition, _ planner.StoppingRoad, _ planner.AccessClass) (planner.Stop, error) {
			return planner.Stop{Zone: z.ID, At: pos.At, Time: time.Minute}, nil
		},
	}
	// The clear visit needs the retained classification from route discovery.
	if road.mixed {
		checks = checks.WithRouteServiceStops(visitGround)
	}
	return b.ClassifyAccess(ctx, checks)
}

func visitGround(_ context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
	id := int64(site.ZoneID) * 10
	w := osmpbf.Way{ID: id, Nodes: []int64{id, id + 1, id + 2, id}, Tags: map[string]string{"area:highway": "service"}}
	surface, _ := planner.GroundWay(site.Load, w)
	x, y := site.Stop.At.Longitude, site.Stop.At.Latitude
	g := &planner.GroundGeometry{Load: site.Load, Ways: map[int64]osmpbf.Way{id: w}, Nodes: map[int64]osmpbf.Node{
		id:     {ID: id, Longitude: x - 0.0001, Latitude: y - 0.0001},
		id + 1: {ID: id + 1, Longitude: x + 0.0001, Latitude: y - 0.0001},
		id + 2: {ID: id + 2, Longitude: x, Latitude: y + 0.0001},
	}}
	return planner.GroundEvidence{Site: site, Drivable: true, KnownSurface: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Surface: surface, Geometry: g, ConflictsClear: true, CompatibleTerrain: true, CompleteProfile: true}, nil
}

func TestPrivateVisitHTTP(t *testing.T) {
	const source = "synthetic visit"
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := planner.ParseStoppingRoadPolicy("30", source, string(spec))
	if err != nil {
		t.Fatal(err)
	}
	width, err := planner.ParseCorridor("16", "840", "4", source)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := planner.ParseDirectTolerance("2", source)
	if err != nil {
		t.Fatal(err)
	}
	ceiling, err := planner.ParseCeilingMultiplier("1", source)
	if err != nil {
		t.Fatal(err)
	}
	ranking, err := planner.NewAttributeRanking([]int16{3, 6, 8, 9, 13, 14, 15, 16, 21, 22, 23}, []float64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2}, 1, source)
	if err != nil {
		t.Fatal(err)
	}
	const body = `{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.004},"additional_time_seconds":180}`
	const media = "application/vnd.turfgps.private-visits+json"
	const optIn = mapAccept + ", " + media
	// Replay this same response in the browser's live journey tests.
	want, err := os.ReadFile("../../../web/src/testdata/private-visits.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, accept      string
		enabled, unmarked bool
		status            int
		contentType       string
		mixed             bool
	}{
		{"ordinary request", mapAccept, true, false, 422, "", false},
		{"release held", optIn, false, false, 422, "", false},
		{"verified visit", optIn, true, false, 200, media, false},
		{"mixed visits", optIn, true, false, 200, media, true},
		{"mixed with review requested", optIn + ", application/vnd.turfgps.review+json", true, false, 200, media, true},
		{"mixed release held", optIn, false, false, 422, "", true},
		{"ordinary road", optIn, true, true, 200, "application/json", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			road := visitRoad{zoneCopy: zoneCopy{held: true}, unmarked: tc.unmarked, mixed: tc.mixed}
			p, err := planner.New(road, road, road, road,
				planner.EndsWithin(1), planner.AvoidUpTo(3), planner.WithPromotionCap(2, source),
				planner.WithCorridor(width), planner.WithDirectTolerance(direct),
				planner.WithStoppingRoadPolicy(policy), planner.WithCeilingMultiplier(ceiling))
			if err != nil {
				t.Fatal(err)
			}
			handler := NewHandler(nil, WithPlanTimeout(time.Second), WithRecommendations(func(context.Context, planner.Request) (RecommendationSession, error) {
				return RecommendationSession{Planner: p, Evaluate: road.visitCandidates, Ranking: ranking, PrivateVisits: tc.enabled}, nil
			}))
			request := body
			if tc.mixed {
				request = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
			}
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(request))
			r.Header.Set("Accept", tc.accept)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("want %d, got %d %s", tc.status, w.Code, w.Body)
			}
			if got := w.Header().Get("Content-Type"); tc.contentType != "" && got != tc.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tc.contentType)
			}
			if tc.contentType == media && tc.mixed {
				const access = `"private_access":{"warnings":[{"leg":0,"marked":[{"kind":"way","osm_type":"w","osm_id":"9","from":1,"to":3}]}],"visits":[{"zone":7,"leg":0,"vertex":2,"mark":0},{"zone":8,"leg":1,"vertex":1,"mark":null}]}`
				if !strings.Contains(w.Body.String(), access) || strings.Contains(w.Body.String(), "review") {
					t.Errorf("unexpected mixed report %s", w.Body)
				}
			} else if tc.contentType == media {
				if w.Body.String() != strings.TrimSpace(string(want))+"\n" {
					t.Errorf("unexpected private report %s", w.Body)
				}
			} else if strings.Contains(w.Body.String(), "private_access") {
				t.Errorf("unexpected private access data %s", w.Body)
			}
		})
	}
}
