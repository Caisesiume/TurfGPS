package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type reportMap struct {
	clearAccess
	heldZoneCopy
}

func (reportMap) Route(_ context.Context, from, to planner.Point, _ []planner.Point) (planner.Route, error) {
	mid := planner.Point{Latitude: 59, Longitude: 18}
	shape := []planner.Point{from, to}
	duration := 30 * time.Second
	if from != mid && to != mid {
		shape = []planner.Point{from, mid, to}
		duration *= 2
	}
	return planner.Route{Duration: duration, Edges: []planner.Edge{{WayID: 1, Shape: shape}}}, nil
}
func (reportMap) ResolveDrivingStop(_ context.Context, p planner.StoppingPosition) (*planner.DrivingStop, error) {
	return &planner.DrivingStop{At: p.At, WayID: 1, NodeID: 3, JoinedWays: []int64{1, 2}}, nil
}
func (reportMap) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	return []corridor.Zone{
		{ID: 7, Latitude: 59, Longitude: 18, TypeID: new(int16(3))},
		{ID: 8, Latitude: 59.0001, Longitude: 18, TypeID: new(int16(6))},
	}, nil
}
func (reportMap) StoppingWay(context.Context, planner.AccessLoad, int64) (planner.StoppingWayEvidence, error) {
	return planner.StoppingWayEvidence{Way: osmpbf.Way{ID: 1, Tags: map[string]string{"highway": "service", "maxspeed": "5"}}, ServiceRestriction: planner.NoRestrictionRecorded, LevelTagsComplete: true}, nil
}
func (reportMap) PedestrianPath(_ context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	return planner.PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: []planner.Edge{{WayID: 2, Shape: []planner.Point{from, to}}}}, nil
}
func (reportMap) PedestrianWays(_ context.Context, l planner.AccessLoad, _ []int64) (planner.PedestrianWayBatch, error) {
	return planner.PedestrianWayBatch{Load: l, Ways: map[int64]osmpbf.Way{2: {ID: 2, Tags: map[string]string{"highway": "footway"}}}}, nil
}

func (reportMap) WalkingDistances(context.Context, planner.AccessLoad, []planner.WalkSpan) ([]float64, error) {
	return []float64{12}, nil
}

type reportWalks struct{ checked int32 }

func (*reportWalks) MappedApproaches(context.Context, planner.GroundSite) ([]planner.MappedApproach, error) {
	return nil, errors.New("unexpected gap")
}
func (w *reportWalks) CheckWalkTerrain(_ context.Context, s planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	w.checked = s.ZoneID
	height := 10.0
	grade := &planner.GroundGrade{Load: s.Load, Span: spans[0], Source: "test", StartMetres: &height, EndMetres: &height}
	return planner.WalkTerrain{Site: s, Drivable: true, Connected: true, AreasClear: true, KnownSurface: true, CompleteProfile: true,
		Structures: planner.StructuresClear, Barriers: planner.BarriersClear,
		Samples: []planner.WalkSample{{Span: spans[0], Surface: "paved", Ground: grade}}}, nil
}

func reportInputs(t *testing.T) recommendationInputs {
	t.Helper()
	return reportInputsWithMap(t, reportMap{})
}

func reportInputsWithMap(t *testing.T, m interface {
	planner.RoutingProvider
	planner.AccessMarkings
	planner.ZoneCopy
	planner.RoutingData
}) recommendationInputs {
	t.Helper()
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
	p, err := planner.New(m, m, m, m, planner.EndsWithin(1), planner.WithPromotionCap(2, "test"), planner.WithStoppingRoadPolicy(policy), planner.WithDirectTolerance(direct), planner.WithCorridor(width), planner.WithCeilingMultiplier(ceiling))
	must(err)
	rank, err := planner.NewAttributeRanking([]int16{3, 6, 8, 9, 13, 14, 15, 16, 21, 22, 23}, []float64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2}, 1, "test")
	must(err)
	threshold, err := planner.ParseGradientThreshold("0.1", "test")
	must(err)
	return recommendationInputs{
		Planner: p, Ranking: rank,
		Choose: func(context.Context, planner.Journey, []corridor.Zone, int) ([]int32, error) {
			return nil, errors.New("unexpected cap")
		},
		Checks: planner.AccessChecks{
			Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) { return false, nil },
			Labels:   planner.ConfidenceLabels{Supported: "supported", Uncertain: "uncertain"},
			Walking:  planner.WalkingModel{Threshold: threshold, ConfiguredMPS: 1, SegmentMPS: func(mps, _ float64, _ string) float64 { return mps }},
		},
		Ground: func(context.Context, planner.GroundSite) (planner.GroundEvidence, error) {
			return planner.GroundEvidence{}, nil
		},
		Walks: &reportWalks{},
		Between: func(context.Context, corridor.Zone, corridor.Zone) (planner.WalkingLeg, error) {
			return planner.WalkingLeg{}, errors.New("unexpected chain")
		},
		Timings: func(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.StopComponents, error) {
			return planner.StopComponents{Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second,
				ParkAndWalk: &planner.WalkComponents{ExitAndLock: time.Second, UnlockAndEnter: time.Second}}, nil
		},
		Notices: planner.RecommendationView{CandidateLimitNotice: "Limited", UnmappedApproachNotice: "Unmapped", IncompleteProfileNotice: "Incomplete"},
	}
}

