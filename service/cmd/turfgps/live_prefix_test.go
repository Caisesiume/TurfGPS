package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type prefixMap struct {
	reportMap
	divergent, restricted, reversed bool
	stale                           int32
	load                            int64
}

func (m *prefixMap) CurrentLoad(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: m.load, SHA256: clearSHA256}, nil
}

func (m *prefixMap) ReviewTargetsCurrent(_ context.Context, targets []planner.MapZone) (bool, error) {
	for _, z := range targets {
		if z.ID == m.stale {
			return false, nil
		}
	}
	return true, nil
}

func (m *prefixMap) StoppingWay(ctx context.Context, l planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	w, err := m.reportMap.StoppingWay(ctx, l, id)
	if m.restricted {
		w.ServiceRestriction = planner.RestrictionRecorded
	}
	return w, err
}

func (m *prefixMap) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	zs := []corridor.Zone{
		{ID: 7, Name: "Gate", Latitude: 59.0001, Longitude: 18, TakeoverPoints: 117, PointsPerHour: 2, TypeID: new(int16(3))},
		{ID: 8, Name: "Garden", Latitude: 59.0002, Longitude: 18, TakeoverPoints: 132, PointsPerHour: 5, TypeID: new(int16(6))},
	}
	if m.reversed {
		slices.Reverse(zs)
	}
	return zs, nil
}

func (m *prefixMap) PedestrianPath(ctx context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	p, err := m.reportMap.PedestrianPath(ctx, from, to)
	if to.Latitude == 59.0002 || (from.Latitude == 59.0002 && !m.divergent) {
		p.Edges[0].Shape = []planner.Point{from, {Latitude: 59.0001, Longitude: 18}, to}
	}
	return p, err
}

func (*prefixMap) WalkingDistances(_ context.Context, _ planner.AccessLoad, spans []planner.WalkSpan) ([]float64, error) {
	ds := make([]float64, len(spans))
	for i := range ds {
		ds[i] = 12
	}
	return ds, nil
}

func prefixHandler(t *testing.T, m *prefixMap) http.Handler {
	t.Helper()
	return prefixHandlerWithScreen(t, m, "")
}

