//go:build valhalla

package accessstore_test

// #248's acceptance criteria, against the committed extract: the tables loaded
// from it, the tiles a real Valhalla serves built from the same file, and the
// extract read independently as OPL, as integration_test.go (#255) does, whose
// helpers these share.
//
// EACH TEST ESTABLISHES ITS PREMISE FROM THE EXTRACT FIRST: that the marked way
// or barrier is there with its marking and no other access key, that the ends
// lie on ways the reading leaves unmarked, that the marking lies on a
// connection between them, and that any avoiding connection the case names is
// in the file and longer, along ways of the same class, so the connection
// along the marking is the quickest. A run against an extract that no longer
// holds the case fails there rather than passing vacuously.
//
// The quickest connection is read from the file's geometry, not asked of the
// engine: Valhalla 3.9.1 keeps off a destination-only way or a private gate on
// its first pass whatever `ignore_access` says (CI's first run of #248, PR
// #270), so no request names the quickest connection with the marking's cost
// set aside. Each test logs which way the engine itself first went.
//
// Most cases are synthetic (`testdata/README.md` § The synthetic cases): each
// criterion names a road layout — a marking with a way around it, a home on a
// private road with a second way out — that the extract held no instance of,
// so each is a small road network of its own in the Kattegat, joined to
// nothing.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Exercise the real access_run_points tie-break and candidate query on
// the disposable CI tables. The last segment may round onto the start
// even when neither of its vertices rounds there (#337).
// Mirror the exits about longitude zero. At 11 degrees the two nominally
// equal distances round differently in PostGIS, making one run overlong.
func TestRunEntryAtOverlappingNodes(t *testing.T) {
	fx := setUp(t)
	t.Cleanup(func() { fx.load(t) })
	ctx := t.Context()
	const base int64 = 800000000000000001
	if _, err := fx.pool.Exec(ctx, `
		WITH gate AS (
			INSERT INTO public.access_barrier(node_id, barrier, access, geom)
			VALUES (45, 'gate', 'private', ST_GeogFromText('SRID=4326;POINT(-0.001 57.001)'))
			RETURNING node_id)
		INSERT INTO public.access_barrier_way(way_id,node_id) SELECT 8,node_id FROM gate`); err != nil {
		t.Fatal(err)
	}
	add := func(t *testing.T, id int64, line string, nodes ...int64) {
		t.Helper()
		_, err := fx.pool.Exec(ctx, `
				INSERT INTO public.access_way(way_id, access, geom, nodes)
				VALUES ($1::bigint, 'private', ST_GeogFromText($2::text), $3::bigint[])`,
			id, "SRID=4326;LINESTRING("+line+")", nodes)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fx.pool.Exec(ctx, `INSERT INTO public.access_way_exit(way_id,node_id) VALUES ($1,$2)`, id, nodes[1]); err != nil {
			t.Fatal(err)
		}
	}
	run := func(id int64, from, to float64) (planner.RunMeasure, error) {
		return fx.store.Run(ctx, []planner.Edge{{WayID: id, Shape: []planner.Point{{Longitude: from, Latitude: 57}, {Longitude: to, Latitude: 57}}}})
	}
	for i, tc := range []struct {
		name, line string
		start      float64
		want       string
	}{
		{"two levels", "0 57,0.001 57,0.001 57.001,0 57", 0, "refuse"},
		{"rounded endpoint", "0 57,0.001 57,0.001 57.001,0 57.0000002", 0, "refuse"},
		{"rounded segment", "0 57,0.001 57,0.001 57.0000002,-0.001 57.0000002", 0, "refuse"},
		{"exact overlapping interiors", "0 57,0.001 57,0.001 57,0 57", 0.0005, "refuse"},
		{"overlapping interiors", "0 57,0.001 57,0.001 57.0000002,0 57.0000002", 0.0005, "refuse"},
		{"collapsed adjacent nodes", "0 57,0.0000002 57,0.001 57.001,0 57.001", 0, "refuse"},
		{"unique vertex", "0 57,0.001 57,0.001 57.001,0 57.001", 0, "shared"},
		{"unique interior", "0 57,0.001 57,0.001 57.001,0 57.001", 0.0005, "interior"},
		{"rounded interior", "0 57.0000002,0.001 57.0000002,0.001 57.001,0 57.001", 0.0005, "interior"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := base + int64(i)*5
			add(t, first, tc.line, first, first+1, first+2, first+3)
			if tc.want == "shared" || tc.name == "two levels" || tc.name == "rounded endpoint" {
				add(t, first+4, "0 57,-0.001 57", first, first+4)
			}
			got, err := run(first, tc.start, 0.001)
			switch tc.want {
			case "refuse":
				if !errors.Is(err, planner.ErrNoLeastRun) {
					t.Fatalf("ambiguous placement gave %+v (%v), want ErrNoLeastRun", got, err)
				}
			case "interior":
				if err != nil || got.Entry != 0 || got.EntrySegment != 1 {
					t.Fatalf("interior gave %+v (%v), want segment 1 alone", got, err)
				}
			}
			start := planner.Point{Longitude: tc.start, Latitude: 57}
			if tc.want == "interior" {
				checkEntranceReplay(t, fx, first, start, true, true)
			}
			if tc.want == "shared" || tc.name == "two levels" || tc.name == "rounded endpoint" {
				checkEntranceReplay(t, fx, first, start, tc.want == "shared", false)
			}
			if tc.want == "shared" {
				other, otherErr := run(first+4, 0, -0.001)
				if err != nil || otherErr != nil || got.Entry != first || other.Entry != first {
					t.Fatalf("shared node %d gave entries %d (%v), %d (%v)", first, got.Entry, err, other.Entry, otherErr)
				}
				if got.Marked <= 0 || got.Marked != got.Least || other.Marked != other.Least || got.Marked != other.Marked ||
					got.Exit != first+1 || other.Exit != first+4 {
					t.Fatalf("want two distinct exits at exactly the least distance, got %+v and %+v", got, other)
				}
				var lengths []float64
				if err := fx.pool.QueryRow(ctx, `SELECT segment_metres FROM public.access_run_network($1::bigint) WHERE network_way = $1::bigint`, first).Scan(&lengths); err != nil {
					t.Fatal(err)
				}
				last := planner.Point{Longitude: 0, Latitude: 57.001}
				bend := planner.Point{Longitude: 0.001, Latitude: 57.001}
				exit := planner.Point{Longitude: 0.001, Latitude: 57}
				trace := func(points ...planner.Point) (planner.RunMeasure, error) {
					return fx.store.Run(ctx, []planner.Edge{{WayID: first, Shape: points}})
				}
				back, err := trace(last, bend, exit)
				if err != nil || back.Entry != first+3 || got.Marked != lengths[0] || back.Marked != lengths[2]+lengths[1] || back.Least != back.Marked {
					t.Errorf("direct %+v, bent %+v (%v), segments %v", got, back, err, lengths)
				}
				for _, shape := range [][]planner.Point{{last, exit}, {last, start, exit}, {start, bend, exit}} {
					if m, err := trace(shape...); !errors.Is(err, planner.ErrNoLeastRun) {
						t.Errorf("wrong bend %v measured %+v (%v)", shape, m, err)
					}
				}
			}
		})
	}
	for i, layout := range []string{"ambiguous", "unique", "repeated"} {
		for j, reversed := range []bool{false, true} {
			t.Run(fmt.Sprintf("paired exits %s reversed=%t", layout, reversed), func(t *testing.T) {
				checkPairedExits(t, fx, base+200+int64(2*i+j)*6, reversed, layout)
			})
		}
	}
	t.Run("later edge returns near its start", func(t *testing.T) {
		const way = base + 100
		add(t, way, "11 57,11.001 57,11.002 57,11.002 57.001,11.001 57.0000002", way, way+1, way+2, way+3, way+4)
		if _, err := fx.pool.Exec(ctx, `INSERT INTO public.access_way_exit(way_id,node_id) VALUES ($1,$2)`, way, way+4); err != nil {
			t.Fatal(err)
		}
		checkLaterExit(t, fx, way)
	})
}

