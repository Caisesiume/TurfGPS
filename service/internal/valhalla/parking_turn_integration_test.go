//go:build valhalla

package valhalla

import (
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	turnFrom        = 1298044815
	turnLeft        = 220168920
	turnStraight    = 28638795
	turnVia         = 314759192
	turnOrigin      = 11268027481
	turnLeftEnd     = 25599379
	turnStraightEnd = 1759742085
)

type turnFixture struct {
	points      map[int64]planner.Point
	ways        map[int64]osmpbf.Way
	restriction osmpbf.Relation
}

func (*turnFixture) Header(osmpbf.Header) error { return nil }

func (f *turnFixture) Node(n osmpbf.Node) error {
	switch n.ID {
	case turnOrigin, turnVia, turnLeftEnd, turnStraightEnd:
		f.points[n.ID] = planner.Point{Latitude: n.Latitude, Longitude: n.Longitude}
	}
	return nil
}

func (f *turnFixture) Way(w osmpbf.Way) error {
	switch w.ID {
	case turnFrom, turnLeft, turnStraight:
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
		turnFrom:     {turnOrigin, 504394601, turnVia},
		turnLeft:     {turnVia, turnLeftEnd},
		turnStraight: {turnVia, turnStraightEnd},
	} {
		w := f.ways[id]
		if w.Tags["oneway"] != "yes" || !slices.Equal(w.Nodes, nodes) {
			t.Fatalf("expected one-way %d along %v, got %+v", id, nodes, w)
		}
	}
	if len(f.points) != 4 {
		t.Fatalf("missing turn endpoints: %v", f.points)
	}
	return f.points
}

func TestParkingTurnFixture(t *testing.T) {
	t.Logf("relation 2911511 endpoints: %v", readParkingTurn(t))
}

// #300: a system stop resets the incoming way between independent calls.
// Isolate turn history with clearAccess. This junction is not a parking offer.
func TestParkingTurnAcrossIndependentLegs(t *testing.T) {
	points := readParkingTurn(t)
	client, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// Allow polyline6 rounding but no snap across even the 4.9 m exit.
	const roundingMetres = 0.25
	p, err := planner.New(client, heldCopy{}, clearAccess{}, clearAccess{}, planner.EndsWithin(roundingMetres))
	if err != nil {
		t.Fatal(err)
	}
	drive := func(t *testing.T, a, b int64) []int64 {
		t.Helper()
		leg, err := p.PlanLeg(t.Context(),
			planner.LegEnd{At: points[a], EnteredByUser: a != turnVia},
			planner.LegEnd{At: points[b], EnteredByUser: b != turnVia},
		)
		if err != nil {
			t.Fatalf("drive %d to %d: %v", a, b, err)
		}
		var ways []int64
		for _, edge := range leg.Edges {
			// An endpoint can also name an incident way with no travel on it.
			if !slices.ContainsFunc(edge.Shape, func(q planner.Point) bool { return q != edge.Shape[0] }) {
				continue
			}
			// Check the actual junction on both traces, including each
			// return to it on a drive that loops around the block.
			switch edge.WayID {
			case turnFrom:
				if metresFrom(points[turnVia], edge.Shape[len(edge.Shape)-1:]) > roundingMetres {
					t.Fatalf("approach misses node %d: %+v", turnVia, edge)
				}
			case turnStraight, turnLeft:
				if metresFrom(points[turnVia], edge.Shape[:1]) > roundingMetres {
					t.Fatalf("departure misses node %d: %+v", turnVia, edge)
				}
			}
			ways = append(ways, edge.WayID)
		}
		ways = slices.Compact(ways)
		t.Logf("%d to %d: %v", a, b, ways)
		return ways
	}
	in := drive(t, turnOrigin, turnVia)
	if !slices.Equal(in, []int64{turnFrom}) {
		t.Fatalf("wrong approach %v", in)
	}
	for _, tc := range []struct {
		name      string
		end, exit int64
	}{
		{"straight", turnStraightEnd, turnStraight},
		{"no_left_turn", turnLeftEnd, turnLeft},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := drive(t, turnVia, tc.end)
			if !slices.Equal(out, []int64{tc.exit}) {
				t.Fatalf("wrong departure %v", out)
			}
			split := slices.Concat(in, out)
			whole := drive(t, turnOrigin, tc.end)
			if tc.exit == turnStraight {
				if !slices.Equal(whole, split) {
					t.Fatalf("straight drive %v, split %v", whole, split)
				}
				return
			}
			// These one-way arms share only turnVia. Require both on the
			// uninterrupted drive, with another movement between them.
			if len(whole) < 2 || whole[0] != split[0] || whole[len(whole)-1] != split[1] {
				t.Fatalf("drive %v missed one of the split arms %v", whole, split)
			}
			for i := 1; i < len(whole); i++ {
				if slices.Equal(whole[i-1:i+1], split) {
					t.Fatalf("drive %v took forbidden turn %v at %d", whole, split, turnVia)
				}
			}
		})
	}
}
