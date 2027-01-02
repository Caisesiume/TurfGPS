//go:build valhalla

package valhalla

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	turnSecondFrom   = 1157945285
	turnSecondOrigin = 10768878050
	turnSecondMid    = 1773701550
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
	case turnSecondOrigin, turnSecondMid, turnOrigin, turnMid, turnVia, turnLeftEnd, turnStraightEnd, turnExitMid, turnExitEnd:
		f.points[n.ID] = planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	}
	return nil
}

func (f *turnFixture) Way(w osmpbf.Way) error {
	if slices.Contains(w.Nodes, turnVia) || w.ID == turnContinuation {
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
	data, err := os.ReadFile(historyPath)
	if err != nil {
		t.Fatal(err)
	}
	if digest := fmt.Sprintf("%x", sha256.Sum256(data)); digest != historySHA256 {
		t.Fatalf("unexpected Göteborg extract SHA-256: %s", digest)
	}
	f := turnFixture{points: make(map[int64]planner.Point), ways: make(map[int64]osmpbf.Way)}
	if err := osmpbf.Read(bytes.NewReader(data), &f); err != nil {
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
	want := map[int64][]int64{
		turnSecondFrom:   {turnSecondOrigin, turnSecondMid, turnVia},
		turnFrom:         {turnOrigin, turnMid, turnVia},
		turnLeft:         {turnVia, turnLeftEnd},
		turnContinuation: {turnLeftEnd, turnExitMid, turnExitEnd},
		turnStraight:     {turnVia, turnStraightEnd},
	}
	if len(f.ways) != len(want) {
		t.Fatalf("expected four junction ways and one continuation, got %+v", f.ways)
	}
	for id, nodes := range want {
		w := f.ways[id]
		if w.Tags["oneway"] != "yes" || !slices.Equal(w.Nodes, nodes) {
			t.Fatalf("expected one-way %d along %v, got %+v", id, nodes, w)
		}
	}
	if len(f.points) != 9 {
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
// The PBF defines both approaches and both exits. No parking access is inferred here.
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

	// Drive beyond the 4.9 m left arm to avoid a stationary snap at
	// the junction. Still require the short arm in the ordered shape.
	for from, approach := range map[int64][]int64{
		turnFrom:       {turnOrigin, turnMid, turnVia},
		turnSecondFrom: {turnSecondOrigin, turnSecondMid, turnVia},
	} {
		for to, departure := range map[int64][]int64{
			turnStraight: {turnVia, turnStraightEnd},
			turnLeft:     {turnVia, turnLeftEnd, turnExitMid, turnExitEnd},
		} {
			t.Run(fmt.Sprintf("%d_to_%d", from, to), func(t *testing.T) {
				start, end := approach[0], departure[len(departure)-1]
				want := slices.Concat(approach, departure[1:])
				t.Logf("split node order %v", want)
				whole := turnRouteShape(t, client, points, start, end)
				t.Logf("uninterrupted %v", whole)
				in := turnRouteShape(t, client, points, start, turnVia)
				out := turnRouteShape(t, client, points, turnVia, end)
				t.Logf("split %v + %v", in, out)
				if !matchesTurnShape(points, in, approach...) || !matchesTurnShape(points, out, departure...) {
					t.Fatal("independent legs differ from the ordered source arms")
				}
				detour := slices.ContainsFunc(whole, func(p planner.Point) bool {
					return metresFrom(p, in) > .25 && metresFrom(p, out) > .25
				})
				t.Logf("uninterrupted drive leaves split path by >0.25 m: %t", detour)
				if from == turnFrom && to == turnLeft {
					checkRestrictedTurn(t, points, whole, detour)
				} else if !matchesTurnShape(points, whole, want...) {
					t.Fatalf("expected uninterrupted geometry along %v", want)
				}
			})
		}
	}
}

func checkRestrictedTurn(t *testing.T, points map[int64]planner.Point, whole []planner.Point, detour bool) {
	t.Helper()
	// The no-left-turn must displace the drive from the split path.
	// Check every visit in case the uninterrupted drive loops back.
	for i := 3; i < len(whole); i++ {
		if matchesTurnShape(points, whole[i-3:i+1], turnOrigin, turnMid, turnVia, turnLeftEnd) {
			t.Fatal("uninterrupted drive took the prohibited turn")
		}
	}
	if !detour {
		t.Fatal("no detour away from the prohibited split path")
	}
}

func turnRouteShape(t *testing.T, client *Client, points map[int64]planner.Point, a, b int64) []planner.Point {
	t.Helper()
	t.Logf("requesting car route %d to %d", a, b)
	from, to := points[a], points[b]
	raw, err := client.post(t.Context(), client.routeURL, routeRequest{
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
	if err != nil || len(shape) < 2 || !matchesTurnShape(points, []planner.Point{shape[0], shape[len(shape)-1]}, a, b) {
		t.Fatalf("route %d to %d: %v, %v", a, b, shape, err)
	}
	return slices.Compact(shape)
}

// Match the entire ordered arm, never just proximity to a junction.
func matchesTurnShape(points map[int64]planner.Point, shape []planner.Point, ids ...int64) bool {
	if len(shape) != len(ids) {
		return false
	}
	for i, id := range ids {
		if metresFrom(points[id], []planner.Point{shape[i]}) > .25 {
			return false
		}
	}
	return true
}