// Gate 45 on way 8 prompts a retry via way 2 if the first trace is
// proven to take the least exit Z. The retry can hide a longer run (#336).
func checkPairedExits(t *testing.T, fx *fixture, way int64, reversed bool, layout string) {
	t.Helper()
	points := []string{"0.0010012 56.9999996", "0.0009996 56.9999996", "0 57", "0.001 57.0000004", "0.0010011 56.9999997"}
	nodes := []int64{way, way + 1, way + 2, way + 3, way + 4}
	z := planner.Point{Longitude: 0.001001, Latitude: 57}
	switch layout {
	case "unique":
		points[3], points[4] = "0.00101 57", "0.00102 57"
	case "repeated":
		// Z,A,H,B,D,C. B and D both decode to A, C decodes to Z.
		points = []string{"0.0019996 56.9999996", "0.001 56.9999996", "0 57", "0.001 57.0000004", "0.0010001 57", "0.0020004 57.0000004"}
		nodes = append(nodes, way+5)
		z.Longitude = 0.002
	}
	if reversed {
		slices.Reverse(points)
		slices.Reverse(nodes)
	}
	if _, err := fx.pool.Exec(t.Context(), `
		WITH w AS (
			INSERT INTO public.access_way(way_id, access, geom, nodes)
			VALUES ($1::bigint, 'private', ST_GeogFromText($2::text), $3::bigint[])
			RETURNING way_id, nodes)
		INSERT INTO public.access_way_exit(way_id,node_id)
		SELECT way_id, unnest(ARRAY[nodes[1], nodes[cardinality(nodes)]]) FROM w`,
		way, "SRID=4326;LINESTRING("+strings.Join(points, ",")+")", nodes); err != nil {
		t.Fatal(err)
	}

	h := planner.Point{Latitude: 57}
	a := planner.Point{Longitude: 0.001, Latitude: 57}
	out := planner.Edge{WayID: way, Shape: []planner.Point{h, a, z}}
	retry := out
	m, err := fx.store.Run(t.Context(), []planner.Edge{out})
	if layout == "ambiguous" {
		if !errors.Is(err, planner.ErrNoLeastRun) {
			t.Errorf("paired exits measured %+v (%v), want ErrNoLeastRun", m, err)
		}
	} else if err != nil || m.Entry != way+2 || m.Exit != way || m.Marked <= 0 || m.Marked != m.Least {
		t.Fatalf("want Z at the least, got %+v (%v)", m, err)
	}
	switch layout {
	case "unique":
		b := planner.Point{Longitude: 0.00101, Latitude: 57}
		c := planner.Point{Longitude: 0.00102, Latitude: 57}
		other, err := fx.store.Run(t.Context(), []planner.Edge{{WayID: way, Shape: []planner.Point{h, b, c}}})
		if err != nil || other.Entry != m.Entry || other.Exit != way+4 || other.Least != m.Least || other.Marked <= other.Least {
			t.Fatalf("want longer run to C, got %+v (%v)", other, err)
		}
	case "repeated":
		retry.Shape = []planner.Point{h, a, a, z}
		for _, shape := range [][]planner.Point{retry.Shape, {h, h, a, a, a, z, z}} {
			got, err := fx.store.Run(t.Context(), []planner.Edge{{WayID: way, Shape: shape}})
			if !errors.Is(err, planner.ErrNoLeastRun) {
				t.Errorf("repeated bend %v measured %+v (%v), want ErrNoLeastRun", shape, got, err)
			}
		}
		// Repeats at the ends and a stationary subsequent edge still prove Z.
		control := []planner.Edge{
			{WayID: way, Shape: []planner.Point{h, h, a, z, z}},
			{WayID: way, Shape: []planner.Point{z, z}},
		}
		if got, err := fx.store.Run(t.Context(), control); err != nil || got.Exit != m.Exit || got.Marked != m.Marked || got.Least != m.Least {
			t.Errorf("stationary repeats measured %+v (%v), want %+v", got, err, m)
		}
	}

	gate := planner.Point{Longitude: -0.001, Latitude: 57.001}
	dest := planner.Point{Longitude: 0.003, Latitude: 57}
	for _, arrival := range []bool{false, true} {
		req := planner.Request{Origin: h, Destination: dest}
		answers := [][]planner.Edge{
			{out, {WayID: 8, Shape: []planner.Point{z, gate}}, {WayID: 3, Shape: []planner.Point{gate, dest}}},
			{retry, {WayID: 2, Shape: []planner.Point{z, dest}}},
		}
		if arrival {
			req.Origin, req.Destination = dest, h
			for _, edges := range answers {
				slices.Reverse(edges)
				for i := range edges {
					edges[i].Shape = slices.Clone(edges[i].Shape)
					slices.Reverse(edges[i].Shape)
				}
			}
		}
		for _, path := range []string{"Plan", "PlanLeg"} {
			r := &entranceReplay{AccessMarkings: fx.store, tiles: fx.tiles, answers: answers}
			leg, err := r.plan(t, path, req)
			wantCalls := 2
			if layout == "ambiguous" {
				wantCalls = 1
			}
			ok := errors.Is(err, planner.ErrCrossesMarking) && len(leg.Edges) == 0 && r.calls == wantCalls
			if layout == "unique" {
				ok = err == nil && !leg.Warned && r.calls == 2 && len(leg.Edges) == 2 &&
					leg.Edges[0].WayID == answers[1][0].WayID && leg.Edges[1].WayID == answers[1][1].WayID
			}
			if !ok {
				t.Errorf("%s arrival=%t returned %+v (%v) after %d requests, want clean retry only for unique Z", path, arrival, leg, err, r.calls)
			}
		}
	}
}

func checkLaterExit(t *testing.T, fx *fixture, way int64) {
	t.Helper()
	h := planner.Point{Longitude: 11, Latitude: 57}
	j := planner.Point{Longitude: 11.001, Latitude: 57}
	b := planner.Point{Longitude: 11.002, Latitude: 57}
	c := planner.Point{Longitude: 11.002, Latitude: 57.001}
	dest := planner.Point{Longitude: 11.003, Latitude: 57}
	// The provider encodes D (57.0000002) as J, retaining B and C.
	marked := []planner.Edge{
		{WayID: way, Shape: []planner.Point{h, j}},
		{WayID: way, Shape: []planner.Point{j, b, c, j}},
	}
	var lengths []float64
	if err := fx.pool.QueryRow(t.Context(), `SELECT segment_metres FROM public.access_run_network($1::bigint)`, way).Scan(&lengths); err != nil {
		t.Fatal(err)
	}
	for i := range marked {
		run := marked[:i+1]
		m, err := fx.store.Run(t.Context(), run)
		exit, length := way+1, lengths[0]
		if i == 1 {
			exit, length = way+4, lengths[0]+lengths[1]+lengths[2]+lengths[3]
		}
		if err != nil || m.Entry != way || m.Exit != exit || m.Marked != length || m.Least != lengths[0] {
			t.Fatalf("run of %d edges measured %+v (%v), want exit %d and %v m against %v m", len(run), m, err, exit, length, lengths[0])
		}
		for _, reverse := range []bool{false, true} {
			from, to := h, dest
			edges := append(slices.Clone(run), planner.Edge{WayID: 2, Shape: []planner.Point{j, dest}})
			if reverse {
				from, to = to, from
				slices.Reverse(edges)
				for k := range edges {
					edges[k].Shape = slices.Clone(edges[k].Shape)
					slices.Reverse(edges[k].Shape)
				}
			}
			r := &entranceReplay{AccessMarkings: fx.store, tiles: fx.tiles, answers: [][]planner.Edge{edges}}
			p, err := planner.New(r, heldCopy{}, r, tilesFrom(fx.tiles), planner.EndsWithin(1), planner.AvoidUpTo(testAvoidance))
			if err != nil {
				t.Fatal(err)
			}
			leg, err := p.PlanLeg(t.Context(), planner.LegEnd{At: from, EnteredByUser: true}, planner.LegEnd{At: to, EnteredByUser: true})
			if i == 0 && (err != nil || len(leg.Edges) != len(edges) || leg.Warned) {
				t.Errorf("direct exit refused or warned (reverse=%t): %+v (%v)", reverse, leg, err)
			}
			if i == 1 && (!errors.Is(err, planner.ErrCrossesMarking) || len(leg.Edges) != 0 || r.calls != 1) {
				t.Errorf("overlong run (reverse=%t) gave %+v (%v), want refusal without a retry", reverse, leg, err)
			}
		}
	}
}

