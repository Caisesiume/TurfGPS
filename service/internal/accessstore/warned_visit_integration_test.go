//go:build valhalla

package accessstore_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #300 AC8–11, offer and visit-order boundaries only. As in #276,
// offerPoint supplies a hypothetical point feature. #271's roads are
// residential, with no assertion of mapped parking or stop legality.
func TestWarnedVisitEndsPartwayBeyondGate(t *testing.T) {
	fx := setUp(t)
	way := func(k int) int64 { return wWay(bothCase, k) }
	node := func(k int) int64 { return wNode(bothCase, k) }
	gate := node(4)
	g := synthetic271(t, fx.opl.nodes, "node", gate, gateTags)
	synthetic271(t, fx.opl.ways, "way", way(2), backwardTags)
	for _, k := range []int{1, 3, 4} {
		synthetic271(t, fx.opl.ways, "way", way(k), map[string]string{"highway": "residential"})
	}
	fx.on(t, way(1), node(1), node(2))
	fx.on(t, way(2), node(2), node(3))
	fx.on(t, way(3), node(3), gate, node(5))
	fx.on(t, way(4), node(5), node(6))
	fx.isolated(t, way(1), way(2), way(3), way(4))

	from := planner.Point{Latitude: 57.044, Longitude: 11.701}
	to := planner.Point{Latitude: 57.044, Longitude: 11.70825}
	beyond := planner.Point{Latitude: 57.044, Longitude: 11.70875}
	end := fx.opl.nodes[node(5)]
	if !(g.lat == to.Latitude && end.lat == to.Latitude && g.lon < to.Longitude && to.Longitude < beyond.Longitude && beyond.Longitude < end.lon) {
		t.Fatal("both positions must follow the gate on the same unsplit way")
	}
	base := fx.warnedOfferBase(t, from, to)
	leg := base.Promotion().Route.Legs[0]
	if !slices.Equal(slices.Compact(wayIDs(leg.Edges)), []int64{way(1), way(2), way(3)}) ||
		leg.Shape[0] != from || leg.Shape[len(leg.Shape)-1] != to || slices.Contains(leg.Shape, beyond) ||
		!passesVertex(leg.Shape, g) || !slices.ContainsFunc(leg.Marked, func(m planner.Marked) bool { return m.Kind == "barrier" && m.OSMID == gate }) {
		t.Fatalf("expected a warned drive ending between gate and overrun: %+v", leg)
	}
	extra := offerPoint(beyond, way(3))
	hits := fx.offerArrival(t, from, extra)
	if !slices.ContainsFunc(hits, func(c planner.Crossing) bool { return c.Kind == "barrier" && c.OSMID == gate }) {
		t.Fatalf("overrun must be reachable through the same gate: %v", hits)
	}
	outside, inside := offerPoint(from, way(1)), offerPoint(to, way(3))
	checkWarnedOffer(t, base, outside, planner.OfferEligible)
	checkWarnedOffer(t, base, inside, planner.OfferEligible)
	checkWarnedOffer(t, base, offerPoint(to, way(2)), planner.OfferWithheld)
	checkWarnedOffer(t, base, extra, planner.OfferWithheld)
	// The same point becomes an exact visit only on a different request.
	longer := fx.warnedOfferBase(t, from, beyond)
	checkWarnedOffer(t, longer, extra, planner.OfferEligible)
	checkWarnedOffer(t, base, extra, planner.OfferWithheld)

	// The selector supplies test captures at the two checked vertices.
	// Reversing them would require leaving and re-entering the gated road.
	p, limit := fx.offerPlanner(t, fx.store)
	req := planner.Request{Origin: from, Destination: to, AdditionalTimeLimit: limit}
	stops := []planner.Stop{{At: from, Zone: 1, Time: time.Second}, {At: to, Zone: 2, Time: time.Second}}
	selectStops := func(context.Context, planner.Journey) ([]planner.Stop, error) { return slices.Clone(stops), nil }
	alts, err := p.Alternatives(t.Context(), req, selectStops)
	if err != nil || len(alts) != 1 || len(alts[0].Stops) != 2 || len(alts[0].Journey.Legs) != 1 {
		t.Fatalf("outside-first visit: %d alternatives, %v", len(alts), err)
	}
	got := alts[0].Journey.Legs[0]
	if !got.Warned || !slices.Equal(got.Shape, leg.Shape) || !slices.Equal(got.Marked, leg.Marked) {
		t.Fatal("ordered visits changed the warned drive")
	}
	slices.Reverse(stops)
	if alts, err = p.Alternatives(t.Context(), req, selectStops); !errors.Is(err, planner.ErrStopNotOnRoute) || len(alts) != 0 {
		t.Fatalf("inside-first visit: %d alternatives, %v", len(alts), err)
	}
}

