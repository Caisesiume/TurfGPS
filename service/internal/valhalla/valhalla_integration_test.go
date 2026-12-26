//go:build valhalla

package valhalla

// `FR-006` against a real Valhalla, built from the OpenStreetMap extract in
// testdata/ — the Owner's decision on #6 (`#issuecomment-6334699894`): a wrong
// assumption about the engine surfaces here rather than on the server.
//
// IT IS BUILT ONLY UNDER THE `valhalla` TAG, AND THAT IS NOT A SKIP. The default
// suite does not compile this file, so it cannot print `ok` having measured
// nothing; CI's `valhalla` job builds the tiles, starts the engine, builds this
// file on purpose and fails if it fails. Built under the tag with no engine
// named, it fails rather than skips.
//
// THE STREET. Kungsgatan, inside Göteborg's old moat, is a pedestrian street
// (`highway=pedestrian`, OSM ways 222674401, 304998012 and 304998017 in the
// extract) for some 600 m between two streets a car may use. A car driving
// from one end to the other must go round; on foot it is the straight line.
// The test proves its own premise first — a walking route between the same
// two ends runs along the street — so that a car route that keeps off it is
// evidence about the costing and not about an extract the street has left.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testValhallaEnv names the engine under test. It is a test's input and never
// the service's configuration.
const testValhallaEnv = "TURFGPS_TEST_VALHALLA_URL"

// The two ends of the pedestrian section, each on the street a car may use
// beyond it: the residential part of Kungsgatan to the west, Östra Larmgatan
// to the east.
var (
	westEnd = planner.Point{Latitude: 57.70360, Longitude: 11.96110}
	eastEnd = planner.Point{Latitude: 57.70520, Longitude: 11.97140}
)

// alongTheStreet are nodes of way 304998012, the middle block of the
// pedestrian section, each away from any crossing street — so a route passing
// near one is travelling along the pedestrian street, not across it.
var alongTheStreet = []planner.Point{
	{Latitude: 57.7041922, Longitude: 11.9648422},
	{Latitude: 57.7042743, Longitude: 11.9653725},
	{Latitude: 57.7044401, Longitude: 11.9664338},
	{Latitude: 57.7045711, Longitude: 11.9672787},
}

const (
	// onTheStreet is how near a route along the street passes each point. The
	// walking route passes through them; this allows for the engine placing
	// its shape a little off the mapped line.
	onTheStreet = 5.0

	// offTheStreet is how far a car route must keep from every point. The car
	// route Valhalla 3.9.1 finds on this extract keeps 137 m or more from
	// them, and one travelling along the pedestrian street passes within
	// onTheStreet of them all, so the margin is wide on both sides.
	offTheStreet = 25.0
)

func engineUnderTest(t *testing.T) string {
	t.Helper()

	base := os.Getenv(testValhallaEnv)
	if base == "" {
		t.Fatalf("%s is not set: this file is built only under the valhalla tag, for an engine built from testdata/, and it fails rather than skips without one", testValhallaEnv)
	}

	return base
}

// metresFrom returns the least distance in metres from p to the polyline
// shape, on a local flat projection — exact enough over a few kilometres.
func metresFrom(p planner.Point, shape []planner.Point) float64 {
	const metresPerDegreeLat = 111_320.0

	kx := metresPerDegreeLat * math.Cos(p.Latitude*math.Pi/180)
	xy := func(q planner.Point) (float64, float64) {
		return (q.Longitude - p.Longitude) * kx, (q.Latitude - p.Latitude) * metresPerDegreeLat
	}

	best := math.Inf(1)

	for i := range shape {
		ax, ay := xy(shape[i])
		bx, by := ax, ay

		if i+1 < len(shape) {
			bx, by = xy(shape[i+1])
		}

		dx, dy := bx-ax, by-ay
		tt := 0.0

		if l := dx*dx + dy*dy; l > 0 {
			tt = math.Max(0, math.Min(1, -(ax*dx+ay*dy)/l))
		}

		best = math.Min(best, math.Hypot(ax+tt*dx, ay+tt*dy))
	}

	return best
}