// Replay decoded shapes against the real PostGIS Crossings and Run.
// The disposable additions aren't part of the extract's publication.
type entranceReplay struct {
	planner.AccessMarkings
	tiles   string
	answers [][]planner.Edge
	calls   int
}

func (r *entranceReplay) CurrentLoad(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: 1, SHA256: r.tiles}, nil
}

func (r *entranceReplay) Route(context.Context, planner.Point, planner.Point, []planner.Point) (planner.Route, error) {
	r.calls++
	if r.calls > len(r.answers) {
		return planner.Route{}, errors.New("unexpected entrance retry")
	}
	return planner.Route{Edges: r.answers[r.calls-1]}, nil
}

func (*entranceReplay) Excluded(context.Context, []planner.Point) ([][]int64, error) {
	return [][]int64{{8}}, nil
}

func (r *entranceReplay) plan(t *testing.T, path string, req planner.Request) (planner.Leg, error) {
	t.Helper()
	p, err := planner.New(r, heldCopy{}, r, tilesFrom(r.tiles), planner.EndsWithin(1), planner.AvoidUpTo(testAvoidance))
	if err != nil {
		t.Fatal(err)
	}
	if path == "PlanLeg" {
		return p.PlanLeg(t.Context(), planner.LegEnd{At: req.Origin, EnteredByUser: true}, planner.LegEnd{At: req.Destination, EnteredByUser: true})
	}
	j, err := p.Plan(t.Context(), req)
	if len(j.Legs) == 0 {
		return planner.Leg{}, err
	}
	return j.Legs[len(j.Legs)-1], err
}

func checkEntranceReplay(t *testing.T, fx *fixture, first int64, start planner.Point, allowed, interior bool) {
	t.Helper()
	exit := planner.Point{Longitude: 0.001, Latitude: 57}
	bend := planner.Point{Longitude: 0.001, Latitude: 57.001}
	other := planner.Point{Longitude: -0.001, Latitude: 57}
	gate := planner.Point{Longitude: -0.001, Latitude: 57.001}
	dest := planner.Point{Longitude: 0.002, Latitude: 57}
	origin := planner.Point{Longitude: 0.003, Latitude: 57}
	edge := func(id int64, points ...planner.Point) planner.Edge { return planner.Edge{WayID: id, Shape: points} }
	out := edge(first, start, exit)
	if !allowed {
		// 101 rounds onto 100. Only 101 → 30 → 20 → 100 is drivable.
		out = edge(first, start, bend, exit)
		if got, err := fx.store.Run(t.Context(), []planner.Edge{out}); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatalf("bent trace measured %+v (%v), want refusal", got, err)
		}
	}
	for _, path := range []string{"adjacent", "Plan", "PlanLeg"} {
		if interior && path != "adjacent" {
			continue
		}
		req := planner.Request{Origin: start, Destination: dest}
		initial := []planner.Edge{edge(first+4, start, other), edge(8, other, gate), edge(3, gate, dest)}
		wantCalls := 2
		if path == "adjacent" {
			req.Origin, req.Intermediates = origin, []planner.Point{start}
			initial = []planner.Edge{edge(3, origin, exit), edge(first, exit, start)}
			if !allowed {
				wantCalls = 1 // already ambiguous on arrival
			}
		}
		r := &entranceReplay{AccessMarkings: fx.store, tiles: fx.tiles, answers: [][]planner.Edge{initial, {out, edge(2, exit, dest)}}}
		last, err := r.plan(t, path, req)
		ok := errors.Is(err, planner.ErrCrossesMarking) && len(last.Edges) == 0
		if allowed {
			ok = err == nil && len(last.Edges) == 2 && last.Edges[0].WayID == first && !last.Warned
		}
		if !ok || r.calls != wantCalls {
			t.Errorf("%s returned %+v (%v) after %d requests, want allowed=%t after %d", path, last, err, r.calls, allowed, wantCalls)
		}
	}
}

// testAvoidance is this test's avoidance bound, not the service's, which the
// deployment configures (`config.LoadAccessAvoidance`). No case here needs
// more than one or two answers avoided; the bound only stops a provider that
// ignores what it is told.
const testAvoidance = 4

const syntheticNote248 = "synthetic, not from OpenStreetMap: TurfGPS #248 test case"

// The synthetic cases' ids and places, as the generator wrote them: case c's
// nodes are syntheticBase + 10000 + 100c + k and its ways syntheticBase + 1000
// + 20c + k, and it lies along 57.050 + 0.006c ° N.
func synNode(c, k int) int64 { return syntheticBase + 10000 + int64(c)*100 + int64(k) }
func synWay(c, k int) int64  { return syntheticBase + 1000 + int64(c)*20 + int64(k) }
func synLat(c int) float64   { return 57.050 + float64(c)*0.006 }

// transitCase is a road of three ways east — the from-way, the case way, the
// to-way — between points on the first and the last, and, where detour is
// set, an unmarked way round the case way to the north. The marking is on the
// case way, or on the node in its middle.
type transitCase struct {
	c        int
	name     string
	wayTags  map[string]string
	nodeTags map[string]string
	backward bool // the case way's nodes run east to west, so the route drives it backward
	detour   bool
}

func (tc transitCase) from() planner.Point {
	return planner.Point{Latitude: synLat(tc.c), Longitude: 11.7010}
}
func (tc transitCase) to() planner.Point {
	return planner.Point{Latitude: synLat(tc.c), Longitude: 11.7080}
}
func (tc transitCase) caseWay() int64 { return synWay(tc.c, 2) }
func (tc transitCase) middle() int64  { return synNode(tc.c, 3) }