func TestRecommendationSession(t *testing.T) {
	in := reportInputs(t)
	var ground int32
	in.Ground = func(_ context.Context, s planner.GroundSite) (planner.GroundEvidence, error) {
		ground = s.ZoneID
		return planner.GroundEvidence{}, nil
	}
	calls := 0
	var loadErr error
	open := openRecommendations(func(ctx context.Context, r planner.Request) (recommendationInputs, error) {
		calls++
		limit, _ := planner.ParseTimeLimit("120")
		if _, ok := ctx.Deadline(); !ok || r.AdditionalTimeLimit != limit {
			t.Fatal("missing deadline or wrong request")
		}
		return in, loadErr
	})
	h := httpapi.NewHandler(nil, httpapi.WithPlanTimeout(time.Second), httpapi.WithRecommendations(open))
	post := func(want int) {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(`{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},"additional_time_seconds":120}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || (loadErr != nil && strings.Contains(w.Body.String(), loadErr.Error())) {
			t.Fatalf("status %d: %s, ground %d walks %+v", w.Code, w.Body, ground, in.Walks)
		}
		if want == http.StatusOK {
			var report struct {
				Routes [][]struct {
					Zone    int32
					Notices []string
				}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Routes) != 1 || len(report.Routes[0]) != 1 || report.Routes[0][0].Zone != 8 || len(report.Routes[0][0].Notices) == 0 {
				t.Fatalf("expected only the verified walk with a stopping disclosure: %s", w.Body)
			}
		}
	}
	post(200)
	if ground != 7 || in.Walks.(*reportWalks).checked != 8 {
		t.Fatalf("ground %d walks %+v", ground, in.Walks)
	}
	loadErr = errors.New("private provider failure")
	post(503)
	loadErr = nil
	in.Ground = nil
	post(503)
	if calls != 3 {
		t.Fatalf("loaded %d sessions", calls)
	}
}

func TestRecommendationIncomplete(t *testing.T) {
	valid := reportInputs(t)
	for name, omit := range map[string]func(*recommendationInputs){
		"planner":          func(i *recommendationInputs) { i.Planner = nil },
		"selection":        func(i *recommendationInputs) { i.Choose = nil },
		"labels":           func(i *recommendationInputs) { i.Checks.Labels = planner.ConfidenceLabels{} },
		"gradient":         func(i *recommendationInputs) { i.Checks.Walking.Threshold = planner.GradientThreshold{} },
		"speed adjustment": func(i *recommendationInputs) { i.Checks.Walking.SegmentMPS = nil },
		"ranking":          func(i *recommendationInputs) { i.Ranking = planner.AttributeRanking{} },
		"walks":            func(i *recommendationInputs) { i.Walks = nil },
		"both strategies":  func(i *recommendationInputs) { i.CheckedPrefixes = true },
		"between":          func(i *recommendationInputs) { i.Between = nil },
		"timings":          func(i *recommendationInputs) { i.Timings = nil },
		"exclusions":       func(i *recommendationInputs) { i.Checks.Excluded = nil },
		"walking speed":    func(i *recommendationInputs) { i.Checks.Walking.ConfiguredMPS = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			in := valid
			omit(&in)
			open := openRecommendations(func(context.Context, planner.Request) (recommendationInputs, error) { return in, nil })
			if session, err := open(t.Context(), planner.Request{}); err == nil || session.Evaluate != nil {
				t.Fatal("opened incomplete session")
			}
		})
	}
}