// AC12. Learn the no-stop gate before constructing a candidate. The
// existence of a second general route must not extend this base's visits.
func TestWarnedVisitOtherGate(t *testing.T) {
	fx := setUp(t)
	way := func(k int) int64 { return wWay(eitherCase, k) }
	node := func(k int) int64 { return wNode(eitherCase, k) }
	for _, k := range []int{3, 7} {
		synthetic271(t, fx.opl.nodes, "node", node(k), gateTags)
	}
	for i, ns := range [][]int64{
		{node(1), node(2)}, {node(2), node(3), node(4)}, {node(4), node(5)},
		{node(2), node(6)}, {node(6), node(7), node(8)}, {node(8), node(4)},
	} {
		synthetic271(t, fx.opl.ways, "way", way(i+1), nil)
		fx.on(t, way(i+1), ns...)
	}
	fx.isolated(t, way(1), way(2), way(3), way(4), way(5), way(6))
	p, limit := fx.offerPlanner(t, fx.store)
	req := planner.Request{Origin: planner.Point{Latitude: 57.039, Longitude: 11.701}, Destination: planner.Point{Latitude: 57.039, Longitude: 11.708}, AdditionalTimeLimit: limit}
	direct, err := p.Plan(t.Context(), req)
	if err != nil || len(direct.Legs) != 1 {
		t.Fatalf("no-stop plan: %v", err)
	}
	gateOf := func(l planner.Leg) int64 {
		t.Helper()
		fx.namesEveryMarking(t, l)
		if len(l.Marked) != 1 || l.Marked[0].Kind != "barrier" {
			t.Fatalf("expected one gate, got %v", l.Marked)
		}
		return l.Marked[0].OSMID
	}
	chosen := gateOf(direct.Legs[0])
	bases, err := p.DetourBases(t.Context(), req, nil)
	if err != nil || len(bases) != 2 {
		t.Fatalf("expected both gated routes, got %d: %v", len(bases), err)
	}
	byGate := make(map[int64]planner.DetourBase)
	for _, base := range bases {
		l := base.Promotion().Route.Legs[0]
		byGate[gateOf(l)] = base
	}
	for _, id := range []int64{node(3), node(7)} {
		if _, ok := byGate[id]; !ok {
			t.Fatalf("missing route through gate %d", id)
		}
	}
	base, ok := byGate[chosen]
	if !ok || !slices.Equal(base.Promotion().Route.Legs[0].Shape, direct.Legs[0].Shape) {
		t.Fatal("missing no-stop drive")
	}
	other, branch := node(7), way(5)
	if chosen == other {
		other, branch = node(3), way(2)
	}
	g := fx.opl.nodes[other]
	end := fx.opl.nodes[fx.opl.ways[branch].nodes[2]]
	pos := offerPoint(planner.Point{Latitude: g.lat, Longitude: 11.70525}, branch)
	if g.lat != end.lat || !(g.lon < pos.At.Longitude && pos.At.Longitude < end.lon) {
		t.Fatal("candidate must lie between the unused gate and the next node")
	}
	if slices.Contains(wayIDs(direct.Legs[0].Edges), branch) || slices.Contains(direct.Legs[0].Shape, pos.At) {
		t.Fatal("unused branch is on the no-stop drive")
	}
	hits := fx.offerArrival(t, req.Origin, pos)
	if !slices.ContainsFunc(hits, func(c planner.Crossing) bool { return c.Kind == "barrier" && c.OSMID == other }) {
		t.Fatalf("expected approach past the unused gate: %v", hits)
	}
	checkWarnedOffer(t, base, offerPoint(req.Destination, way(3)), planner.OfferEligible)
	checkWarnedOffer(t, base, pos, planner.OfferWithheld)
}