var (
	ac2Cases = []transitCase{
		{c: 0, name: "access=private", wayTags: map[string]string{"access": "private"}, detour: true},
		{c: 1, name: "access=destination", wayTags: map[string]string{"access": "destination"}, detour: true},
		{c: 2, name: "access=customers", wayTags: map[string]string{"access": "customers"}, detour: true},
		{c: 3, name: "access=delivery", wayTags: map[string]string{"access": "delivery"}, detour: true},
		{c: 4, name: "access=permit", wayTags: map[string]string{"access": "permit"}, detour: true},
		{c: 5, name: "access=residents", wayTags: map[string]string{"access": "residents"}, detour: true},
		{c: 6, name: "access=restricted", wayTags: map[string]string{"access": "restricted"}, detour: true},
		{c: 7, name: "access=military, a value no table lists", wayTags: map[string]string{"access": "military"}, detour: true},
		{c: 8, name: "motor_vehicle=unknown, a value no table lists", wayTags: map[string]string{"motor_vehicle": "unknown"}, detour: true},
		{c: 9, name: "motorcar=private with access=yes", wayTags: map[string]string{"motorcar": "private", "access": "yes"}, detour: true},
		{c: 10, name: "motor_vehicle=private with access=yes", wayTags: map[string]string{"motor_vehicle": "private", "access": "yes"}, detour: true},
		{c: 11, name: "vehicle=private with access=yes", wayTags: map[string]string{"vehicle": "private", "access": "yes"}, detour: true},
	}
	ac3Cases = []transitCase{
		{c: 12, name: "a lift_gate marked residents", nodeTags: map[string]string{"barrier": "lift_gate", "access": "residents"}, detour: true},
		{c: 13, name: "a gate marked on motor_vehicle", nodeTags: map[string]string{"barrier": "gate", "motor_vehicle": "private"}, detour: true},
	}
	ac14Barrier = transitCase{c: 14, name: "a gate carrying access=private with motorcar=yes", nodeTags: map[string]string{"barrier": "gate", "access": "private", "motorcar": "yes"}}
	ac15Cases   = []transitCase{
		{c: 15, name: "access=public", wayTags: map[string]string{"access": "public"}},
		{c: 16, name: "motor_vehicle=allowed", wayTags: map[string]string{"motor_vehicle": "allowed"}},
	}
	ac16Case  = transitCase{c: 17, name: "access=no and no more specific key", wayTags: map[string]string{"access": "no"}, detour: true}
	ac17Cases = []transitCase{
		{c: 18, name: "a way carrying access=private with bicycle=yes and foot=yes", wayTags: map[string]string{"access": "private", "bicycle": "yes", "foot": "yes"}, detour: true},
		{c: 19, name: "a bus gate: a way carrying motor_vehicle=private with psv=yes", wayTags: map[string]string{"motor_vehicle": "private", "psv": "yes"}, detour: true},
		{c: 20, name: "a way carrying motor_vehicle=destination with motorcycle=yes", wayTags: map[string]string{"motor_vehicle": "destination", "motorcycle": "yes"}, detour: true},
		{c: 21, name: "a gate carrying access=private with bicycle=yes and foot=yes", nodeTags: map[string]string{"barrier": "gate", "access": "private", "bicycle": "yes", "foot": "yes"}, detour: true},
	}
	ac18Cases = []transitCase{
		{c: 22, name: "only motor_vehicle:backward=no, driven forward", wayTags: map[string]string{"motor_vehicle:backward": "no"}, detour: true},
		{c: 23, name: "only access:forward=private, driven backward", wayTags: map[string]string{"access:forward": "private"}, backward: true, detour: true},
	}
	ac19Cases = []transitCase{
		{c: 24, name: "a node carrying access=private and no barrier key", nodeTags: map[string]string{"access": "private"}, detour: true},
		{c: 25, name: "a node carrying motor_vehicle=destination and no barrier key", nodeTags: map[string]string{"motor_vehicle": "destination"}, detour: true},
	}
	ac20Cases = []transitCase{
		{c: 26, name: "motorcar=yes with motor_vehicle:backward=no, driven forward", wayTags: map[string]string{"motorcar": "yes", "motor_vehicle:backward": "no"}, detour: true},
		{c: 27, name: "motor_vehicle=yes with access:forward=private, driven backward", wayTags: map[string]string{"motor_vehicle": "yes", "access:forward": "private"}, backward: true, detour: true},
	}
	ac22Case = transitCase{c: 28, name: "access=private with motor_vehicle:conditional=yes @ (Mo-Fr 08:00-18:00)",
		wayTags: map[string]string{"access": "private", "motor_vehicle:conditional": "yes @ (Mo-Fr 08:00-18:00)"}, detour: true}
)

// --- premises ---------------------------------------------------------------

// synthetic248 fails the test unless the way or node is one of #248's
// synthetic cases with every tag named and no access key beyond them.
func synthetic248(t *testing.T, set map[int64]feature, kind string, id int64, tags map[string]string) feature {
	t.Helper()

	ft := premise(t, set, kind, id, tags)

	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}

	onlyKeys(t, kind, id, ft, keys...)

	if id < syntheticBase || (kind == "way" && ft.tags["note"] != syntheticNote248) {
		t.Fatalf("the premise does not hold: %s %d (note %q) is not one of #248's synthetic cases", kind, id, ft.tags["note"])
	}

	return ft
}

// plainWay fails the test unless the synthetic way carries no access key and
// runs between the two nodes, in that order.
func (fx *fixture) plainWay(t *testing.T, id, from, to int64) {
	t.Helper()

	ft := synthetic248(t, fx.opl.ways, "way", id, nil)
	if carries(ft.tags) || len(ft.nodes) < 2 || ft.nodes[0] != from || ft.nodes[len(ft.nodes)-1] != to {
		t.Fatalf("the premise does not hold: way %d carries %v and runs %v, want no access key and %d to %d", id, ft.tags, ft.nodes, from, to)
	}
}

// casePremise establishes a transit case from the extract and the engine.
func (fx *fixture) casePremise(t *testing.T, tc transitCase, wantMarked bool) {
	t.Helper()

	b, c := synNode(tc.c, 2), synNode(tc.c, 4)

	fx.plainWay(t, synWay(tc.c, 1), synNode(tc.c, 1), b)
	fx.plainWay(t, synWay(tc.c, 3), c, synNode(tc.c, 5))

	if tc.detour {
		p, q := synNode(tc.c, 6), synNode(tc.c, 7)
		fx.plainWay(t, synWay(tc.c, 4), b, p)
		fx.plainWay(t, synWay(tc.c, 5), p, q)
		fx.plainWay(t, synWay(tc.c, 6), q, c)
	} else if _, ok := fx.opl.ways[synWay(tc.c, 4)]; ok {
		t.Fatalf("the premise does not hold: case %d has a way round its case way, want none", tc.c)
	}

	order := []int64{b, tc.middle(), c}
	if tc.backward {
		slices.Reverse(order)
	}

	way := synthetic248(t, fx.opl.ways, "way", tc.caseWay(), tc.wayTags)
	if !slices.Equal(way.nodes, order) {
		t.Fatalf("the premise does not hold: the case way runs %v, want %v", way.nodes, order)
	}

	tags := way.tags

	if tc.nodeTags != nil {
		if carries(way.tags) {
			t.Fatalf("the premise does not hold: the way carrying the case's node is itself tagged %v", way.tags)
		}

		tags = synthetic248(t, fx.opl.nodes, "node", tc.middle(), tc.nodeTags).tags
	}

	if marked(tags) != wantMarked {
		t.Fatalf("the premise does not hold: the independent reading gives marked=%v for %v, want %v", marked(tags), tags, wantMarked)
	}

	if tc.detour {
		fx.shorter(t, []int64{tc.caseWay()}, []int64{synWay(tc.c, 4), synWay(tc.c, 5), synWay(tc.c, 6)})
	}

	if route, err := fx.routing.Route(t.Context(), tc.from(), tc.to(), nil); err == nil {
		t.Logf("the engine's own route, nothing avoided, runs along %v", wayIDs(route.Edges))
	}
}