// walkingShape asks the engine directly for the walking route between the
// two ends. It is this test's instrument, not the adapter's.
func walkingShape(t *testing.T, base string) []planner.Point {
	t.Helper()

	body, err := json.Marshal(map[string]any{
		"locations": []location{{Lat: westEnd.Latitude, Lon: westEnd.Longitude}, {Lat: eastEnd.Latitude, Lon: eastEnd.Longitude}},
		"costing":   "pedestrian",
	})
	if err != nil {
		t.Fatal(err)
	}

	routeURL, err := url.JoinPath(base, "route")
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, routeURL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("asking the engine for the walking route: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the walking route answered %d: %s", resp.StatusCode, raw)
	}

	var r routeResponse
	if err := json.Unmarshal(raw, &r); err != nil || r.Trip == nil || len(r.Trip.Legs) != 1 || r.Trip.Legs[0].Shape == nil {
		t.Fatalf("the walking route is not one leg with a shape: %v: %s", err, raw)
	}

	shape, err := decodeShape(*r.Trip.Legs[0].Shape)
	if err != nil {
		t.Fatalf("the walking route's shape: %v", err)
	}

	return shape
}

func TestPedestrianPathOnPinnedTiles(t *testing.T) {
	c, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), requiredEnv(t, testDatabaseEnv))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store, err := accessstore.New(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	load, err := store.CurrentLoad(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	digest, err := c.TileIdentity(requiredEnv(t, testTileRecordEnv)).ExtractSHA256(t.Context())
	if err != nil || digest != load.SHA256 {
		t.Fatalf("tile publication %q %+v %v", digest, load, err)
	}
	trip, err := planner.TraceWalk(t.Context(), c, store, load, westEnd, eastEnd)
	if err != nil {
		t.Fatal(err)
	}
	index := 0
	for i, ends := range [][2]planner.Point{{westEnd, eastEnd}, {eastEnd, westEnd}} {
		path := [2]planner.PedestrianPath{trip.Outbound, trip.Return}[i]
		if path.RequestedFrom != ends[0] || path.RequestedTo != ends[1] {
			t.Fatal("wrong walking request")
		}
		shape := joined(path.Edges)
		found := false
		for _, e := range path.Edges {
			if index >= len(trip.Ways) || trip.Ways[index].WayID != e.WayID {
				t.Fatal("lost pedestrian visit")
			}
			if e.WayID == 304998012 {
				if got := trip.Ways[index]; !got.Checked || got.PedestriansBarred || got.AccessRestricted {
					t.Fatalf("Kungsgatan %+v", got)
				}
				found = true
			}
			index++
		}
		if !found || len(shape) < 2 || metresFrom(ends[0], shape[:1]) >= metresFrom(ends[1], shape[:1]) {
			t.Fatalf("missing directed pedestrian street for %v", ends)
		}
		for _, p := range alongTheStreet {
			if metresFrom(p, shape) > onTheStreet {
				t.Fatalf("walk misses Kungsgatan at %v", p)
			}
		}
	}
	if index != len(trip.Ways) {
		t.Fatal("extra pedestrian visit")
	}
}

// TestACarLegIsNeverRoutedAlongAPedestrianStreet is `FR-006` AC2: given a leg
// whose direct way is traversable only on foot, the leg this adapter offers
// as a driving leg does not travel along it.
//
// Its red run is the adapter asking for the `auto` costing with
// `ignore_access` set — the car then drives the length of Kungsgatan, every
// maneuver still reported as `drive`/`car`, and this test fails on the
// distance.
func TestACarLegIsNeverRoutedAlongAPedestrianStreet(t *testing.T) {
	base := engineUnderTest(t)

	walk := walkingShape(t, base)
	for _, p := range alongTheStreet {
		if d := metresFrom(p, walk); d > onTheStreet {
			t.Fatalf("the premise does not hold: the walking route passes %.1f m from %v, want within %.0f m — the extract no longer routes walkers along Kungsgatan, so this test would measure nothing", d, p, onTheStreet)
		}
	}

	c, err := New(base, 30*time.Second)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	route, err := c.Route(t.Context(), westEnd, eastEnd, nil)
	edges := route.Edges
	if err != nil {
		t.Fatalf("Route: %v", err)
	}

	drive := joined(edges)

	for _, p := range alongTheStreet {
		if d := metresFrom(p, drive); d < offTheStreet {
			t.Errorf("the driving leg passes %.1f m from %v, on the pedestrian street, want at least %.0f m: a leg a car cannot use was offered as a driving leg", d, p, offTheStreet)
		}
	}
}

// TestEveryLegOfAJourneyIsRoutedForACar is `FR-006` AC1 through the planner:
// every leg of a journey planned through this adapter against the engine,
// intermediate destinations included, is the engine's car route — every
// request named the `auto` costing, and every maneuver of every answer
// reported `drive`/`car`, which the adapter refuses a leg without.
func TestEveryLegOfAJourneyIsRoutedForACar(t *testing.T) {
	base := engineUnderTest(t)

	c, err := New(base, 30*time.Second)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	rec := &recordingTransport{next: http.DefaultTransport}
	c.http.Transport = rec

	p, err := planner.New(c, heldCopy{}, clearAccess{}, clearAccess{}, planner.EndsWithin(endsAnywhere))
	if err != nil {
		t.Fatalf("planner.New: %v", err)
	}

	// Three legs in all: one journey of one leg, and one of two through an
	// intermediate destination (#2).
	for _, req := range []planner.Request{
		{Origin: westEnd, Destination: eastEnd},
		{Origin: eastEnd, Intermediates: []planner.Point{westEnd}, Destination: eastEnd},
	} {
		journey, err := p.Plan(t.Context(), req)
		if err != nil {
			t.Fatalf("Plan(%+v): %v", req, err)
		}

		if len(journey.Legs) != len(journey.Locations)-1 || len(journey.Legs) == 0 {
			t.Fatalf("Plan(%+v) gave %d legs for %d locations", req, len(journey.Legs), len(journey.Locations))
		}

		for i, leg := range journey.Legs {
			if len(leg.Shape) < 2 {
				t.Errorf("leg %d of %+v has %d vertices, want a route", i, req, len(leg.Shape))
			}
		}
	}

	if len(rec.answers) != 3 {
		t.Fatalf("the engine was asked %d times for three legs, want once a leg", len(rec.answers))
	}

	for i, a := range rec.answers {
		if a.costing != "auto" {
			t.Errorf("request %d named the costing %q, want auto", i, a.costing)
		}

		if len(a.modes) == 0 {
			t.Errorf("answer %d carried no maneuvers", i)
		}

		for j, m := range a.modes {
			if m != [2]string{"drive", "car"} {
				t.Errorf("answer %d maneuver %d was travelled as %v, want drive/car", i, j, m)
			}
		}
	}
}

// Viktoriagatan's block between Parkgatan and Nya Allén is OSM way 32709123 in
// the extract; the two points are on the blocks of Viktoriagatan either side
// of it (ways 491969022 and 1216125508), so the car leg between them runs
// along it.
var (
	southOfViktoriagatan = planner.Point{Latitude: 57.6995038, Longitude: 11.9647739}
	northOfViktoriagatan = planner.Point{Latitude: 57.7002529, Longitude: 11.9643691}
)

const viktoriagatan = 32709123

// TestEveryCarLegNamesTheWaysItRunsAlong is #255's step 2 against the engine:
// the adapter's leg is the ways the engine walked, joined end to start, and a
// leg whose road is known names that road's way. Without the trace no way is
// named and the check could read nothing; with a trace that dropped part of
// the leg the ends would not join, which the planner refuses.
func TestEveryCarLegNamesTheWaysItRunsAlong(t *testing.T) {
	base := engineUnderTest(t)

	c, err := New(base, 30*time.Second)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	for _, leg := range [][2]planner.Point{{westEnd, eastEnd}, {southOfViktoriagatan, northOfViktoriagatan}} {
		route, err := c.Route(t.Context(), leg[0], leg[1], nil)
		edges := route.Edges
		if err != nil {
			t.Fatalf("Route(%v, %v): %v", leg[0], leg[1], err)
		}

		if len(edges) == 0 {
			t.Fatalf("Route(%v, %v) named no way", leg[0], leg[1])
		}

		for i, e := range edges {
			if e.WayID <= 0 || len(e.Shape) < 2 {
				t.Errorf("edge %d is %+v, want a way id and a stretch", i, e)
			}

			if i > 0 && edges[i-1].Shape[len(edges[i-1].Shape)-1] != e.Shape[0] {
				t.Errorf("edge %d does not start where edge %d ends", i, i-1)
			}
		}

		// The engine's estimate of the leg's time (#7) arrives with its ways:
		// a leg of some length takes some time to drive.
		if route.Duration <= 0 {
			t.Errorf("Route(%v, %v) is estimated to take %v, want the engine's estimate of a leg it drives", leg[0], leg[1], route.Duration)
		}
	}

	route, err := c.Route(t.Context(), southOfViktoriagatan, northOfViktoriagatan, nil)
	edges := route.Edges
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(edges, func(e planner.Edge) bool { return e.WayID == viktoriagatan }) {
		ids := make([]int64, len(edges))
		for i, e := range edges {
			ids[i] = e.WayID
		}

		t.Errorf("the leg along Viktoriagatan names the ways %v, want %d among them", ids, viktoriagatan)
	}
}

// recordingTransport records, for each route request, the costing it named
// and the travel modes its answer reported. A trace request passes through
// unrecorded; the trace's own test is TestEveryCarLegNamesTheWaysItRunsAlong.
type recordingTransport struct {
	next    http.RoundTripper
	answers []recordedAnswer
}

type recordedAnswer struct {
	costing string
	modes   [][2]string
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/trace_attributes") {
		return r.next.RoundTrip(req)
	}

	reqBody, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}

	req.Body = io.NopCloser(bytes.NewReader(reqBody))

	var asked routeRequest
	_ = json.Unmarshal(reqBody, &asked)

	resp, err := r.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	respBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if err != nil {
		return nil, err
	}

	resp.Body = io.NopCloser(bytes.NewReader(respBody))

	rec := recordedAnswer{costing: asked.Costing}

	var answered routeResponse
	if json.Unmarshal(respBody, &answered) == nil && answered.Trip != nil {
		for _, leg := range answered.Trip.Legs {
			for _, m := range leg.Maneuvers {
				rec.modes = append(rec.modes, [2]string{m.TravelMode, m.TravelType})
			}
		}
	}

	r.answers = append(r.answers, rec)

	return resp, nil
}

