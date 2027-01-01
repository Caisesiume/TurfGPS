package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const mapAccept = "application/vnd.turfgps.route+json, application/json"

func TestRecommendationMapOptIn(t *testing.T) {
	const vendor = "application/vnd.turfgps.route+json"
	for accept, want := range map[string]bool{
		"": false, "*/*": false, "application/json": false, vendor + "-other": false,
		vendor + ";q=0, application/json": false, vendor + ", application/json": true,
	} {
		var out bytes.Buffer
		show := recommendationReport(&out, http.Header{"Accept": {accept}}, 0)
		// Missing geometry is acceptable only for a notice-only client.
		err := show(t.Context(), []planner.PresentedAlternative{{}}, "")
		if got := errors.Is(err, errRouteMap); got != want || (err == nil) == want {
			t.Errorf("%q: opt-in = %v", accept, got)
		}
	}
}

func TestRecommendationMapRefusals(t *testing.T) {
	p := planner.Point{Latitude: 58, Longitude: 12}
	for _, tc := range []struct {
		leg     planner.Leg
		private bool
	}{
		{planner.Leg{Warned: true}, true}, {planner.Leg{Marked: []planner.Marked{{}}}, true},
		{planner.Leg{}, false}, {planner.Leg{Shape: []planner.Point{p}}, false},
		{planner.Leg{Shape: []planner.Point{p, {Longitude: 181}}}, false},
	} {
		var out bytes.Buffer
		offers := []planner.PresentedAlternative{
			{Journey: planner.Journey{Locations: []planner.Point{{}, p}, Legs: []planner.Leg{{Shape: []planner.Point{{}, p}}}}},
			{Journey: planner.Journey{Locations: []planner.Point{p, {}}, Legs: []planner.Leg{tc.leg}}},
		}
		err := mappedReport(&out, 0, mapFeatures{})(t.Context(), offers, "")
		if err == nil || errors.Is(err, errWarning) != tc.private || out.Len() != 0 {
			t.Errorf("leg %+v: %v, %s", tc.leg, err, &out)
		}
	}
}

func TestRecommendationMapRequiresCheckedPlacement(t *testing.T) {
	a, b := planner.Point{}, planner.Point{Latitude: 58}
	offers := []planner.PresentedAlternative{{Journey: planner.Journey{
		Locations: []planner.Point{a, b}, Legs: []planner.Leg{{Shape: []planner.Point{a, b}}},
	}}}
	var out bytes.Buffer
	show := mappedReport(&out, 1, mapFeatures{})
	if err := show(t.Context(), offers, ""); !errors.Is(err, errRouteMap) || out.Len() != 0 {
		t.Fatal("missing placement", err, &out)
	}
	offers[0].Journey.Legs[0].Warned = true
	if err := show(t.Context(), offers, ""); !errors.Is(err, errWarning) || out.Len() != 0 {
		t.Fatal("private warning must take precedence", err, &out)
	}
}

func TestRecommendationMapWire(t *testing.T) {
	a, b, c := planner.Point{Latitude: 57, Longitude: 11}, planner.Point{Latitude: 58, Longitude: 12}, planner.Point{Latitude: 59, Longitude: 13}
	offers := []planner.PresentedAlternative{
		{JourneyTotal: time.Second + 1, Stretch: true, Gain: []int32{7},
			Journey: planner.Journey{ZoneDataStale: true, Locations: []planner.Point{a, c},
				Legs: []planner.Leg{{Shape: []planner.Point{a, b, c}, Edges: []planner.Edge{{WayID: 123}}}}}},
		{Journey: planner.Journey{Locations: []planner.Point{c, b, a}, Legs: []planner.Leg{{Shape: []planner.Point{c, b}}, {Shape: []planner.Point{b, a}}}}},
	}
	var plain, mapped bytes.Buffer
	if err := recommendationReport(&plain, nil, 0)(t.Context(), offers, "limit"); err != nil {
		t.Fatal(err)
	}
	if err := recommendationReport(&mapped, http.Header{"Accept": {mapAccept}}, 0)(t.Context(), offers, "limit"); err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	if json.Unmarshal(plain.Bytes(), &want) != nil || json.Unmarshal(mapped.Bytes(), &got) != nil {
		t.Fatal(&plain, &mapped)
	}
	for i, raw := range got["routeInfo"].([]any) {
		info := raw.(map[string]any)
		m := info["map"].(map[string]any)
		delete(info, "map")
		legs := m["legs"].([]any)
		if len(m) != 2 || len(m["zones"].([]any)) != 0 || len(legs) != len(offers[i].Journey.Legs) {
			t.Fatal(m)
		}
		for j, l := range legs {
			shape := []any{}
			for _, p := range offers[i].Journey.Legs[j].Shape {
				shape = append(shape, map[string]any{"latitude": p.Latitude, "longitude": p.Longitude})
			}
			if !reflect.DeepEqual(l, map[string]any{"shape": shape}) {
				t.Fatal(l)
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(&mapped, &plain)
	}
}

func TestRecommendationMapZoneOrder(t *testing.T) {
	stop := planner.Point{Latitude: 57, Longitude: 11}
	next := planner.Point{Latitude: 58, Longitude: 12}
	j := planner.Journey{Locations: []planner.Point{stop, next}, Legs: []planner.Leg{{Shape: []planner.Point{stop, next}}}}
	zones := []planner.MapZone{
		{ID: 8, Name: "First", Point: planner.Point{Latitude: 57.001, Longitude: 11}, Stop: stop},
		{ID: 3, Name: "Shared", Point: planner.Point{Latitude: 57, Longitude: 11.002}, Stop: stop},
		{ID: 6, Name: "Last", Point: next, Stop: next},
	}
	m, err := encodeRecommendationMap(j, zones, 0, mapFeatures{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m.Zones)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[
 {"id":8,"name":"First","latitude":57.001,"longitude":11,"stop":{"latitude":57,"longitude":11}},
 {"id":3,"name":"Shared","latitude":57,"longitude":11.002,"stop":{"latitude":57,"longitude":11}},
 {"id":6,"name":"Last","latitude":58,"longitude":12,"stop":{"latitude":58,"longitude":12}}
 ]`
	var gotJSON, wantJSON any
	if json.Unmarshal(raw, &gotJSON) != nil || json.Unmarshal([]byte(want), &wantJSON) != nil || !reflect.DeepEqual(gotJSON, wantJSON) {
		t.Fatalf("wire zones %s", raw)
	}

	// A legacy offer without source evidence can still provide notices.
	offers := []planner.PresentedAlternative{{Journey: j, Stops: []planner.PresentedStop{
		{Stop: planner.Stop{Zone: 8, At: stop}, AccessNotices: []string{"unverified"}},
	}}}
	var plain, mapped bytes.Buffer
	if err := safeReport(&plain)(t.Context(), offers, ""); err != nil || !bytes.Contains(plain.Bytes(), []byte("unverified")) {
		t.Fatal(err, &plain)
	}
	if err := mappedReport(&mapped, 0, mapFeatures{})(t.Context(), offers, ""); err == nil || mapped.Len() != 0 {
		t.Fatal("missing zone evidence", err, &mapped)
	}
}