// length is the length in metres, by PostGIS on geography, of the synthetic
// ways as the independent reading draws them.
func (fx *fixture) length(t *testing.T, ways ...int64) float64 {
	t.Helper()

	var total float64

	for _, id := range ways {
		ft := fx.opl.ways[id]

		points := make([]string, len(ft.nodes))
		for i, n := range ft.nodes {
			points[i] = fmt.Sprintf("%.7f %.7f", fx.opl.nodes[n].lon, fx.opl.nodes[n].lat)
		}

		var m float64
		if err := fx.pool.QueryRow(t.Context(), `SELECT ST_Length(ST_GeogFromText('SRID=4326;LINESTRING(' || $1 || ')'))`,
			strings.Join(points, ",")).Scan(&m); err != nil {
			t.Fatal(err)
		}

		total += m
	}

	return total
}

// shorter fails the test unless the connection along the first ways is
// shorter than the one along the second, every way of both of one class: the
// first is then the quickest.
func (fx *fixture) shorter(t *testing.T, along, around []int64) {
	t.Helper()

	class := fx.opl.ways[along[0]].tags["highway"]
	for _, id := range append(slices.Clone(along), around...) {
		if c := fx.opl.ways[id].tags["highway"]; c != class {
			t.Fatalf("the premise does not hold: way %d is highway=%s, want every way of both connections %s", id, c, class)
		}
	}

	if a, b := fx.length(t, along...), fx.length(t, around...); !(a < b) {
		t.Fatalf("the premise does not hold: the connection along the marking is %.1f m and the one round it %.1f m, want it the shorter", a, b)
	} else {
		t.Logf("the connection along the marking is %.1f m, the one round it %.1f m", a, b)
	}
}

// --- what is measured -------------------------------------------------------

// counting is the engine with every request it is asked recorded.
type counting struct {
	planner.RoutingProvider

	mu     sync.Mutex
	avoids [][]planner.Point
}

func (c *counting) Route(ctx context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	c.mu.Lock()
	c.avoids = append(c.avoids, slices.Clone(avoid))
	c.mu.Unlock()

	return c.RoutingProvider.Route(ctx, from, to, avoid)
}

// Excluded is the engine's, so the planner asks it what a no-route answer kept
// a route off as it asks the engine without the record (planner.Exclusions).
func (c *counting) Excluded(ctx context.Context, avoid []planner.Point) ([][]int64, error) {
	ex, ok := c.RoutingProvider.(planner.Exclusions)
	if !ok {
		return nil, errors.New("the engine recorded cannot say what it keeps a route off")
	}

	return ex.Excluded(ctx, avoid)
}

// avoiding is the planner #248 builds: every leg checked, and a refused one
// asked for again up to testAvoidance times.
func (fx *fixture) avoiding(t *testing.T) (*planner.Planner, *counting) {
	t.Helper()

	routing := &counting{RoutingProvider: fx.routing}

	p, err := planner.New(routing, heldCopy{}, fx.store, tilesFrom(fx.tiles), planner.AvoidUpTo(testAvoidance), planner.EndsWithin(endsAnywhere))
	if err != nil {
		t.Fatal(err)
	}

	return p, routing
}

// markedOn lists what the independent reading marks on the leg's edges: each
// way it marks, and each node it marks on an edge's way that the edge's
// stretch passes within a vertex of.
func (fx *fixture) markedOn(edges []planner.Edge) []string {
	var out []string

	for i, e := range edges {
		ft, ok := fx.opl.ways[e.WayID]
		if !ok {
			out = append(out, fmt.Sprintf("edge %d along way %d, which the reading does not hold", i, e.WayID))

			continue
		}

		if marked(ft.tags) {
			out = append(out, fmt.Sprintf("edge %d along the marked way %d", i, e.WayID))
		}

		for _, id := range ft.nodes {
			n := fx.opl.nodes[id]
			if !marked(n.tags) {
				continue
			}

			for _, p := range e.Shape {
				if math.Abs(p.Latitude-n.lat) <= 1e-6 && math.Abs(p.Longitude-n.lon) <= 1e-6 {
					out = append(out, fmt.Sprintf("edge %d past the marked node %d", i, id))

					break
				}
			}
		}
	}

	return out
}

// avoided plans the case's leg with the planner #248 builds and fails unless
// it is produced, runs along no way and past no node the independent reading
// marks, keeps off the case way, and the check finds nothing on it.
func (fx *fixture) avoided(t *testing.T, tc transitCase) {
	t.Helper()

	fx.casePremise(t, tc, true)

	p, routing := fx.avoiding(t)

	journey, err := p.Plan(t.Context(), planner.Request{Origin: tc.from(), Destination: tc.to()})
	if err != nil {
		t.Fatalf("Plan produced no leg though a connection avoiding the marking exists: %v (asked to avoid %v)", err, routing.avoids)
	}

	if len(journey.Legs) != 1 {
		t.Fatalf("the journey has %d legs, want 1", len(journey.Legs))
	}

	leg := journey.Legs[0]

	if found := fx.markedOn(leg.Edges); len(found) > 0 {
		t.Errorf("the leg crosses what the extract marks: %v", found)
	}

	if slices.Contains(wayIDs(leg.Edges), tc.caseWay()) {
		t.Errorf("the leg runs along the case way %d, want it kept off", tc.caseWay())
	}

	if crossings, err := fx.store.Crossings(t.Context(), leg.Edges); err != nil || len(crossings) > 0 {
		t.Errorf("the check finds %v, %v on the leg produced, want nothing", crossings, err)
	}

	// A connection avoiding the marking joins the ends, so the leg is not
	// warned (#271 AC3, `FR-129`'s fourth criterion).
	if leg.Warned || leg.Marked != nil {
		t.Errorf("the leg is identified as warned (%v), naming %+v; want a leg not warned", leg.Warned, leg.Marked)
	}

	t.Logf("the leg runs along %v; the engine was asked %d time(s), avoiding %v", wayIDs(leg.Edges), len(routing.avoids), routing.avoids)
}

// driven plans the leg with the planner #248 builds and fails unless it is
// produced along the way named, crossing nothing the reading or the check
// marks.
func (fx *fixture) driven(t *testing.T, from, to planner.Point, way int64) {
	t.Helper()

	p, _ := fx.avoiding(t)

	journey, err := p.Plan(t.Context(), planner.Request{Origin: from, Destination: to})
	if err != nil {
		t.Fatalf("Plan refused a leg along no marking: %v", err)
	}

	leg := journey.Legs[0]

	if !slices.Contains(wayIDs(leg.Edges), way) {
		t.Fatalf("the leg runs along %v, not along way %d", wayIDs(leg.Edges), way)
	}

	if found := fx.markedOn(leg.Edges); len(found) > 0 {
		t.Errorf("the leg crosses what the extract marks: %v", found)
	}

	if crossings, err := fx.store.Crossings(t.Context(), leg.Edges); err != nil || len(crossings) > 0 {
		t.Errorf("the check finds %v, %v on the leg, want nothing", crossings, err)
	}

	t.Logf("the leg runs along %v", wayIDs(leg.Edges))
}

// --- the criteria: transit --------------------------------------------------

// TestAC1AWayMarkedPrivateIsNotDrivenInTransit is #248 AC1 (`FR-125`, first
// criterion).
func TestAC1AWayMarkedPrivateIsNotDrivenInTransit(t *testing.T) {
	fx := setUp(t)
	fx.avoided(t, ac2Cases[0])
}