// northOfTheExtract is 32 km north of every road in the extract. Valhalla 3.9.1
// places a leg's end there on the extract's nearest road, within its own
// search cutoff: #246's critic measured the first vertex of a leg from here
// 32,053 m away (`#issuecomment-6335653959`, N1).
var northOfTheExtract = planner.Point{Latitude: 58.0, Longitude: 11.967}

// testEndTolerance is this test's end tolerance, in metres, and no
// deployment's (#250: the deployment sets its own, with its origin). It is
// wide enough for the engine's placement of a location on the street a car
// may use, and narrow beside 32 km.
const testEndTolerance = 100.0

// TestALegWhoseEndDriftsBeyondTheToleranceIsRefused is #250's criterion
// against the engine built from the committed extract: a leg from, or to, a
// location the engine places 32 km away is refused with
// planner.ErrEndBeyondTolerance and never served, while the leg between two
// locations on the extract's streets, under the same tolerance, is.
func TestALegWhoseEndDriftsBeyondTheToleranceIsRefused(t *testing.T) {
	base := engineUnderTest(t)

	c, err := New(base, 30*time.Second)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	p, err := planner.New(c, heldCopy{}, clearAccess{}, clearAccess{}, planner.EndsWithin(testEndTolerance))
	if err != nil {
		t.Fatalf("planner.New: %v", err)
	}

	served, err := p.Plan(t.Context(), planner.Request{Origin: westEnd, Destination: eastEnd})
	if err != nil {
		t.Fatalf("the premise does not hold: the leg between two locations on the extract's streets was refused under %v m: %v", testEndTolerance, err)
	}

	shape := served.Legs[0].Shape
	t.Logf("the served leg's first vertex lies %.1f m from its origin and its last %.1f m from its destination",
		metresFrom(westEnd, shape[:1]), metresFrom(eastEnd, shape[len(shape)-1:]))

	for _, req := range []planner.Request{
		{Origin: northOfTheExtract, Destination: eastEnd},
		{Origin: westEnd, Destination: northOfTheExtract},
	} {
		journey, err := p.Plan(t.Context(), req)
		if journey.Legs != nil || !errors.Is(err, planner.ErrEndBeyondTolerance) {
			if journey.Legs != nil {
				shape := journey.Legs[0].Shape
				t.Errorf("Plan(%+v) served a leg whose ends lie %.0f m and %.0f m from its locations under a tolerance of %v m; want it refused with planner.ErrEndBeyondTolerance",
					req, metresFrom(req.Origin, shape[:1]), metresFrom(req.Destination, shape[len(shape)-1:]), testEndTolerance)

				continue
			}

			t.Errorf("Plan(%+v) gave %v; want the leg refused with planner.ErrEndBeyondTolerance", req, err)

			continue
		}

		t.Logf("Plan(%+v) refused: %v", req, err)
	}
}

