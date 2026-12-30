package planner

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// MappedHTTPFixture exposes one synthetic service stop to the external HTTP test.
func MappedHTTPFixture(t *testing.T, missingReturn, barred bool) (Request, func() *Planner, EvaluatePromoted, AttributeRanking, []Point) {
	t.Helper()
	b, checks := chainFixture(t, 1)
	zones := b.road.Zones
	zones[0].Name = "Walk"
	zones[0].TypeID = new(int16(23))
	p, req := presentationFixture(t, nil, zones, nil)
	p.direct, p.stopping = b.planner.direct, b.planner.stopping
	if err := ZoneAgeBounds(time.Minute, time.Hour)(p); err != nil {
		t.Fatal(err)
	}
	open := func() *Planner {
		instance := *p
		instance.zones = &promotionCopy{ZoneCopy: currentSample{}, sets: [][]corridor.Zone{nil, zones, nil}}
		return &instance
	}

	target := Point{Latitude: zones[0].Latitude, Longitude: zones[0].Longitude}
	start := northBy(p.direct.metres)(shops)
	end := northBy(2 * p.direct.metres)(shops)
	// The engine supplies only the middle way in either direction.
	engine := walkEngine{p.routing, func(a, d Point) (PedestrianPath, error) {
		shape := []Point{start, end}
		if a == target && d == shops {
			shape = []Point{end, start}
		} else if a != shops || d != target {
			t.Fatalf("unexpected walk %v to %v", a, d)
		}
		return PedestrianPath{a, d, []Edge{{WayID: 43, Shape: shape}}}, nil
	}}
	p.routing = struct {
		walkEngine
		RouteOptions
	}{engine, p.routing.(RouteOptions)}
	// The walk starts on the same way as the car, with no inferred junction.
	service := b.road.Route.Legs[0].Edges[0].WayID
	full := []WalkSpan{{service, shops, start}, {43, start, end}, {44, end, target}}
	back := []WalkSpan{{44, target, end}, {43, end, start}, {service, start, shops}}
	if missingReturn {
		back = nil
	}
	provider := approachProvider{
		read: func(site GroundSite) ([]MappedApproach, error) {
			if site.Load != b.load || site.ZoneID != zones[0].ID || site.Stop.At != shops || site.Stop.DrivingWayID != service || site.Stop.Feature.Kind != MappedServiceRoad || site.Target != target {
				t.Fatalf("unexpected mapped site %+v", site)
			}
			return []MappedApproach{{Site: site, Outbound: slices.Clone(full), Return: slices.Clone(back)}}, nil
		},
		check: func(_ context.Context, site GroundSite, spans []WalkSpan) (WalkTerrain, error) {
			if site.Load != b.load || !slices.Equal(spans, full) {
				t.Fatal(site, spans)
			}
			terrain := WalkTerrain{Site: site, Drivable: true, Connected: true, AreasClear: true, Structures: StructuresClear, Barriers: BarriersClear, KnownSurface: true, CompleteProfile: true}
			for _, span := range spans {
				grade := &GroundGrade{site.Load, span, "survey", new(float64), new(float64)}
				terrain.Samples = append(terrain.Samples, WalkSample{span, grade, "stone"})
			}
			return terrain, nil
		},
	}

	_, maxSpeed := roadFixture(t)
	road := roadSample{p.markings, func(_ context.Context, load AccessLoad, id int64) (osmpbf.Way, error) {
		if load != b.load {
			t.Fatal(load)
		}
		return osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": maxSpeed}}, nil
	}}
	store := measuredStore{}
	store.AccessMarkings = p.markings
	store.footSource = func(_ context.Context, load AccessLoad, ids []int64) (PedestrianWayBatch, error) {
		if load != b.load {
			t.Fatal(load)
		}
		ways := map[int64]osmpbf.Way{}
		for _, id := range ids {
			tags := map[string]string{"highway": "footway"}
			if id == service {
				tags = map[string]string{"highway": "service", "maxspeed": maxSpeed}
			}
			if barred && id == 44 && ids[0] == 44 {
				tags["foot"] = "no"
			}
			ways[id] = osmpbf.Way{ID: id, Tags: tags}
		}
		return PedestrianWayBatch{Load: load, Ways: ways}, nil
	}
	store.distances = func(load AccessLoad, spans []WalkSpan) ([]float64, error) {
		if load != b.load || !slices.Equal(spans, full) {
			t.Fatal(load, spans)
		}
		return []float64{2, 7, 3}, nil
	}
	p.markings = struct {
		measuredStore
		stoppingWays
	}{store, road}

	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	car := takeoverTime(nil, false)
	timings, err := ProposedStopTimings(string(spec), p.stopping, car, car, "synthetic sample car actions")
	if err != nil {
		t.Fatal(err)
	}
	checks.road = nil
	checks.Manoeuvre = func(context.Context, StoppingPosition) (Manoeuvre, error) { return Roadside, nil }
	checks.Walking.SegmentMPS = func(float64, float64, string) float64 { return 1 }
	checks = checks.WithRouteServiceStops(sampleGround).WithMappedApproaches(provider)
	evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) { return verifiedLink(a, z), nil }, timings, nil, false)
	return req, open, evaluate, fixtureRanking(t, []int16{23, 22, 21, 16, 15, 14, 13, 9, 8, 6, 3}), []Point{shops, start, end, target}
}

func TestMappedWalkEditIsolation(t *testing.T) {
	req, open, evaluate, _, path := MappedHTTPFixture(t, false, false)
	req.AdditionalTimeLimit = testLimit(t, "1800")
	var selected PresentedAlternative
	err := open().PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) { return 1, nil }, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, offer := range offers {
			if len(offer.Stops) != 0 {
				selected = offer
			}
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	check := func(a PresentedAlternative) {
		t.Helper()
		zones, err := a.MapZones()
		if err != nil || len(zones) != 1 {
			t.Fatal(zones, err)
		}
		out, back := zones[0].Walk()
		want := slices.Clone(path)
		slices.Reverse(want)
		if !slices.Equal(out, path) || !slices.Equal(back, want) {
			t.Fatal(out, back)
		}
		clear(out)
		clear(back)
	}
	check(selected)
	r := startZoneReview(t, selected)
	next, removed, err := r.Reject(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if zones, err := removed.MapZones(); err != nil || len(zones) != 0 {
		t.Fatal(zones, err)
	}
	_, restored, err := next.Undo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	check(restored)
	check(selected)
}
