package planner

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestMapZonesSharedAndFallback(t *testing.T) {
	limit := baselineBatch().options(home, shops)[0].Duration
	for _, fallback := range []bool{false, true} {
		zones := []corridor.Zone{
			{ID: 7, Name: "Seven", Latitude: 57, Longitude: 11},
			{ID: 8, Name: "Eight", Latitude: 58, Longitude: 12},
			{ID: 9, Name: "Unused"},
		}
		p, req := presentationFixture(t, []corridor.Zone{{ID: 7, Name: "Other road"}}, zones, nil)
		setTestCap(t, p, len(zones))
		req.AdditionalTimeLimit = testLimit(t, journeySeconds(limit))
		evaluate := func(_ context.Context, b DetourBase) ([]DetourCandidate, error) {
			if len(b.road.Zones) != 3 {
				return nil, nil
			}
			cost := limit
			if fallback {
				cost += time.Second
			}
			shared := admittedFixture(b, []Stop{{Zone: 8, At: shops, Time: cost, additional: &walkCaptures{ids: []int32{7}}}})
			shared[0].individuals = admittedFixture(b, []Stop{{Zone: 8, At: shops, Time: cost}, {Zone: 7, At: shops, Time: limit}})
			return shared, nil
		}
		want := []MapZone{
			{8, "Eight", Point{Latitude: 58, Longitude: 12}, shops, nil, zoneFacts{id: 8, selected: true}},
			{7, "Seven", Point{Latitude: 57, Longitude: 11}, shops, nil, zoneFacts{id: 7, selected: true, timed: fallback}},
		}
		for i, z := range want {
			want[i].facts.name, want[i].facts.point, want[i].facts.stop = z.Name, z.Point, z.Stop
			want[i].facts.stopTime = limit
		}
		if fallback {
			want = want[1:]
			want[0].facts.marginal = limit
		}
		found := false
		view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
			for _, a := range offers {
				got, err := a.MapZones()
				if err != nil || got == nil {
					t.Fatalf("map: %v %v", got, err)
				}
				if len(a.Stops) == 0 {
					if len(got) != 0 {
						t.Fatal("unexpected zones")
					}
					continue
				}
				found = true
				if !slices.Equal(got, want) {
					t.Fatalf("fallback %v: got %v want %v", fallback, got, want)
				}
				got[0].Name = "changed"
				again, err := a.MapZones()
				if err != nil || !slices.Equal(again, want) {
					t.Fatal("map changed across calls")
				}
			}
			return nil
		}}
		err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) { return 1, nil }, view)
		if err != nil || !found {
			t.Fatalf("fallback %v: missing visit, %v", fallback, err)
		}
	}
}

func TestMapZonesMissingOrAmbiguous(t *testing.T) {
	for _, zones := range [][]corridor.Zone{nil, {{ID: 1, Name: " "}}, {{ID: 1, Name: "A", Latitude: 91}}, {{ID: 1, Name: "A"}, {ID: 1, Name: "B"}}} {
		shown := false
		view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
			shown = true
			if got, err := offers[0].MapZones(); err == nil || got != nil {
				t.Errorf("accepted %v: %v", zones, got)
			}
			return nil
		}}
		if err := view.showOffers(t.Context(), []Alternative{{Stops: []Stop{{Zone: 1, At: shops}}}}, "", Promotion{Zones: zones}); err != nil || !shown {
			t.Fatalf("legacy presentation failed: %v", err)
		}
	}
}

func TestMapZonesStopOrder(t *testing.T) {
	road := Promotion{Zones: []corridor.Zone{
		{ID: 1, Name: "First", Latitude: 57, Longitude: 11},
		{ID: 2, Name: "Second", Latitude: 58, Longitude: 12},
	}}
	alt := Alternative{Stops: []Stop{{Zone: 2, At: home}, {Zone: 1, At: shops}}}
	view := RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		got, err := offers[0].MapZones()
		want := []MapZone{
			{2, "Second", Point{Latitude: 58, Longitude: 12}, home, nil, zoneFacts{id: 2, selected: true}},
			{1, "First", Point{Latitude: 57, Longitude: 11}, shops, nil, zoneFacts{id: 1, selected: true}},
		}
		for i, z := range want {
			want[i].facts.name, want[i].facts.point, want[i].facts.stop = z.Name, z.Point, z.Stop
		}
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v, %v want %v", got, err, want)
		}
		return nil
	}}
	if err := view.showOffers(t.Context(), []Alternative{alt}, "", road); err != nil {
		t.Fatal(err)
	}
}

func TestMapWalkBelongsToSelectedVisit(t *testing.T) {
	target := Point{Latitude: 58, Longitude: 12}
	zones := promotedZones{
		1: {ID: 1, Name: "One", Point: target},
		2: {ID: 2, Name: "Two", Point: home},
	}
	visit := func(s Stop) PresentedAlternative {
		return PresentedAlternative{Stops: []PresentedStop{{Stop: s, mapZones: zones.forStop(s)}}}
	}
	makeStop := func(mid Point) Stop {
		site := GroundSite{ZoneID: 1, Stop: StoppingPosition{At: shops}, Target: target}
		trace := WalkTrace{
			Outbound: PedestrianPath{Edges: []Edge{{WayID: 1, Shape: []Point{shops, mid, target}}}},
			Return:   PedestrianPath{Edges: []Edge{{WayID: 1, Shape: []Point{target, mid, shops}}}},
		}
		path := trace.mapPath(site)
		clear(trace.Outbound.Edges[0].Shape)
		clear(trace.Return.Edges[0].Shape)
		return Stop{Zone: 1, At: shops, access: AccessParkAndWalk, path: path}
	}
	other := Point{Latitude: 57.5, Longitude: 11.5}
	first, second := makeStop(home), makeStop(other)
	for s, mid := range map[Stop]Point{second: other, first: home} {
		got, err := visit(s).MapZones()
		if err != nil {
			t.Fatal(err)
		}
		out, back := got[0].Walk()
		if !slices.Equal(out, []Point{shops, mid, target}) || !slices.Equal(back, []Point{target, mid, shops}) {
			t.Fatal(out, back)
		}
	}
	missing, direct, shared, moved, changed := first, first, first, first, first
	missing.path = nil
	direct.access = AccessDirectRoad
	shared.additional = &walkCaptures{ids: []int32{2}}
	moved.At = other
	changed.Zone = 2
	for _, s := range []Stop{missing, direct, shared, moved, changed} {
		got, err := visit(s).MapZones()
		if err != nil {
			t.Fatal(err)
		}
		for _, z := range got {
			if out, back := z.Walk(); out != nil || back != nil {
				t.Fatal(s, out, back)
			}
		}
	}
	z := zones[1]
	z.Point = other
	zones[1] = z
	got, err := visit(first).MapZones()
	if err != nil {
		t.Fatal(err)
	}
	if out, back := got[0].Walk(); out != nil || back != nil {
		t.Fatal(out, back)
	}
}