// #68. Two drives from Kungsgatan in the committed extract take different
// roads after their shared first way. Case 15 of #248 is an isolated road
// with no branch, so even probing each edge must yield just one path.
func TestGeneralRoutesOnTheExtract(t *testing.T) {
	client, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planner.New(client, heldCopy{}, clearAccess{}, clearAccess{}, planner.EndsWithin(testEndTolerance))
	if err != nil {
		t.Fatal(err)
	}

	// At the old destination, 3.9.1 walks a different final stretch.
	// Keep that mismatch as a refusal and end the positive case on
	// the common approach, before the paths diverge.
	req := planner.Request{Origin: westEnd, Destination: planner.Point{Latitude: 57.709, Longitude: 11.974}}
	if got, err := p.GeneralRoutes(t.Context(), req); !errors.Is(err, ErrWaysUnnamed) || len(got) != 0 {
		t.Fatalf("mismatched final stretch gave %d routes, want none and ErrWaysUnnamed, err %v", len(got), err)
	}
	req.Destination = planner.Point{Latitude: 57.708586, Longitude: 11.974352}
	routes, err := p.GeneralRoutes(t.Context(), req)
	if err != nil || len(routes) < 2 {
		t.Fatalf("got %d routes from Kungsgatan, want more than one, err %v", len(routes), err)
	}
	branches := map[int64]bool{}
	for _, r := range routes {
		leg := r.Legs[0]
		if len(leg.Edges) < 2 || leg.Duration <= 0 {
			t.Fatalf("missing trace or duration: %+v", leg)
		}
		branches[leg.Edges[1].WayID] = true
		t.Logf("via way %d in %v", leg.Edges[1].WayID, leg.Duration)
	}
	if len(branches) != len(routes) || !branches[4273081] || !branches[4273088] {
		t.Fatalf("got %d routes via %v, want distinct drives via 4273081 and 4273088", len(routes), branches)
	}

	// Valhalla 3.9.1 gives just the primary here even with alternates
	// requested. The planner must find a second drive around Kungsgatan.
	around, err := p.GeneralRoutes(t.Context(), planner.Request{Origin: westEnd, Destination: eastEnd})
	if err != nil || len(around) < 2 {
		t.Fatalf("around Kungsgatan: got %d routes, want more than one, err %v", len(around), err)
	}
	uses := func(r planner.Journey, way int64) bool {
		return slices.ContainsFunc(r.Legs[0].Edges, func(e planner.Edge) bool { return e.WayID == way })
	}
	if uses(around[0], 4275940) == uses(around[1], 4275940) {
		t.Fatal("expected exactly one drive via Kungshöjdsgatan (4275940)")
	}

	single := planner.Request{
		Origin:      planner.Point{Latitude: 57.14, Longitude: 11.701},
		Destination: planner.Point{Latitude: 57.14, Longitude: 11.708},
	}
	if got, err := p.GeneralRoutes(t.Context(), single); err != nil || len(got) != 1 {
		t.Fatalf("isolated road: got %d routes, want one, err %v", len(got), err)
	}
}

