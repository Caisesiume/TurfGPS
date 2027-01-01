package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func privateLegFixture() planner.Leg {
	return planner.Leg{Warned: true, Shape: []planner.Point{{}, {Latitude: 1}, {Latitude: 2}}, Marked: []planner.Marked{
		{Kind: "barrier", OSMType: "n", OSMID: 1, From: 0, To: 1, At: planner.Point{Latitude: 0.5}},
		{Kind: "way", OSMType: "w", OSMID: 9223372036854775807, From: 0, To: 2},
	}}
}

func TestPrivateMarksWire(t *testing.T) {
	marks, err := privateMarks(privateLegFixture())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(marks)
	const want = `[{"kind":"barrier","osm_type":"n","osm_id":"1","from":0,"to":1,"at":{"latitude":0.5,"longitude":0}},{"kind":"way","osm_type":"w","osm_id":"9223372036854775807","from":0,"to":2}]`
	if err != nil || string(raw) != want {
		t.Fatal(string(raw), err)
	}
}

func TestPrivateMarksMalformed(t *testing.T) {
	for name, change := range map[string]func(*planner.Leg){
		"missing":         func(l *planner.Leg) { l.Marked = nil },
		"bad ID":          func(l *planner.Leg) { l.Marked[0].OSMID = 0 },
		"wrong type":      func(l *planner.Leg) { l.Marked[1].OSMType = "n" },
		"invalid barrier": func(l *planner.Leg) { l.Marked[0].At.Latitude = 91 },
		"way point":       func(l *planner.Leg) { l.Marked[1].At.Latitude = 1 },
		"negative":        func(l *planner.Leg) { l.Marked[1].From = -1 },
		"outside":         func(l *planner.Leg) { l.Marked[1].To = 3 },
		"collapsed":       func(l *planner.Leg) { l.Shape = make([]planner.Point, 3) },
		"unordered":       func(l *planner.Leg) { l.Marked[0].From = 1; l.Marked[0].To = 2 },
		"duplicate":       func(l *planner.Leg) { l.Marked = append(l.Marked, l.Marked[1]) },
	} {
		l := privateLegFixture()
		change(&l)
		if _, err := privateMarks(l); !errors.Is(err, errWarning) {
			t.Error(name, err)
		}
	}
}

func TestPrivateVisitsOptIn(t *testing.T) {
	const vendor = "application/vnd.turfgps.private-visits+json"
	for accept, want := range map[string]bool{
		vendor: false, mapAccept: false, mapAccept + ", */*": false, mapAccept + ", " + vendor + ";q=0": false,
		mapAccept + ", " + vendor: true, mapAccept + ", " + vendor + ", application/vnd.turfgps.review+json": true,
	} {
		h := http.Header{"Accept": {accept}}
		if (RecommendationSession{}).allowsPrivateVisits(h, 0) || (RecommendationSession{PrivateVisits: true}).allowsPrivateVisits(h, 0) != want || (RecommendationSession{PrivateVisits: true}).allowsPrivateVisits(h, 1) {
			t.Error(accept)
		}
	}
}

func TestPrivateVisitsNoInferredProof(t *testing.T) {
	leg := privateLegFixture()
	a := planner.PresentedAlternative{Journey: planner.Journey{Legs: []planner.Leg{leg}, Locations: []planner.Point{leg.Shape[0], leg.Shape[2]}}, Stops: []planner.PresentedStop{{Stop: planner.Stop{Zone: 7, At: leg.Shape[1]}}}}
	for _, offers := range [][]planner.PresentedAlternative{{a}, {a, a}, {a, {}}} {
		var out bytes.Buffer
		if err := writePrivateReport(t.Context(), &out, offers, "notice", false); !errors.Is(err, errWarning) || out.Len() != 0 {
			t.Fatal(err, &out)
		}
	}
}

