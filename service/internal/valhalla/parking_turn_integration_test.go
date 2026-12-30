//go:build valhalla

package valhalla

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	turnFrom         = 1298044815
	turnLeft         = 220168920
	turnStraight     = 28638795
	turnVia          = 314759192
	turnMid          = 504394601
	turnOrigin       = 11268027481
	turnLeftEnd      = 25599379
	turnContinuation = 1250113268
	turnExitMid      = 1759742089
	turnExitEnd      = 314759122
	turnStraightEnd  = 1759742085
)

type turnFixture struct {
	points      map[int64]planner.Point
	ways        map[int64]osmpbf.Way
	restriction osmpbf.Relation
}

func (*turnFixture) Header(osmpbf.Header) error { return nil }

func (f *turnFixture) Node(n osmpbf.Node) error {
	switch n.ID {
	case turnOrigin, turnMid, turnVia, turnLeftEnd, turnStraightEnd, turnExitMid, turnExitEnd:
		f.points[n.ID] = planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	}
	return nil
}

func (f *turnFixture) Way(w osmpbf.Way) error {
	switch w.ID {
	case turnFrom, turnLeft, turnStraight, turnContinuation:
		f.ways[w.ID] = w
	}
	return nil
}

func (f *turnFixture) Relation(r osmpbf.Relation) error {
	if r.ID == 2911511 {
		f.restriction = r
	}
	return nil
}

func readParkingTurn(t *testing.T) map[int64]planner.Point {
	t.Helper()
	file, err := os.Open("testdata/goteborg-inom-vallgraven.osm.pbf")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	f := turnFixture{points: make(map[int64]planner.Point), ways: make(map[int64]osmpbf.Way)}
	if err := osmpbf.Read(file, &f); err != nil {
		t.Fatal(err)
	}
	r := f.restriction
	members := []osmpbf.Member{
		{Type: osmpbf.MemberNode, Ref: turnVia, Role: "via"},
		{Type: osmpbf.MemberWay, Ref: turnFrom, Role: "from"},
		{Type: osmpbf.MemberWay, Ref: turnLeft, Role: "to"},
	}
	if r.ConflictingTags || !maps.Equal(r.Tags, map[string]string{"type": "restriction", "restriction": "no_left_turn"}) || !slices.Equal(r.Members, members) {
		t.Fatalf("expected unconditional no_left_turn in relation 2911511, got %+v", r)
	}
	for id, nodes := range map[int64][]int64{
		turnFrom:         {turnOrigin, turnMid, turnVia},
		turnLeft:         {turnVia, turnLeftEnd},
		turnContinuation: {turnLeftEnd, turnExitMid, turnExitEnd},
		turnStraight:     {turnVia, turnStraightEnd},
	} {
		w := f.ways[id]
		if w.Tags["oneway"] != "yes" || !slices.Equal(w.Nodes, nodes) {
			t.Fatalf("expected one-way %d along %v, got %+v", id, nodes, w)
		}
	}
	if len(f.points) != 7 {
		t.Fatalf("missing turn endpoints: %v", f.points)
	}
	return f.points
}

func TestParkingTurnFixture(t *testing.T) {
	t.Logf("relation 2911511 endpoints: %v", readParkingTurn(t))
}

// #300: inspect the pinned engine's original car routes. A trace of
// the short approach differs from the route in 3.9.1, so it cannot
// certify way IDs. Keep the production refusal as a separate assertion.
// The PBF defines the three arms. No parking access is inferred here.
func TestParkingTurnAcrossIndependentLegs(t *testing.T) {
	points := readParkingTurn(t)
	client, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := client.Route(ctx, points[turnOrigin], points[turnVia], nil); !errors.Is(err, ErrWaysUnnamed) {
		t.Fatalf("expected refusal of unverified approach trace, got %v", err)
	}

	// Allow polyline6 rounding but no snap across even the 4.9 m exit.
	at := func(p planner.Point, id int64) bool {
		return metresFrom(points[id], []planner.Point{p}) <= .25
	}
	drive := func(a, b int64) []planner.Point {
		t.Helper()
		from, to := points[a], points[b]
		raw, err := client.post(ctx, client.routeURL, routeRequest{
			Locations: []location{{Lat: from.Latitude, Lon: from.Longitude}, {Lat: to.Latitude, Lon: to.Longitude}},
			Costing:   costingCar, DirectionsType: directionsManeuvers,
		})
		if err != nil {
			t.Fatal(err)
		}
		var trip routeResponse
		if err := json.Unmarshal(raw, &trip); err != nil {
			t.Fatal(err)
		}
		encoded, _, err := driven(trip)
		if err != nil {
			t.Fatal(err)
		}
		shape, err := decodeShape(encoded)
		if err != nil || len(shape) < 2 || !at(shape[0], a) || !at(shape[len(shape)-1], b) {
			t.Fatalf("route %d to %d: %v, %v", a, b, shape, err)
		}
		return slices.Compact(shape)
	}
	// Match the entire ordered arm, never just proximity to a junction.
	matches := func(shape []planner.Point, ids ...int64) bool {
		if len(shape) != len(ids) {
			return false
		}
		for i, id := range ids {
			if !at(shape[i], id) {
				return false
			}
		}
		return true
	}
	in := drive(turnOrigin, turnVia)
	if !matches(in, turnOrigin, turnMid, turnVia) {
		t.Fatalf("unexpected approach: %v", in)
	}
	// The first left arm is just 4.9 m long. Valhalla can snap its
	// endpoint back onto the junction and return a stationary leg.
	// Drive the full one-way continuation and require the short arm too.
	for _, end := range []int64{turnStraightEnd, turnExitEnd} {
		out := drive(turnVia, end)
		arm := []int64{turnVia, end}
		if end == turnExitEnd {
			arm = []int64{turnVia, turnLeftEnd, turnExitMid, end}
		}
		if !matches(out, arm...) {
			t.Fatalf("unexpected independent departure: %v", out)
		}
		whole := drive(turnOrigin, end)
		t.Logf("exit %d, split %v + %v, uninterrupted %v", end, in, out, whole)
		if end == turnStraightEnd {
			if !matches(whole, turnOrigin, turnMid, turnVia, end) {
				t.Fatalf("straight control differs from split: %v", whole)
			}
			continue
		}
		// The no-left-turn must displace the drive from the split path.
		// Check every visit in case the uninterrupted drive loops back.
		for i := 3; i < len(whole); i++ {
			if matches(whole[i-3:i+1], turnOrigin, turnMid, turnVia, turnLeftEnd) {
				t.Fatal("uninterrupted drive took the prohibited turn")
			}
		}
		if !slices.ContainsFunc(whole, func(p planner.Point) bool {
			return metresFrom(p, in) > .25 && metresFrom(p, out) > .25
		}) {
			t.Fatal("no detour away from the prohibited split path")
		}
	}
}
