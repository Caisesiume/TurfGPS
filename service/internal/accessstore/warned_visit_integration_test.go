//go:build valhalla

package accessstore_test

import (
	"context"
	"errors"
	"math"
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
	checkWarnedOffer(t, base, offerPoint(to, way(2)), planner.OfferWithheld)
	checkWarnedOffer(t, base, extra, planner.OfferWithheld)
	// The same point becomes an exact visit only on a different request.
	longer := fx.warnedOfferBase(t, from, beyond)
	checkWarnedOffer(t, longer, extra, planner.OfferEligible)
	checkWarnedOffer(t, base, extra, planner.OfferWithheld)

	// Verify both visits in driving order against the engine and the same
	// checked base. These residential roads provide no stopping-speed
	// evidence. A successful offer probe is not a classified capture.
	p, limit := fx.offerPlanner(t, fx.store)
	req := planner.Request{Origin: from, Destination: to, AdditionalTimeLimit: limit}
	direct, err := p.Plan(t.Context(), req)
	if err != nil || len(direct.Legs) != 1 {
		t.Fatalf("ordinary route: %v", err)
	}
	// Marked way 2 brings both neighbours into the sparse run graph.
	// The longer request crosses the same gate on the same unsplit way.
	ordinary, overrun := direct.Legs[0], longer.Promotion().Route.Legs[0]
	if !slices.ContainsFunc(ordinary.Marked, func(m planner.Marked) bool { return m.Kind == "way" && m.OSMID == way(2) }) ||
		overrun.Shape[0] != from || overrun.Shape[len(overrun.Shape)-1] != beyond ||
		!slices.ContainsFunc(overrun.Marked, func(m planner.Marked) bool { return m.Kind == "barrier" && m.OSMID == gate }) {
		t.Fatalf("expected marked approach and same gate: %v, %v", ordinary.Marked, overrun.Marked)
	}
	load, err := fx.store.CurrentLoad(t.Context())
	if err != nil || load.SHA256 != fx.tiles {
		t.Fatalf("expected current tile publication: %+v, %v", load, err)
	}
	traces, err := fx.store.WarnedTrace(t.Context(), load, [][]planner.Edge{ordinary.Edges, overrun.Edges})
	if err != nil || len(traces) != 2 {
		t.Fatalf("ordinary and longer traces: %+v, %v", traces, err)
	}
	start, junction := fx.opl.nodes[node(1)], fx.opl.nodes[node(2)]
	if !(start.lat == from.Latitude && junction.lat == from.Latitude && start.lon < from.Longitude && from.Longitude < junction.lon) {
		t.Fatal("origin must be inside the first source segment")
	}
	wantStart := (from.Longitude - start.lon) / (junction.lon - start.lon)
	for i, dest := range []planner.Point{to, beyond} {
		trace := traces[i]
		if len(trace) != 4 {
			t.Fatalf("drive %d: expected four source steps, got %+v", i, trace)
		}
		// Allow floating-point roundoff only at the two interior endpoints.
		wantEnd := (dest.Longitude - g.lon) / (end.lon - g.lon)
		if !(math.Abs(trace[0].From-wantStart) < 1e-10 && math.Abs(trace[3].To-wantEnd) < 1e-10) {
			t.Fatalf("drive %d: expected offsets %g and %g, got %+v", i, wantStart, wantEnd, trace)
		}
		want := []planner.SourceSpan{
			{WayID: way(1), A: node(1), B: node(2), From: trace[0].From, To: 1},
			{WayID: way(2), A: node(2), B: node(3), To: 1},
			{WayID: way(3), A: node(3), B: gate, GateB: true, To: 1},
			{WayID: way(3), Segment: 1, A: gate, B: node(5), GateA: true, To: trace[3].To},
		}
		if !slices.Equal(trace, want) {
			t.Fatalf("drive %d: got %+v, want %+v", i, trace, want)
		}
	}
	if !(traces[0][3].To < traces[1][3].To) {
		t.Fatalf("lost strict overrun past gate %d: %+v", gate, traces)
	}

	for _, pos := range []planner.StoppingPosition{outside, inside} {
		car, err := fx.routing.ResolveDrivingStop(t.Context(), pos)
		if err != nil || car == nil || car.At != pos.At || car.WayID != pos.DrivingWayID {
			t.Fatalf("expected exact correlation for %+v: %+v, %v", pos, car, err)
		}
		checkWarnedOffer(t, base, pos, planner.OfferEligible)
	}
	got := base.Promotion().Route.Legs[0]
	if !got.Warned || !slices.Equal(got.Shape, direct.Legs[0].Shape) || !slices.Equal(got.Marked, direct.Legs[0].Marked) || !slices.Equal(wayIDs(got.Edges), wayIDs(direct.Legs[0].Edges)) {
		t.Fatal("ordered probes changed the ordinary warned drive")
	}

	// Even matching these vertices in order cannot replace classification.
	stops := []planner.Stop{{At: from, Zone: 1, Time: time.Second}, {At: to, Zone: 2, Time: time.Second}}
	for _, order := range []string{"outside first", "inside first"} {
		alts, err := p.Alternatives(t.Context(), req, func(context.Context, planner.Journey) ([]planner.Stop, error) { return slices.Clone(stops), nil })
		if !errors.Is(err, planner.ErrStopNotOnRoute) || len(alts) != 0 {
			t.Fatalf("bare stops %s: %d alternatives, %v", order, len(alts), err)
		}
		slices.Reverse(stops)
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
		// offerPlanner promotes a synthetic zone at the last vertex.
		// Both roads must actually offer the same probe geometry there.
		promotion := base.Promotion()
		if len(promotion.Route.Legs) != 1 || len(promotion.Zones) != 1 {
			t.Fatalf("expected one leg and one promoted zone, got %d and %d", len(promotion.Route.Legs), len(promotion.Zones))
		}
		l, z := promotion.Route.Legs[0], promotion.Zones[0]
		gate := gateOf(l)
		if z.ID != 1 || z.Latitude != req.Destination.Latitude || z.Longitude != req.Destination.Longitude ||
			len(l.Shape) == 0 || l.Shape[len(l.Shape)-1] != req.Destination ||
			len(l.Edges) == 0 || l.Edges[len(l.Edges)-1].WayID != way(3) {
			t.Fatalf("gate %d: expected the promoted endpoint on the common exit way", gate)
		}
		byGate[gate] = base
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
	checkWarnedOffer(t, base, pos, planner.OfferWithheld)

	// Unlike the off-route point, this exact visit matches both drives.
	// Promotion through the other gate cannot replace the no-stop plan.
	shared := offerPoint(req.Destination, way(3))
	checkWarnedOffer(t, base, shared, planner.OfferEligible)
	checkWarnedOffer(t, byGate[other], shared, planner.OfferWithheld)
}