// TestAC2EveryValueOutsideThePermissiveSetIsExcluded is #248 AC2 (`FR-125`,
// first criterion; `RD-059`, `RD-062`): each listed value, two values no table
// lists, and a marking on each key more specific than access, beside
// access=yes.
func TestAC2EveryValueOutsideThePermissiveSetIsExcluded(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac2Cases {
		t.Run(tc.name, func(t *testing.T) { fx.avoided(t, tc) })
	}
}

// TestAC3AMarkedBarrierIsNotPassedInTransit is #248 AC3 (`FR-125`, first
// criterion; `RD-059`).
func TestAC3AMarkedBarrierIsNotPassedInTransit(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac3Cases {
		t.Run(tc.name, func(t *testing.T) { fx.avoided(t, tc) })
	}
}

// TestAC10WhereNothingAvoidsThemTheLegIsWarned is #248 AC10 (`FR-125`, third
// criterion) as `RD-067` amends it and #271 AC1 reads it: between points every
// drivable connection between which runs along a marked way, or past a marked
// barrier, the planner that asks again avoiding them produces no leg but a
// warned leg, which the two ends here, both locations the user entered, are
// given. The cases are #255's: Frönäs sjöväg's lift_gate, on the only road
// between its ends, and the synthetic road whose middle way carries
// motorcar=yes with motor_vehicle:backward=no, the only way between its outer
// two. Until #271 the test held the refusal; a leg one end of which is a
// stopping position the system chose is still refused, which #271 AC2 tests.
func TestAC10WhereNothingAvoidsThemTheLegIsWarned(t *testing.T) {
	fx := setUp(t)

	premise(t, fx.opl.nodes, "node", 8691377189, map[string]string{"barrier": "lift_gate", "access": "residents"})
	synthetic(t, fx.opl, synMotorcarBackward, map[string]string{"motorcar": "yes", "motor_vehicle:backward": "no"})

	for _, tc := range []legCase{crossingCases[1], directionalCases[len(directionalCases)-1]} {
		t.Run(tc.name, func(t *testing.T) {
			unmarkedEnd(t, fx.opl, tc.fromWay)
			unmarkedEnd(t, fx.opl, tc.toWay)

			p, routing := fx.avoiding(t)

			journey, err := p.Plan(t.Context(), planner.Request{Origin: tc.from, Destination: tc.to})
			if err != nil {
				t.Fatalf("Plan refused the journey: %v (asked to avoid %v)", err, routing.avoids)
			}

			leg := journey.Legs[0]
			fx.namesEveryMarking(t, leg)

			if len(routing.avoids) < 2 || len(routing.avoids[1]) == 0 {
				t.Errorf("the engine was asked %v, want it asked for the leg again avoiding the marking first", routing.avoids)
			}

			if !slices.ContainsFunc(leg.Marked, func(m planner.Marked) bool { return m.Kind == tc.kind && m.OSMID == tc.feature }) {
				t.Errorf("the warned leg names %+v, want the %s %d", leg.Marked, tc.kind, tc.feature)
			}

			t.Logf("warned: the leg runs along %v; asked to avoid %v", wayIDs(leg.Edges), routing.avoids)
		})
	}
}

// TestAC14AMoreSpecificKeysPermissionIsDriven is #248 AC14 (`FR-125`, fifth
// criterion; `RD-063`): Ringvägen, access=no with motor_vehicle=yes (#255's
// AC3 case), and a gate carrying access=private with motorcar=yes.
func TestAC14AMoreSpecificKeysPermissionIsDriven(t *testing.T) {
	fx := setUp(t)

	t.Run("a way carrying access=no with motor_vehicle=yes", func(t *testing.T) {
		ringvagen := premise(t, fx.opl.ways, "way", 107135272, map[string]string{"access": "no", "motor_vehicle": "yes"})
		onlyKeys(t, "way", 107135272, ringvagen, "access", "motor_vehicle")

		if marked(ringvagen.tags) {
			t.Fatalf("the premise does not hold: the independent reading marks Ringvägen (%v)", ringvagen.tags)
		}

		fx.driven(t, ringvagenFrom, ringvagenTo, 107135272)
	})

	t.Run(ac14Barrier.name, func(t *testing.T) {
		fx.casePremise(t, ac14Barrier, false)
		fx.driven(t, ac14Barrier.from(), ac14Barrier.to(), ac14Barrier.caseWay())
	})
}

// TestAC15PublicAndAllowedAreDriven is #248 AC15 (`FR-125`, sixth criterion;
// `RD-063`).
func TestAC15PublicAndAllowedAreDriven(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac15Cases {
		t.Run(tc.name, func(t *testing.T) {
			fx.casePremise(t, tc, false)
			fx.driven(t, tc.from(), tc.to(), tc.caseWay())
		})
	}
}

// TestAC16AccessNoWithNoMoreSpecificKeyStaysExcluded is #248 AC16 (`FR-125`,
// seventh criterion; `RD-063`).
func TestAC16AccessNoWithNoMoreSpecificKeyStaysExcluded(t *testing.T) {
	fx := setUp(t)
	fx.avoided(t, ac16Case)
}

// TestAC17APermissionOffTheCarChainLiftsNoMarking is #248 AC17 (`FR-125`,
// eighth criterion; `RD-063`): bicycle, foot, psv and motorcycle permissions
// beside a marking on the car chain, on ways and on a gate. The psv case is a
// bus gate's tagging.
func TestAC17APermissionOffTheCarChainLiftsNoMarking(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac17Cases {
		t.Run(tc.name, func(t *testing.T) { fx.avoided(t, tc) })
	}
}

// TestAC18AWayMarkedInOneDirectionIsNotDrivenInTheOther is #248 AC18
// (`FR-125`, ninth criterion; `RD-064`).
func TestAC18AWayMarkedInOneDirectionIsNotDrivenInTheOther(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac18Cases {
		t.Run(tc.name, func(t *testing.T) { fx.avoided(t, tc) })
	}
}

// TestAC19ANodeSoMarkedWithNoBarrierKeyIsNotPassed is #248 AC19 (`FR-125`,
// tenth criterion; `RD-064`).
func TestAC19ANodeSoMarkedWithNoBarrierKeyIsNotPassed(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac19Cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := fx.opl.nodes[tc.middle()].tags["barrier"]; ok {
				t.Fatalf("the premise does not hold: node %d carries a barrier key", tc.middle())
			}

			fx.avoided(t, tc)
		})
	}
}

// TestAC20ADirectionalMarkingStandsAgainstAPlainMoreSpecificPermission is #248
// AC20 (`FR-125`, eleventh criterion; `RD-065`).
func TestAC20ADirectionalMarkingStandsAgainstAPlainMoreSpecificPermission(t *testing.T) {
	fx := setUp(t)

	for _, tc := range ac20Cases {
		t.Run(tc.name, func(t *testing.T) { fx.avoided(t, tc) })
	}
}

// TestAC21AConditionalValueAloneIsDriven is #248 AC21 (`FR-125`, twelfth
// criterion; `RD-064`), on #255's AC8 case: Mornington Road, carrying only
// motor_vehicle:conditional=no @ (Mo-Fr 08:00-18:00), between Anglesea Place
// and the rest of Mornington Road.
func TestAC21AConditionalValueAloneIsDriven(t *testing.T) {
	fx := setUp(t)

	conditional := premise(t, fx.opl.ways, "way", 4313847, map[string]string{"motor_vehicle:conditional": "no @ (Mo-Fr 08:00-18:00)"})
	onlyKeys(t, "way", 4313847, conditional)
	unmarkedEnd(t, fx.opl, 4315572)
	unmarkedEnd(t, fx.opl, 462835349)

	fx.driven(t,
		planner.Point{Latitude: 51.4684353, Longitude: -2.6163190},
		planner.Point{Latitude: 51.4686804, Longitude: -2.6146257},
		4313847)
}