// The first edge of the #271 snap fixture's block A is only 4 m long.
// The ordinary exclusion reaches the junction and closes both roads.
// The discovery exclusion can leave the public way open.
func TestDiscoveryIsolatesShortBranch(t *testing.T) {
	c, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	point := []planner.Point{{Latitude: 57.048982, Longitude: 11.721}}
	from := planner.Point{Latitude: 57.049, Longitude: 11.719}
	to := planner.Point{Latitude: 57.047, Longitude: 11.719}
	const public, branch = 9000000000000027162, 9000000000000027163
	probe := c.Discovery()
	ex, ok := probe.(planner.Exclusions)
	if !ok {
		t.Fatal("discovery cannot report exclusions")
	}
	ids, err := ex.Excluded(t.Context(), point)
	if err != nil || len(ids) != 1 || !slices.Contains(ids[0], branch) || slices.Contains(ids[0], public) {
		t.Fatalf("discovery excluded %v, want the short branch alone, err %v", ids, err)
	}
	r, err := probe.Route(t.Context(), from, to, point)
	if err != nil || !slices.ContainsFunc(r.Edges, func(e planner.Edge) bool { return e.WayID == public }) || slices.ContainsFunc(r.Edges, func(e planner.Edge) bool { return e.WayID == branch }) {
		t.Fatalf("discovery did not recover the public road: %v, %v", r.Edges, err)
	}
	ids, err = c.Excluded(t.Context(), point)
	if err != nil || len(ids) != 1 || !slices.Contains(ids[0], public) || !slices.Contains(ids[0], branch) {
		t.Fatalf("ordinary exclusion changed: %v, %v", ids, err)
	}
	if _, err := c.Route(t.Context(), from, to, point); !errors.Is(err, planner.ErrNoRoute) {
		t.Fatalf("ordinary avoidance: %v, want no path", err)
	}
}
