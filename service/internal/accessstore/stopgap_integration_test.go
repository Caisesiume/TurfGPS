//go:build valhalla

package accessstore_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/Caisesiume/TurfGPS/service/internal/valhalla"
)

// Control only where the engine places a stop. The engine still supplies
// every edge and shape, including on retries. The planner sees the actual
// requested stop, and reads the real tables for the undriven segment.
type displacedStop struct {
	*valhalla.Client
	stop, placed planner.Point
}

func (d displacedStop) Route(ctx context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	if from == d.stop {
		from = d.placed
	}
	if to == d.stop {
		to = d.placed
	}
	return d.Client.Route(ctx, from, to, avoid)
}

func (fx *fixture) displaced(t *testing.T, stop, placed planner.Point) *planner.Planner {
	t.Helper()
	// Test-only bound covers the isolated 300 m way as well as the gate.
	const bound = 350
	if stop == placed || fx.distance(t, stop, placed) >= bound {
		t.Fatal("fixture needs a nonzero gap inside the bound")
	}
	p, err := planner.New(displacedStop{fx.routing, stop, placed}, heldCopy{}, fx.store, tilesFrom(fx.tiles), planner.AvoidUpTo(testAvoidance), planner.EndsWithin(bound))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func refusedStop(t *testing.T, p *planner.Planner, from, to planner.LegEnd) {
	t.Helper()
	leg, err := p.PlanLeg(t.Context(), from, to)
	if !errors.Is(err, planner.ErrCrossesMarking) || leg.Shape != nil || leg.Warned {
		t.Fatalf("want refusal for marking, got ways %v and %v", wayIDs(leg.Edges), err)
	}
}

func TestStopAC5And7SystemStopOnPrivateRun(t *testing.T) {
	fx := setUp(t)
	private := synWay(runCase, 4)
	synthetic248(t, fx.opl.ways, "way", private, map[string]string{"access": "private"})
	fx.on(t, private, synNode(runCase, 2), synNode(runCase, 5), synNode(runCase, 6))
	fx.plainWay(t, synWay(runCase, 1), synNode(runCase, 1), synNode(runCase, 2))
	junction := fx.opl.nodes[synNode(runCase, 2)]
	mid := fx.opl.nodes[synNode(runCase, 5)]
	tip := fx.opl.nodes[synNode(runCase, 6)]
	if !(junction.lat < mid.lat && mid.lat < tip.lat && junction.lon == mid.lon && mid.lon == tip.lon) {
		t.Fatal("private spur changed")
	}
	stop := planner.LegEnd{At: planner.Point{Latitude: mid.lat, Longitude: mid.lon}}
	home := planner.LegEnd{At: planner.Point{Latitude: (mid.lat + tip.lat) / 2, Longitude: mid.lon}, EnteredByUser: true}
	west := planner.LegEnd{At: planner.Point{Latitude: junction.lat, Longitude: 11.7005}, EnteredByUser: true}
	p, _ := fx.avoiding(t)
	whole, err := p.PlanLeg(t.Context(), home, west)
	if err != nil || whole.Warned || whole.Edges[0].WayID != private {
		t.Fatalf("expected admitted run to the public road: %v", err)
	}
	for _, other := range []planner.LegEnd{home, west} {
		refusedStop(t, p, other, stop)
		refusedStop(t, p, stop, other)
	}
}

func TestStopAC8And11OnlyConnectionMarked(t *testing.T) {
	fx := setUp(t)
	// Isolated with unmarked ends and a single marked middle way.
	tc := fx.warnedCases(t)[1]
	from := planner.LegEnd{At: tc.req.Origin, EnteredByUser: true}
	stop := planner.LegEnd{At: tc.req.Destination}
	p, _ := fx.avoiding(t)
	refusedStop(t, p, from, stop)
	// FR-127 as amended by RD-068: exact, warned arrival only.
	stop.EnteredByUser, stop.UserStop = true, true
	leg, err := p.PlanLeg(t.Context(), from, stop)
	if err != nil || !leg.Warned || leg.Shape[len(leg.Shape)-1] != stop.At || !slices.Contains(wayIDs(leg.Edges), tc.feature) {
		t.Fatalf("want exact warned arrival, got %v, %v", wayIDs(leg.Edges), err)
	}
	fx.namesEveryMarking(t, leg)
	near := planner.Point{Latitude: 57, Longitude: 11.7025}
	p = fx.displaced(t, stop.At, near)
	clear, err := p.PlanLeg(t.Context(), from, planner.LegEnd{At: near})
	if err != nil || len(fx.markedOn(clear.Edges)) != 0 || clear.Shape[len(clear.Shape)-1] != near {
		t.Fatalf("near side must be clear: %v", err)
	}
	refusedStop(t, p, from, planner.LegEnd{At: stop.At})
	refusedStop(t, p, from, stop)
	// Crossing the marking on the driven part still cannot justify a
	// warned leg stopping short even with a clear final gap.
	refusedStop(t, fx.displaced(t, stop.At, planner.Point{Latitude: 57, Longitude: 11.707}), from, stop)
}

func TestStopAC9And13GateWithPublicEntrance(t *testing.T) {
	fx := setUp(t)
	tc := ac3Cases[1]
	fx.casePremise(t, tc, true)
	gate := fx.opl.nodes[tc.middle()]
	near := planner.Point{Latitude: gate.lat, Longitude: 11.7042}
	far := planner.Point{Latitude: gate.lat, Longitude: 11.7048}
	if !(near.Longitude < gate.lon && gate.lon < far.Longitude) {
		t.Fatal("the gap must span the private gate")
	}
	west := planner.LegEnd{At: tc.from(), EnteredByUser: true}
	east := planner.LegEnd{At: tc.to(), EnteredByUser: true}
	for _, user := range []bool{false, true} {
		stop := planner.LegEnd{At: far, EnteredByUser: user, UserStop: user}
		p := fx.displaced(t, far, near)
		// Establish both public approaches, one on each side of the gate.
		for _, side := range [][2]planner.LegEnd{{west, {At: near}}, {east, stop}} {
			direct, _ := fx.avoiding(t)
			leg, err := direct.PlanLeg(t.Context(), side[0], side[1])
			if err != nil || leg.Warned || len(fx.markedOn(leg.Edges)) != 0 || leg.Shape[len(leg.Shape)-1] != side[1].At {
				t.Fatalf("expected clear approach to %v: %v", side[1], err)
			}
		}
		refusedStop(t, p, west, stop)
		refusedStop(t, p, stop, west)
		// Both positions east of the gate, on the very same unmarked road.
		clear := planner.Point{Latitude: gate.lat, Longitude: 11.7053}
		p = fx.displaced(t, far, clear)
		leg, err := p.PlanLeg(t.Context(), east, stop)
		if err != nil || leg.Warned || leg.Shape[len(leg.Shape)-1] != clear {
			t.Fatalf("clear gap not served: %v", err)
		}
	}
}

func TestStopGapIntersectsMarkedArea(t *testing.T) {
	fx := setUp(t)
	fx.areaPremise(t, ac5Area, true)
	if blocked, err := fx.store.StopGapBlocked(t.Context(), ac5Area.from(), ac5Area.to()); err != nil || !blocked {
		t.Fatalf("gap through marked area: blocked=%v err=%v", blocked, err)
	}
}