// TestAC22AConditionalPermissionLiftsNoMarking is #248 AC22 (`FR-125`, first
// criterion, as `RD-064` ignores a conditional form).
func TestAC22AConditionalPermissionLiftsNoMarking(t *testing.T) {
	fx := setUp(t)
	fx.avoided(t, ac22Case)
}

// --- the criteria: the run --------------------------------------------------

// The run cases' places, as the generator wrote them.
const (
	runCase    = 29 // AC4
	farCase    = 30 // AC6
	beyondCase = 31 // AC12, with a way round the gate
	walledCase = 32 // AC12, with none
)

// runOf is a leg's run at its start, or at its end: the edges from that end
// along ways the reading marks, and the edge after them.
func (fx *fixture) runOf(leg planner.Leg, atEnd bool) (run []int, after int) {
	order := make([]int, len(leg.Edges))
	for i := range order {
		order[i] = i
		if atEnd {
			order[i] = len(leg.Edges) - 1 - i
		}
	}

	for _, i := range order {
		if !marked(fx.opl.ways[leg.Edges[i].WayID].tags) {
			return run, i
		}

		run = append(run, i)
	}

	return run, -1
}

// distance is the geodesic distance between two points, by PostGIS.
func (fx *fixture) distance(t *testing.T, a, b planner.Point) float64 {
	t.Helper()

	var m float64
	if err := fx.pool.QueryRow(t.Context(),
		`SELECT ST_Distance(ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, ST_SetSRID(ST_MakePoint($3, $4), 4326)::geography)`,
		a.Longitude, a.Latitude, b.Longitude, b.Latitude).Scan(&m); err != nil {
		t.Fatal(err)
	}

	return m
}

// atLocation fails the test unless the leg starts — or ends — at the
// location, its travel there along marked ways is one run along the ways
// named that ends at the first unmarked way, nothing past that run is marked,
// and the check finds nothing past it either.
func (fx *fixture) atLocation(t *testing.T, leg planner.Leg, loc planner.Point, atEnd bool, runWays []int64) {
	t.Helper()

	end := leg.Shape[0]
	if atEnd {
		end = leg.Shape[len(leg.Shape)-1]
	}

	// The location lies on its way, so the engine's end of the leg is at it;
	// how far an end may lie from a location is #250's to bound.
	if d := fx.distance(t, end, loc); d > 1 {
		t.Errorf("the leg's end lies %.2f m from the location, want it at the location", d)
	}

	run, after := fx.runOf(leg, atEnd)
	if len(run) == 0 || after < 0 {
		t.Fatalf("the leg's travel at the location along marked ways is %v, then edge %d; want a run ending at an unmarked way", run, after)
	}

	for _, i := range run {
		if !slices.Contains(runWays, leg.Edges[i].WayID) {
			t.Errorf("the run at the location runs along way %d, want only %v", leg.Edges[i].WayID, runWays)
		}
	}

	var beyond []planner.Edge

	for i, e := range leg.Edges {
		if !slices.Contains(run, i) {
			beyond = append(beyond, e)
		}
	}

	if found := fx.markedOn(beyond); len(found) > 0 {
		t.Errorf("beyond the run the leg crosses what the extract marks: %v", found)
	}

	crossings, err := fx.store.Crossings(t.Context(), leg.Edges)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range crossings {
		if !slices.Contains(run, c.Edge) {
			t.Errorf("the check finds %v beyond the run", c)
		}
	}
}

// TestAC4EveryLocationTheUserEnteredIsReachedAlongTheRun is #248 AC4
// (`FR-126`, first criterion): a home on a private road, and a customers-only
// car park whose two ways are marked customers, each reached by a car only
// along marked ways, as the origin, the destination, and an intermediate
// destination. A stopping position the user chose is a location the user
// entered too (`RD-061`); the request has no stopping position yet (#78,
// #103, #105), so the car park as an intermediate destination is the case a
// stop the user chose there would be: both legs at it, held to the same run.
func TestAC4EveryLocationTheUserEnteredIsReachedAlongTheRun(t *testing.T) {
	fx := setUp(t)

	lat := synLat(runCase)
	home := planner.Point{Latitude: lat + 0.0015, Longitude: 11.703}
	park := planner.Point{Latitude: lat + 0.001, Longitude: 11.7066}
	west := planner.Point{Latitude: lat, Longitude: 11.7005}
	east := planner.Point{Latitude: lat, Longitude: 11.7085}

	homeWay := synthetic248(t, fx.opl.ways, "way", synWay(runCase, 4), map[string]string{"access": "private"})
	park1 := synthetic248(t, fx.opl.ways, "way", synWay(runCase, 5), map[string]string{"access": "customers"})
	park2 := synthetic248(t, fx.opl.ways, "way", synWay(runCase, 6), map[string]string{"access": "customers"})

	// A car reaches each only along marked ways: the home's road meets the
	// public road at its one end, the car park's at its first way's.
	if homeWay.nodes[0] != synNode(runCase, 2) || park1.nodes[0] != synNode(runCase, 3) || park2.nodes[0] != park1.nodes[1] {
		t.Fatalf("the premise does not hold: the marked ways run %v, %v, %v", homeWay.nodes, park1.nodes, park2.nodes)
	}

	for k := 1; k <= 3; k++ {
		fx.plainWay(t, synWay(runCase, k), synNode(runCase, k), synNode(runCase, k+1))
	}

	homeRun := []int64{synWay(runCase, 4)}
	parkRun := []int64{synWay(runCase, 5), synWay(runCase, 6)}

	type at struct {
		leg   int
		atEnd bool
		loc   planner.Point
		ways  []int64
	}

	for _, tc := range []struct {
		name string
		req  planner.Request
		at   []at
	}{
		{"the origin, a home on a private road", planner.Request{Origin: home, Destination: east}, []at{{0, false, home, homeRun}}},
		{"the destination, a home on a private road", planner.Request{Origin: west, Destination: home}, []at{{0, true, home, homeRun}}},
		{"an intermediate destination, a home on a private road", planner.Request{Origin: west, Intermediates: []planner.Point{home}, Destination: east},
			[]at{{0, true, home, homeRun}, {1, false, home, homeRun}}},
		{"the origin, a customers-only car park", planner.Request{Origin: park, Destination: west}, []at{{0, false, park, parkRun}}},
		{"the destination, a customers-only car park", planner.Request{Origin: west, Destination: park}, []at{{0, true, park, parkRun}}},
		{"a stop in a customers-only car park, as an intermediate destination", planner.Request{Origin: west, Intermediates: []planner.Point{park}, Destination: east},
			[]at{{0, true, park, parkRun}, {1, false, park, parkRun}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := fx.avoiding(t)

			journey, err := p.Plan(t.Context(), tc.req)
			if err != nil {
				t.Fatalf("Plan refused the journey: %v", err)
			}

			for _, a := range tc.at {
				fx.atLocation(t, journey.Legs[a.leg], a.loc, a.atEnd, a.ways)
				t.Logf("leg %d runs along %v", a.leg, wayIDs(journey.Legs[a.leg].Edges))
			}
		})
	}
}