func TestPrivateVisitsWire(t *testing.T) {
	l := privateLegFixture()
	l.Shape = append(l.Shape, planner.Point{Latitude: 3})
	l.Marked[1].From, l.Marked[1].To = 1, 3
	a := planner.PresentedAlternative{
		Journey: planner.Journey{Legs: []planner.Leg{l, {Shape: []planner.Point{l.Shape[3], l.Shape[0]}}, l}, Locations: []planner.Point{l.Shape[0], l.Shape[3], l.Shape[0], l.Shape[3]}},
		Stops:   []planner.PresentedStop{{Stop: planner.Stop{Zone: 7, At: l.Shape[2]}}, {Stop: planner.Stop{Zone: 3, At: l.Shape[2]}}},
	}
	first, last := planner.PrivateVisit{Leg: 0, Vertex: 2, Mark: 1}, planner.PrivateVisit{Leg: 2, Vertex: 2, Mark: 1}
	access, err := encodePrivateAccess(a, []planner.PrivateVisit{first, last})
	if err != nil {
		t.Fatal(err)
	}
	if len(access.Warnings) != 2 || access.Warnings[0].Leg != 0 || access.Warnings[1].Leg != 2 || len(access.Warnings[1].Marked) != 2 {
		t.Fatal(access)
	}
	raw, err := json.Marshal(access)
	if err != nil || !bytes.Contains(raw, []byte(`"visits":[{"zone":7,"leg":0,"vertex":2,"mark":1},{"zone":3,"leg":2,"vertex":2,"mark":1}]`)) {
		t.Fatal(string(raw), err)
	}
	for _, bad := range [][]planner.PrivateVisit{
		{first}, {last, first}, {first, first}, {first, {Leg: 2, Vertex: 2, Mark: 0}}, {first, {Leg: 2, Vertex: 1, Mark: 1}}, {first, {Leg: 3}}, {first, {Leg: 2, Mark: -1}},
	} {
		if _, err := encodePrivateAccess(a, bad); !errors.Is(err, errWarning) {
			t.Error(bad, err)
		}
	}
	a.Stops[1].At = l.Shape[1]
	if _, err := encodePrivateAccess(a, []planner.PrivateVisit{first, last}); !errors.Is(err, errWarning) {
		t.Error("wrong stop", err)
	}
}

func TestPrivateVisitsMixed(t *testing.T) {
	l := privateLegFixture()
	clear := planner.Leg{Shape: []planner.Point{l.Shape[2], {Latitude: 3}, {Latitude: 4}}}
	l.Marked = l.Marked[1:]
	a := planner.PresentedAlternative{
		Journey: planner.Journey{Legs: []planner.Leg{l, clear}},
		Stops:   []planner.PresentedStop{{Stop: planner.Stop{Zone: 7, At: l.Shape[1]}}, {Stop: planner.Stop{Zone: 8, At: clear.Shape[1]}}},
	}
	visits := []planner.PrivateVisit{{Leg: 0, Vertex: 1, Mark: 0}, {Leg: 1, Vertex: 1, Mark: -1}}
	access, err := encodePrivateAccess(a, visits)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(access.Visits)
	if err != nil || string(raw) != `[{"zone":7,"leg":0,"vertex":1,"mark":0},{"zone":8,"leg":1,"vertex":1,"mark":null}]` {
		t.Fatal(string(raw), err)
	}
	for name, change := range map[string]func(){
		"warned null":      func() { visits[0].Mark = -1 },
		"unknown sentinel": func() { visits[1].Mark = -2 },
		"clear marked":     func() { visits[1].Mark = 0 },
		"start":            func() { visits[1].Vertex = 0; a.Stops[1].At = clear.Shape[0] },
		"end":              func() { visits[1].Vertex = 2; a.Stops[1].At = clear.Shape[2] },
		"wrong vertex":     func() { a.Stops[1].At = l.Shape[1] },
		"duplicate zone":   func() { a.Stops[1].Zone = 7 },
		"unmarked warning": func() { a.Journey.Legs[1].Warned = true },
		"hidden warning":   func() { a.Journey.Legs[1].Marked = l.Marked },
		"reserve":          func() { a.Stops[1].ReserveUpperBound = 1 },
	} {
		stop, first, last := a.Stops[1], visits[0], visits[1]
		change()
		if got, err := encodePrivateAccess(a, visits); got != nil || !errors.Is(err, errWarning) {
			t.Error(name, got, err)
		}
		a.Stops[1], visits[0], visits[1], a.Journey.Legs[1] = stop, first, last, clear
	}
	var out bytes.Buffer
	if err := writePrivateReport(t.Context(), &out, []planner.PresentedAlternative{a}, "", false); !errors.Is(err, errWarning) || out.Len() != 0 {
		t.Fatal(err, &out)
	}
}

func TestPrivateVisitGroupBinding(t *testing.T) {
	seen := make(map[int32]bool)
	v := privateVisit{Leg: 1, Vertex: 3}
	if !v.bindZones([]int32{7, 9, 2}, seen) {
		t.Fatal("group rejected")
	}
	raw, err := json.Marshal(v)
	if err != nil || string(raw) != `{"zone":7,"additionalZones":[9,2],"leg":1,"vertex":3,"mark":null}` {
		t.Fatal(string(raw), err)
	}
	for _, ids := range [][]int32{nil, {9}, {4, 7}, {5, 5}, {6, 0}, {-1}} {
		if v.bindZones(ids, seen) {
			t.Error("accepted", ids)
		}
	}
}