func prefixHandlerWithScreen(t *testing.T, m *prefixMap, screen string) http.Handler {
	t.Helper()
	plans := reportInputsWithMap(t, m).Planner
	t.Chdir("../../..")
	env := liveFixtureEnv()
	env[config.EnvUncertainBound] = "1s"
	env[config.EnvUncertainBoundOrigin] = "fixture"
	pinObstacles(t, env)
	pinLiveEvidence(t, env, "TURFGPS_STOP_EVIDENCE", "stops-v3\t1\t"+clearSHA256+"\n"+
		"7\t59.0001\t18\t1\t59\t18\tservice-walk\troadside\tfield-7\n"+
		"8\t59.0002\t18\t1\t59\t18\tservice-walk\troadside\tfield-8\n"+screen)
	pinLiveEvidence(t, env, "TURFGPS_GROUND_SURVEY", "ground-grade-v1\t1\t"+clearSHA256+"\tEGM2008\n"+
		"2\t59\t18\t59.0001\t18\t10\t10\tfield-7\n"+
		"2\t59.0001\t18\t59.0002\t18\t10\t10\tfield-8\n")
	pinLiveEvidence(t, env, "TURFGPS_WALK_CLEARANCE", "terrain-clearance-v1\t1\t"+clearSHA256+"\n"+
		"site\t7\t59.0001\t18\t1\t59\t18\tservice-road\tw\t1\tnone\tyes\n"+
		"out\tfield-A\tyes\tyes\tclear\tclear\t1\n2\t59\t18\t59.0001\t18\tstone\n"+
		"back\tfield-B\tyes\tyes\tclear\tclear\t1\n2\t59.0001\t18\t59\t18\tstone\n"+
		"site\t8\t59.0002\t18\t1\t59\t18\tservice-road\tw\t1\tnone\tyes\n"+
		"out\tfield-C\tyes\tyes\tclear\tclear\t2\n2\t59\t18\t59.0001\t18\tstone\n2\t59.0001\t18\t59.0002\t18\tstone\n"+
		"back\tfield-D\tyes\tyes\tclear\tclear\t2\n2\t59.0002\t18\t59.0001\t18\tstone\n2\t59.0001\t18\t59\t18\tstone\n")
	lookup := lookupOnly(env)
	cfg, err := loadPlanning(lookup)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newLiveHandler(lookup, cfg, plans)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// The ceiling equals the shared visit. Each additional 12 m span costs
// 24 s round trip, and the second capture adds 24 s to the far visit.
const prefixSearch = `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},"additional_time_seconds":164,"attribute_order":[3,6,8,9,13,14,15,16,21,22,23]}`

func TestLiveCheckedPrefixes(t *testing.T) {
	m := &prefixMap{load: 1}
	handler := prefixHandler(t, m)
	post := reviewPost(t, handler, 1, "application/vnd.turfgps.walk-distance+json")
	car := planner.Point{Latitude: 59, Longitude: 18}
	gate := planner.Point{Latitude: 59.0001, Longitude: 18}
	garden := planner.Point{Latitude: 59.0002, Longitude: 18}
	near := reviewZone{nil, &reviewWalk{[]planner.Point{car, gate}, []planner.Point{gate, car}, 12, 12}, 7, "Gate", gate.Latitude, 18, car}
	far := reviewZone{nil, &reviewWalk{[]planner.Point{car, gate, garden}, []planner.Point{garden, gate, car}, 24, 24}, 8, "Garden", garden.Latitude, 18, car}
	check := func(r liveReviewReport, price string, want ...reviewZone) {
		t.Helper()
		stops, info := r.Routes[0], r.RouteInfo[0]
		var extra []int32
		if len(want) == 2 {
			extra = []int32{8}
		}
		if len(stops) != 1 || stops[0].Zone != want[0].ID || !slices.Equal(stops[0].AdditionalZones, extra) || info.AdditionalTimeSeconds != price || !reflect.DeepEqual(info.Map.Zones, want) {
			t.Fatalf("got stops %v, price %s, zones %+v", stops, info.AdditionalTimeSeconds, info.Map.Zones)
		}
	}
	const edit = "/recommendations/review"
	// Each response negotiates independently, even within a review session.
	legacy := reviewPost(t, handler, 1)
	first := post("/recommendations", prefixSearch, 200)
	removed := legacy(edit, fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":7}`, first.Review.Token), 200)
	legacyFar := far
	legacyFar.Walk = &reviewWalk{Outbound: far.Walk.Outbound, Return: far.Walk.Return}
	check(removed, "140", legacyFar)
	restored := post(edit, fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, removed.Review.Token), 200)
	check(restored, "164", near, far)

	for _, tc := range []struct {
		drop  int32
		keep  reviewZone
		price string
	}{{7, far, "140"}, {8, near, "116"}} {
		m.reversed = tc.drop == 8
		first := post("/recommendations", prefixSearch, 200)
		check(first, "164", near, far)
		if first.Review.Token == "" || first.Review.Revision != 0 || !slices.Equal(first.Review.Routes, []bool{true}) {
			t.Fatal("shared visit is not editable")
		}
		next := post(edit, fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":%d}`, first.Review.Token, tc.drop), 200)
		check(next, tc.price, tc.keep)
		if next.Review.Revision != 1 || next.Review.Removed != tc.drop || !next.Review.CanUndo || next.Review.Suggested != 0 {
			t.Fatal("wrong rejection")
		}
		restored := post(edit, fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, next.Review.Token), 200)
		if !reflect.DeepEqual(first.Routes, restored.Routes) || !reflect.DeepEqual(first.RouteInfo, restored.RouteInfo) || restored.Review.Revision != 2 || restored.Review.CanUndo {
			t.Fatal("Undo changed shared visit")
		}
	}
	check(post("/recommendations", strings.Replace(prefixSearch, "164", "163", 1), 200), "116", near)
	check(post("/recommendations", strings.Replace(prefixSearch, "164", `164,"max_walk_metres":23`, 1), 200), "116", near)
	m.divergent = true
	check(post("/recommendations", strings.Replace(prefixSearch, "164", "300", 1), 200), "116", near)
}

const zoneFactsMedia = "application/vnd.turfgps.zone-facts+json"

func TestLivePrefixZoneFacts(t *testing.T) {
	h := prefixHandler(t, &prefixMap{load: 1})
	post := reviewPost(t, h, 1, zoneFactsMedia)
	near := reviewFacts{117, 2, 3, "24"}
	far := reviewFacts{132, 5, 6, "48"}
	check := func(r liveReviewReport, want map[int32]reviewFacts) {
		t.Helper()
		zones := r.RouteInfo[0].Map.Zones
		got := make(map[int32]reviewFacts)
		for _, z := range zones {
			if z.Facts == nil {
				t.Fatalf("missing facts for zone %d", z.ID)
			}
			got[z.ID] = *z.Facts
		}
		if len(zones) != len(want) || !maps.Equal(got, want) {
			t.Fatalf("zone facts %+v, want %+v", got, want)
		}
	}
	both := map[int32]reviewFacts{7: near, 8: far}
	const edit = "/recommendations/review"
	for _, tc := range []struct {
		drop, keep int32
		survivor   reviewFacts
		price      string
	}{{7, 8, far, "140"}, {8, 7, near, "116"}} {
		first := post("/recommendations", prefixSearch, 200)
		check(first, both)
		next := post(edit, fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":%d}`, first.Review.Token, tc.drop), 200)
		tc.survivor.AdditionalTimeSeconds = tc.price
		check(next, map[int32]reviewFacts{tc.keep: tc.survivor})
		restored := post(edit, fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, next.Review.Token), 200)
		check(restored, both)
	}
}

func TestLiveReserveWalkDistanceNegotiation(t *testing.T) {
	m := &prefixMap{load: 1}
	h := prefixHandlerWithScreen(t, m, "measured-m\t24\tsurvey-8\nborderline\t1\t0\t24\tsurvey-8\tvisit-8\n")
	const distance = "application/vnd.turfgps.walk-distance+json"
	post := reviewPost(t, h, 1, reserveMedia, distance)
	first := post("/recommendations", prefixSearch, 200)
	zones := first.RouteInfo[0].Map.Zones
	if len(zones) != 1 || zones[0].ID != 7 || zones[0].Walk == nil || zones[0].Walk.OutboundMetres != 12 || zones[0].Walk.ReturnMetres != 12 {
		t.Fatalf("priced walk missing negotiated distance: %+v", zones)
	}
	const path = "/recommendations/review"
	edit := func(rev int, action string, id int) string {
		return fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,"action":%q,"zone":%d}`, first.Review.Token, rev, action, id)
	}
	dropped := post(path, edit(0, "reject", 7), 200)
	var proposal struct{ Zone reviewZone }
	car := planner.Point{Latitude: 59, Longitude: 18}
	gate := planner.Point{Latitude: 59.0001, Longitude: 18}
	garden := planner.Point{Latitude: 59.0002, Longitude: 18}
	want := &reviewWalk{Outbound: []planner.Point{car, gate, garden}, Return: []planner.Point{garden, gate, car}}
	if json.Unmarshal(dropped.Review.Reserve, &proposal) != nil || proposal.Zone.ID != 8 || !reflect.DeepEqual(proposal.Zone.Walk, want) {
		t.Fatalf("wrong unpriced proposal: %s", dropped.Review.Reserve)
	}
	accept := edit(1, "accept", 8)
	reviewPost(t, h, 1, distance)(path, accept, 400)
	m.divergent = true
	post(path, accept, 410)
	m.divergent = false
	info := post(path, accept, 200).RouteInfo[0]
	if !reflect.DeepEqual(info.Map.Zones, []reviewZone{proposal.Zone}) || info.AdditionalTimeSeconds != "" ||
		info.AdditionalTimeRangeSeconds == nil || info.AdditionalTimeRangeSeconds.Lower != "0" || info.AdditionalTimeRangeSeconds.Upper != "1" {
		t.Fatalf("accepted walk changed path, distance or range: %+v", info)
	}
}

func TestLivePrefixRevalidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*prefixMap)
	}{
		{"publication", func(m *prefixMap) { m.load++ }},
		{"target", func(m *prefixMap) { m.stale = 8 }},
		{"restricted", func(m *prefixMap) { m.restricted = true }},
		{"return", func(m *prefixMap) { m.divergent = true }},
	} {
		for _, action := range []string{"reject", "undo"} {
			run := func(t *testing.T, media ...string) {
				m := &prefixMap{load: 1}
				post := reviewPost(t, prefixHandler(t, m), 1, media...)
				first := post("/recommendations", prefixSearch, 200)
				const path = "/recommendations/review"
				body := fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":8}`, first.Review.Token)
				if action == "undo" {
					next := post(path, body, 200)
					body = fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, next.Review.Token)
				}
				tc.change(m)
				post(path, body, http.StatusGone)
			}
			name := action + "/" + tc.name
			t.Run(name, func(t *testing.T) { run(t) })
			t.Run(name+"/facts", func(t *testing.T) { run(t, zoneFactsMedia) })
		}
	}
}