// TestAC6TheRunCarriesNoMoreMarkedTravelThanTheLeast is #248 AC6 (`FR-126`,
// third criterion): a home on private way A, which meets the north road 89 m
// from it; A continues as private way B through an estate to the south road,
// on which the destination lies just past B's end, so the quickest leg leaves
// by B. The leg produced leaves by A to the north road.
func TestAC6TheRunCarriesNoMoreMarkedTravelThanTheLeast(t *testing.T) {
	fx := setUp(t)

	lat := synLat(farCase)
	home := planner.Point{Latitude: lat + 0.0032, Longitude: 11.703}
	dest := planner.Point{Latitude: lat, Longitude: 11.7035}
	wayA, wayB := synWay(farCase, 3), synWay(farCase, 4)
	x1, x2 := synNode(farCase, 2), synNode(farCase, 6)

	a := synthetic248(t, fx.opl.ways, "way", wayA, map[string]string{"access": "private"})
	b := synthetic248(t, fx.opl.ways, "way", wayB, map[string]string{"access": "private"})

	if a.nodes[0] != x1 || a.nodes[1] != b.nodes[0] || b.nodes[1] != x2 {
		t.Fatalf("the premise does not hold: A runs %v and B %v, want A from the north road to B, and B to the south road", a.nodes, b.nodes)
	}

	fx.plainWay(t, synWay(farCase, 6), x2, synNode(farCase, 7))

	// The quickest leg leaves by the far side: the engine's own route does.
	route, err := fx.routing.Route(t.Context(), home, dest, nil)
	edges := route.Edges
	if err != nil || !slices.Contains(wayIDs(edges), wayB) {
		t.Fatalf("the premise does not hold: the engine's own route from the home, nothing avoided, runs along %v (%v), not by B", wayIDs(edges), err)
	}

	t.Logf("the engine's own route, nothing avoided, runs along %v", wayIDs(edges))

	near := fx.opl.nodes[x1]
	least := fx.distance(t, home, planner.Point{Latitude: near.lat, Longitude: near.lon})

	for _, tc := range []struct {
		name  string
		req   planner.Request
		atEnd bool
		loc   planner.Point
	}{
		{"the leg leaving the home", planner.Request{Origin: home, Destination: dest}, false, home},
		{"the leg reaching the home", planner.Request{Origin: dest, Destination: home}, true, home},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, routing := fx.avoiding(t)

			journey, err := p.Plan(t.Context(), tc.req)
			if err != nil {
				t.Fatalf("Plan refused the journey: %v (asked to avoid %v)", err, routing.avoids)
			}

			leg := journey.Legs[0]
			fx.atLocation(t, leg, tc.loc, tc.atEnd, []int64{wayA})

			run, _ := fx.runOf(leg, tc.atEnd)

			ordered := make([]planner.Edge, len(run))
			for i, e := range run {
				ordered[i] = leg.Edges[e]
				if tc.atEnd {
					ordered[i].Shape = slices.Clone(ordered[i].Shape)
					slices.Reverse(ordered[i].Shape)
				}
			}

			measure, err := fx.store.Run(t.Context(), ordered)
			if err != nil {
				t.Fatalf("the run could not be measured: %v", err)
			}

			if measure.Marked > measure.Least {
				t.Errorf("the run carries %.3f m of marked way, more than the least, %.3f m", measure.Marked, measure.Least)
			}

			if math.Abs(measure.Least-least) > 1 {
				t.Errorf("the least run measures %.3f m, want the %.3f m from the home to the north road", measure.Least, least)
			}

			t.Logf("the leg runs along %v; its run carries %.3f m against a least of %.3f m; asked to avoid %v", wayIDs(leg.Edges), measure.Marked, measure.Least, routing.avoids)
		})
	}
}

// TestAC12BeyondTheRunALegIsHeldToTheRuleInTransit is #248 AC12 (`FR-125`,
// fourth criterion): from a home on a private road, the quickest connection to
// the destination passes a lift_gate marked residents beyond the run. With a
// way round the gate the leg is produced on it, its run at the home admitted
// and nothing beyond it marked; with none, no leg is produced but, between the
// home and the destination, both locations the user entered, a warned leg,
// as `RD-067` amends the criterion and #271 AC1 reads it.
func TestAC12BeyondTheRunALegIsHeldToTheRuleInTransit(t *testing.T) {
	fx := setUp(t)

	for _, c := range []int{beyondCase, walledCase} {
		lat := synLat(c)
		home := planner.Point{Latitude: lat + 0.003, Longitude: 11.703}
		dest := planner.Point{Latitude: lat + 0.002, Longitude: 11.710}

		synthetic248(t, fx.opl.ways, "way", synWay(c, 1), map[string]string{"access": "private"})
		synthetic248(t, fx.opl.nodes, "node", synNode(c, 5), map[string]string{"barrier": "lift_gate", "access": "residents"})

		if gate := fx.opl.ways[synWay(c, 4)]; !slices.Contains(gate.nodes, synNode(c, 5)) || carries(gate.tags) {
			t.Fatalf("the premise does not hold: way %d does not carry the lift_gate, or is itself marked", synWay(c, 4))
		}

		for _, k := range []int{2, 3, 5} {
			fx.plainWay(t, synWay(c, k), fx.opl.ways[synWay(c, k)].nodes[0], fx.opl.ways[synWay(c, k)].nodes[1])
		}

		_, bypass := fx.opl.ways[synWay(c, 6)]
		if bypass != (c == beyondCase) {
			t.Fatalf("the premise does not hold: case %d has a way round the gate: %v", c, bypass)
		}

		if bypass {
			fx.shorter(t, []int64{synWay(c, 4)}, []int64{synWay(c, 6), synWay(c, 7), synWay(c, 8)})
		}

		if route, err := fx.routing.Route(t.Context(), home, dest, nil); err == nil {
			t.Logf("case %d: the engine's own route, nothing avoided, runs along %v", c, wayIDs(route.Edges))
		}
	}

	t.Run("with a way round the gate", func(t *testing.T) {
		lat := synLat(beyondCase)
		home := planner.Point{Latitude: lat + 0.003, Longitude: 11.703}
		dest := planner.Point{Latitude: lat + 0.002, Longitude: 11.710}

		for _, req := range []planner.Request{{Origin: home, Destination: dest}, {Origin: dest, Destination: home}} {
			p, routing := fx.avoiding(t)

			journey, err := p.Plan(t.Context(), req)
			if err != nil {
				t.Fatalf("Plan refused the journey: %v (asked to avoid %v)", err, routing.avoids)
			}

			leg := journey.Legs[0]
			fx.atLocation(t, leg, home, req.Destination == home, []int64{synWay(beyondCase, 1)})

			if slices.Contains(wayIDs(leg.Edges), synWay(beyondCase, 4)) {
				t.Errorf("the leg runs along the gate's way, %v", wayIDs(leg.Edges))
			}

			t.Logf("the leg runs along %v; asked to avoid %v", wayIDs(leg.Edges), routing.avoids)
		}
	})

	t.Run("with nothing round the gate", func(t *testing.T) {
		lat := synLat(walledCase)
		home := planner.Point{Latitude: lat + 0.003, Longitude: 11.703}
		dest := planner.Point{Latitude: lat + 0.002, Longitude: 11.710}

		p, routing := fx.avoiding(t)

		journey, err := p.Plan(t.Context(), planner.Request{Origin: home, Destination: dest})
		if err != nil {
			t.Fatalf("Plan refused the journey: %v (asked to avoid %v)", err, routing.avoids)
		}

		leg := journey.Legs[0]
		fx.namesEveryMarking(t, leg)

		if !slices.ContainsFunc(leg.Marked, func(m planner.Marked) bool { return m.Kind == "barrier" && m.OSMID == synNode(walledCase, 5) }) {
			t.Errorf("the warned leg names %+v, want the lift_gate", leg.Marked)
		}

		t.Logf("warned: the leg runs along %v; asked to avoid %v", wayIDs(leg.Edges), routing.avoids)
	})
}
