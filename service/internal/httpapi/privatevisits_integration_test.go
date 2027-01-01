package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// One unavoidable marked way between two public ways. The parking
// position is a shape vertex inside the marked edge, not a junction.
type visitRoad struct {
	gatedRouting
	clearAccess
	zoneCopy
	stale       *bool
	barrierWay  *int64
	unmarked    bool
	withFacts   bool
	mixed       bool
	grouped     bool
	walkReserve bool
	screened    int32
	unreviewed  bool
	bound       planner.ReserveBound
	moved       *int32
}

var visitAt = planner.Point{Latitude: 57, Longitude: 11.002}

var clearVisitAt = planner.Point{Latitude: 57, Longitude: 11.006}

func (visitRoad) Route(ctx context.Context, from, to planner.Point, avoid []planner.Point) (planner.Route, error) {
	if len(avoid) > 0 {
		return gatedRouting{}.Route(ctx, from, to, avoid)
	}
	if to.Longitude == 11.008 {
		return planner.Route{Duration: time.Minute, Edges: []planner.Edge{{WayID: 10, Shape: []planner.Point{from, clearVisitAt, to}}}}, nil
	}
	a, b := planner.Point{Latitude: 57, Longitude: 11.001}, planner.Point{Latitude: 57, Longitude: 11.003}
	return planner.Route{Duration: time.Minute, Edges: []planner.Edge{
		{WayID: 1, Shape: []planner.Point{from, a}},
		{WayID: 9, Shape: []planner.Point{a, visitAt, b}},
		{WayID: 2, Shape: []planner.Point{b, to}},
	}}, nil
}

func (road visitRoad) Crossings(_ context.Context, edges []planner.Edge) ([]planner.Crossing, error) {
	if road.unmarked {
		return nil, nil
	}
	for i, e := range edges {
		if road.barrierWay != nil && *road.barrierWay == e.WayID {
			hits := []planner.Crossing{{Edge: i, Kind: "barrier", OSMType: "n", OSMID: 91, At: e.Shape[1]}}
			if e.WayID == 9 {
				hits = append(hits, planner.Crossing{Edge: i, Kind: "way", OSMType: "w", OSMID: 9})
			}
			return hits, nil
		}
		if e.WayID == 9 {
			return []planner.Crossing{{Edge: i, Kind: "way", OSMType: "w", OSMID: 9}}, nil
		}
	}
	return nil, nil
}

func (road visitRoad) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	zones := []corridor.Zone{{ID: 7, Name: "VisitPark", Latitude: visitAt.Latitude, Longitude: visitAt.Longitude}}
	if road.grouped {
		zones = []corridor.Zone{
			{ID: 7, Name: "NearPark", Latitude: 57.00005, Longitude: visitAt.Longitude},
			{ID: 8, Name: "MiddlePark", Latitude: 57.00010, Longitude: visitAt.Longitude},
			{ID: 9, Name: "FarPark", Latitude: 57.00015, Longitude: visitAt.Longitude},
		}
	} else if road.mixed {
		if road.walkReserve {
			zones[0].Latitude = 57.00005
		}
		zones = append(zones, corridor.Zone{ID: 8, Name: "PublicPark", Latitude: clearVisitAt.Latitude, Longitude: clearVisitAt.Longitude})
	}
	if road.withFacts {
		kind := int16(3)
		zones[0].TakeoverPoints, zones[0].TypeID = 117, &kind
		if road.mixed || road.grouped {
			zones[1].PointsPerHour = 6
		}
	}
	return zones, nil
}

func (visitRoad) ResolveDrivingStop(_ context.Context, pos planner.StoppingPosition) (*planner.DrivingStop, error) {
	return &planner.DrivingStop{At: pos.At, WayID: visitWay(pos.At)}, nil
}

func visitWay(at planner.Point) int64 {
	if at == clearVisitAt {
		return 10
	}
	return 9
}

func (visitRoad) StoppingWay(_ context.Context, _ planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	return planner.StoppingWayEvidence{Way: osmpbf.Way{ID: id, Tags: map[string]string{"highway": "service", "maxspeed": "20"}}, ServiceRestriction: planner.NoRestrictionRecorded, LevelTagsComplete: true}, nil
}

func (road visitRoad) visitCandidates(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
	checks := planner.AccessChecks{
		Labels: planner.ConfidenceLabels{Supported: "supported", Uncertain: "uncertain"},
		Identify: func(context.Context, corridor.Zone) (planner.StopFeature, *planner.Point, error) {
			at := visitAt
			return planner.StopFeature{Kind: planner.MappedParking, OSMType: "w", OSMID: 42, Restriction: planner.NoRestrictionRecorded, SiteChecked: true}, &at, nil
		},
		WalkingPosition: func(context.Context, corridor.Zone, planner.StoppingPosition) (planner.StopFeature, *planner.Point, error) {
			return planner.StopFeature{}, nil, nil
		},
		Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) { return false, nil },
		Direct: func(_ context.Context, _ corridor.Zone, pos planner.StoppingPosition) (planner.AccessValidation, error) {
			return planner.AccessValidation{
				Class: planner.AccessDirectRoad, Drivable: true, DirectWayID: 9, LevelsCompatible: true, BarrierFree: true,
				Connection: &planner.AccessConnection{From: pos, To: visitAt},
				Terrain: planner.TerrainEvidence{
					MappedTerrain: true, KnownSurface: true, KnownBarriers: true, ClearStructures: true,
					KnownLevels: true, ConnectedPath: true, CompleteProfile: true, RoutedDistance: true,
				},
			}, nil
		},
		BasePrice: func(_ context.Context, z corridor.Zone, pos planner.StoppingPosition, _ planner.StoppingRoad, _ planner.AccessClass) (planner.Stop, error) {
			price := time.Minute
			if road.withFacts && z.ID == 7 {
				price += time.Nanosecond
			}
			return planner.Stop{Zone: z.ID, At: pos.At, Time: price}, nil
		},
	}
	if road.grouped || road.mixed {
		checks = checks.WithRouteServiceStops(visitGround)
	}
	if road.grouped || road.walkReserve {
		threshold, err := planner.ParseGradientThreshold("1", "synthetic visit")
		if err != nil {
			return nil, err
		}
		checks.Walking = planner.WalkingModel{Threshold: threshold, ConfiguredMPS: 1, SegmentMPS: func(base, _ float64, _ string) float64 { return base }}
		checks = checks.WithWalkTerrain(visitTerrain)
		if road.grouped {
			return planner.CheckedPrefixRecommendations(checks, visitTimings, nil, false)(ctx, b)
		}
	}
	// The clear visit needs the retained classification from route discovery.
	if road.mixed && road.screened != 0 {
		checks = checks.WithCoordinateScreen("visit", func(s planner.GroundSite) planner.CoordinateMeasurement {
			if s.ZoneID != road.screened {
				return planner.CoordinateMeasurement{}
			}
			metres := 3.0
			if road.walkReserve { // The walking target is about 5.6 m from the stop, outside the 2 m direct tolerance.
				metres = 4
			}
			return planner.CoordinateMeasurement{Snapshot: "visit", ZoneID: s.ZoneID, Target: s.Target, Metres: metres, Source: "synthetic visit"}
		}, func(s planner.CoordinateScreen) planner.CoordinateReview {
			if road.unreviewed {
				return planner.CoordinateReview{}
			}
			return planner.CoordinateReview{Screen: s, Source: "synthetic visit"}
		})
	}
	return b.ClassifyAccess(ctx, checks)
}

func visitGround(_ context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
	id := int64(site.ZoneID) * 10
	w := osmpbf.Way{ID: id, Nodes: []int64{id, id + 1, id + 2, id}, Tags: map[string]string{"area:highway": "service"}}
	surface, _ := planner.GroundWay(site.Load, w)
	x, y := site.Stop.At.Longitude, site.Stop.At.Latitude
	g := &planner.GroundGeometry{Load: site.Load, Ways: map[int64]osmpbf.Way{id: w}, Nodes: map[int64]osmpbf.Node{
		id:     {ID: id, Longitude: x - 0.0001, Latitude: y - 0.0001},
		id + 1: {ID: id + 1, Longitude: x + 0.0001, Latitude: y - 0.0001},
		id + 2: {ID: id + 2, Longitude: x, Latitude: y + 0.0001},
	}}
	return planner.GroundEvidence{Site: site, Drivable: true, KnownSurface: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Surface: surface, Geometry: g, ConflictsClear: true, CompatibleTerrain: true, CompleteProfile: true}, nil
}

func visitHandler(t *testing.T, road visitRoad, enabled bool, ttl time.Duration) http.Handler {
	t.Helper()
	return visitHandlerWithMarkings(t, road, road, enabled, ttl)
}

func visitHandlerWithMarkings(t *testing.T, road visitRoad, markings planner.AccessMarkings, enabled bool, ttl time.Duration) http.Handler {
	t.Helper()
	const source = "synthetic visit"
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := planner.ParseStoppingRoadPolicy("30", source, string(spec))
	if err != nil {
		t.Fatal(err)
	}
	capMetres, promotion := "840", 2
	if road.grouped {
		// Only the interior marked vertex lies within walking range.
		capMetres, promotion = "32", 3
	}
	if road.walkReserve {
		capMetres = "32"
	}
	width, err := planner.ParseCorridor("16", capMetres, "4", source)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := planner.ParseDirectTolerance("2", source)
	if err != nil {
		t.Fatal(err)
	}
	ceiling, err := planner.ParseCeilingMultiplier("1", source)
	if err != nil {
		t.Fatal(err)
	}
	ranking, err := planner.NewAttributeRanking([]int16{3, 6, 8, 9, 13, 14, 15, 16, 21, 22, 23}, []float64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2}, 1, source)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planner.New(road, road, markings, road,
		planner.ZoneAgeBounds(testFeedBound, testFullBound),
		planner.EndsWithin(1), planner.AvoidUpTo(3), planner.WithPromotionCap(promotion, source),
		planner.WithCorridor(width), planner.WithDirectTolerance(direct),
		planner.WithStoppingRoadPolicy(policy), planner.WithCeilingMultiplier(ceiling))
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(nil, WithReserveBound(road.bound), WithReviewLifetime(ttl), WithPlanTimeout(time.Second), WithRecommendations(func(context.Context, planner.Request) (RecommendationSession, error) {
		return RecommendationSession{Planner: p, Evaluate: road.visitCandidates, Ranking: ranking, PrivateVisits: enabled}, nil
	}))
}

func TestPrivateVisitHTTP(t *testing.T) {
	const body = `{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.004},"additional_time_seconds":180}`
	const media = "application/vnd.turfgps.private-visits+json"
	const optIn = mapAccept + ", " + media
	// Replay this same response in the browser's live journey tests.
	want, err := os.ReadFile("../../../web/src/testdata/private-visits.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, accept      string
		enabled, unmarked bool
		status            int
		contentType       string
		mixed             bool
	}{
		{"ordinary request", mapAccept, true, false, 422, "", false},
		{"release held", optIn, false, false, 422, "", false},
		{"verified visit", optIn, true, false, 200, media, false},
		{"mixed visits", optIn, true, false, 200, media, true},
		{"mixed with review requested", optIn + ", application/vnd.turfgps.review+json", true, false, 200, media, true},
		{"mixed release held", optIn, false, false, 422, "", true},
		{"ordinary road", optIn, true, true, 200, "application/json", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			road := visitRoad{zoneCopy: zoneCopy{held: true}, unmarked: tc.unmarked, mixed: tc.mixed}
			handler := visitHandler(t, road, tc.enabled, time.Minute)
			request := body
			if tc.mixed {
				request = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
			}
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(request))
			r.Header.Set("Accept", tc.accept)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("want %d, got %d %s", tc.status, w.Code, w.Body)
			}
			if got := w.Header().Get("Content-Type"); tc.contentType != "" && got != tc.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tc.contentType)
			}
			if tc.contentType == media && tc.mixed {
				const access = `"private_access":{"warnings":[{"leg":0,"marked":[{"kind":"way","osm_type":"w","osm_id":"9","from":1,"to":3}]}],"visits":[{"zone":7,"leg":0,"vertex":2,"mark":0},{"zone":8,"leg":1,"vertex":1,"mark":null}]}`
				if !strings.Contains(w.Body.String(), access) || strings.Contains(w.Body.String(), "review") {
					t.Errorf("unexpected mixed report %s", w.Body)
				}
			} else if tc.contentType == media {
				if w.Body.String() != strings.TrimSpace(string(want))+"\n" {
					t.Errorf("unexpected private report %s", w.Body)
				}
			} else if strings.Contains(w.Body.String(), "private_access") {
				t.Errorf("unexpected private access data %s", w.Body)
			}
		})
	}
}

func (road visitRoad) ReviewTargetsCurrent(ctx context.Context, targets []planner.MapZone) (bool, error) {
	zones, err := road.ZonesInCorridor(ctx, nil, 0)
	for _, target := range targets {
		if road.moved != nil && *road.moved == target.ID {
			return false, nil
		}
		if !slices.ContainsFunc(zones, func(z corridor.Zone) bool {
			return z.ID == target.ID && z.Name == target.Name && z.Latitude == target.Point.Latitude && z.Longitude == target.Point.Longitude
		}) {
			return false, nil
		}
	}
	return true, err
}

func (road visitRoad) CurrentLoad(ctx context.Context) (planner.AccessLoad, error) {
	load, err := road.clearAccess.CurrentLoad(ctx)
	if road.stale != nil && *road.stale {
		load.ID++
	}
	return load, err
}

func TestPrivateReviewHTTP(t *testing.T) {
	synctest.Test(t, testPrivateReviewHTTP)
}

func testPrivateReviewHTTP(t *testing.T) {
	const media = "application/vnd.turfgps.private-review+json"
	const opt = editAccept + ", " + privateVisitsMedia + ", " + media
	const journey = `{"origin":{"latitude":57,"longitude":11},"intermediates":[{"latitude":57,"longitude":11.004}],"destination":{"latitude":57,"longitude":11.008},"additional_time_seconds":180}`
	const plan = "/recommendations"
	const edit = plan + "/review"
	var stale bool
	road := visitRoad{zoneCopy: zoneCopy{held: true}, mixed: true, stale: &stale}
	handler := visitHandler(t, road, true, time.Minute)
	post := func(path, accept, body string, status int, typ string) string {
		t.Helper()
		return privatePost(t, handler, path, accept, body, status, typ)
	}
	for _, accept := range []string{opt + ";q=0", opt + ";x=1", editAccept + ", " + privateVisitsMedia + ", */*", mapAccept + ", " + privateVisitsMedia + ", " + media} {
		if strings.Contains(post(plan, accept, journey, 200, privateVisitsMedia), `"review"`) {
			t.Fatal("unexpected session")
		}
	}
	post(plan, editAccept+", "+media, journey, 422, "")
	post(plan, strings.Replace(opt, routeMedia, "", 1), journey, 422, "")
	type result struct {
		Review    wireReview
		RouteInfo []struct{ Map recommendationMap }
	}
	read := func(body string) result {
		t.Helper()
		var out result
		if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.RouteInfo) != 1 || out.RouteInfo[0].Map.PrivateAccess == nil || len(out.Review.Token) != 43 || len(out.Review.Routes) != 1 || !out.Review.Routes[0] || out.Review.Reserve != nil {
			t.Fatal("invalid review response", err)
		}
		return out
	}
	start := post(plan, opt, journey, 200, media)
	initial := read(start)
	token := initial.Review.Token
	other := read(post(plan, opt, journey, 200, media)).Review.Token
	if token == other {
		t.Fatal("shared token")
	}
	change := func(token string, rev int, action string) string {
		return fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, token, rev, action)
	}
	const reject = `"action":"reject","zone":7`
	first := change(token, 0, reject)
	const verify = `"action":"verify"`
	initialCheck := change(token, 0, verify)
	post(edit, opt, initialCheck, 204, media)
	for _, suffix := range []string{`,"zone":7`, `,"zone":null`, `,"act\u0069on":"verify"`, `,"revision":0`} {
		post(edit, opt, change(token, 0, verify+suffix), 400, "")
	}
	post(edit, opt, strings.Replace(initialCheck, `"route":0`, `"route":1`, 1), 400, "")
	for _, missing := range []string{routeMedia, privateVisitsMedia, media, "application/vnd.turfgps.review+json"} {
		post(edit, strings.Replace(opt, missing, missing+";q=0", 1), initialCheck, 400, "")
		post(edit, strings.Replace(opt, missing, missing+";q=0", 1), first, 400, "")
	}
	const reserve = opt + ", application/vnd.turfgps.reserve+json"
	post(edit, reserve, change(token, 0, `"action":"accept","zone":7`), 400, "")
	stale = true
	post(edit, opt, initialCheck, 410, "")
	post(edit, opt, first, 410, "")
	stale = false
	check := func(body string, rev int, removed int32) result {
		t.Helper()
		out := read(body)
		m := out.RouteInfo[0].Map
		original := initial.RouteInfo[0].Map
		if out.Review.Token != token || out.Review.Revision != rev || out.Review.Removed != removed || out.Review.Suggested != 0 || out.Review.CanUndo != (removed != 0) || !reflect.DeepEqual(m.Legs, original.Legs) || !reflect.DeepEqual(m.PrivateAccess.Warnings, original.PrivateAccess.Warnings) || len(m.PrivateAccess.Warnings) != 1 {
			t.Fatal("unexpected review metadata or warning change", rev)
		}
		return out
	}
	remaining := post(edit, reserve, first, 200, media)
	one := check(remaining, 1, 7)
	if v := one.RouteInfo[0].Map.PrivateAccess.Visits; len(v) != 1 || v[0].Zone != 8 || v[0].Mark != nil {
		t.Fatal(v)
	}
	post(edit, opt, initialCheck, 409, "")
	post(edit, opt, change(token, 1, verify), 204, media)
	post(edit, opt, first, 409, "")
	empty := post(edit, reserve, change(token, 1, `"action":"reject","zone":8`), 200, media)
	check(empty, 2, 8)
	post(edit, opt, change(token, 2, verify), 204, media)
	for _, part := range []string{`"visits":[]`, `"zones":[]`, `"routes":[[]]`} {
		if !strings.Contains(empty, part) {
			t.Fatal("missing", part)
		}
	}
	undo := change(token, 2, `"action":"undo"`)
	post(edit, editAccept, undo, 400, "")
	stale = true
	post(edit, opt, undo, 410, "")
	stale = false
	back := post(edit, opt, undo, 200, media)
	restored := check(back, 3, 0)
	if !reflect.DeepEqual(one.RouteInfo, restored.RouteInfo) {
		t.Fatal("undo changed map")
	}
	if read(post(edit, opt, change(other, 0, reject), 200, media)).Review.Token != other {
		t.Fatal("token changed")
	}
	// Browser replay contains only a synthetic token, even during fixture generation.
	const fixture = "../../../web/src/testdata/private-review.json"
	checkPrivateReplay(t, fixture, token, start, remaining, empty, back)

	// A one-stop budget leaves the other eligible visit for replacement.
	limited := read(post(plan, opt, strings.Replace(journey, "180", "60", 1), 200, media))
	visits := limited.RouteInfo[0].Map.PrivateAccess.Visits
	if len(visits) != 1 {
		t.Fatal("expected one initial visit", visits)
	}
	removed := visits[0].Zone
	replaced := read(post(edit, opt, change(limited.Review.Token, 0, fmt.Sprintf(`"action":"reject","zone":%d`, removed)), 200, media))
	replacement := replaced.RouteInfo[0].Map
	if len(replacement.PrivateAccess.Visits) != 1 || replaced.Review.Removed != removed || replaced.Review.Suggested != replacement.PrivateAccess.Visits[0].Zone || replaced.Review.Suggested == removed || !reflect.DeepEqual(replacement.Legs, limited.RouteInfo[0].Map.Legs) {
		t.Fatal("missing eligible replacement", replacement.PrivateAccess)
	}
	restoredReplacement := read(post(edit, opt, change(limited.Review.Token, 1, `"action":"undo"`), 200, media))
	if !reflect.DeepEqual(restoredReplacement.RouteInfo, limited.RouteInfo) {
		t.Fatal("replacement undo changed map")
	}

	handler = visitHandler(t, road, true, 30*time.Minute)
	post(edit, opt, change(token, 3, verify), 410, "")
	idle := read(post(plan, opt, journey, 200, media)).Review.Token
	time.Sleep(29 * time.Minute)
	post(edit, opt, change(idle, 0, verify), 204, media)
	time.Sleep(time.Minute)
	post(edit, opt, change(idle, 0, verify), 410, "")

	handler = visitHandler(t, road, false, time.Minute)
	post(plan, opt, journey, 422, "")
	handler = visitHandler(t, road, true, 0)
	if strings.Contains(post(plan, opt, journey, 200, privateVisitsMedia), `"review"`) {
		t.Fatal("disabled store")
	}

	// Requesting both media types does not turn an ordinary token private.
	road.unmarked = true
	handler = visitHandler(t, road, true, time.Minute)
	var ordinary result
	plain := post(plan, opt, journey, 200, "application/json")
	if json.Unmarshal([]byte(plain), &ordinary) != nil || len(ordinary.Review.Token) != 43 || strings.Contains(plain, "private_access") {
		t.Fatal("expected ordinary session")
	}
	post(edit, opt, change(ordinary.Review.Token, 0, verify), 400, "")
	if strings.Contains(post(edit, opt, change(ordinary.Review.Token, 0, reject), 200, "application/json"), "private_access") {
		t.Fatal("unexpected private edit")
	}
}

func privatePost(t *testing.T, handler http.Handler, path, accept, body string, status int, typ string) string {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Accept", accept)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	got := w.Header().Get("Content-Type")
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || (typ != "" && got != typ) || (status == 204 && w.Body.Len() != 0 || status >= 400 && (got == privateReviewMedia || strings.Contains(w.Body.String(), "token") || strings.Contains(w.Body.String(), "private_access"))) {
		t.Fatalf("want %d %s, got %d %s", status, typ, w.Code, got)
	}
	return w.Body.String()
}

func checkPrivateReplay(t *testing.T, fixture, token string, frames ...string) {
	t.Helper()
	for i, frame := range frames {
		if strings.Count(frame, token) != 1 {
			t.Fatal("unexpected session token count")
		}
		frames[i] = strings.Replace(strings.TrimSpace(frame), token, strings.Repeat("A", 43), 1)
	}
	replay := "[\n" + strings.Join(frames, ",\n") + "\n]\n"
	want, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != replay {
		t.Fatal("private review browser replay differs from handler responses")
	}
}

// Each longer walk retraces the shorter one on the same synthetic service way.
func (visitRoad) PedestrianPath(_ context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	shape := []planner.Point{visitAt, {Latitude: 57.00005, Longitude: visitAt.Longitude}, {Latitude: 57.00010, Longitude: visitAt.Longitude}, {Latitude: 57.00015, Longitude: visitAt.Longitude}}
	target := to
	if to == visitAt {
		target = from
	}
	shape = shape[:slices.Index(shape, target)+1]
	if to == visitAt {
		slices.Reverse(shape)
	}
	return planner.PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: []planner.Edge{{WayID: 9, Shape: shape}}}, nil
}

func (visitRoad) PedestrianWays(_ context.Context, load planner.AccessLoad, _ []int64) (planner.PedestrianWayBatch, error) {
	return planner.PedestrianWayBatch{Load: load, Ways: map[int64]osmpbf.Way{9: {ID: 9, Tags: map[string]string{"highway": "service"}}}}, nil
}

func (visitRoad) WalkingDistances(_ context.Context, _ planner.AccessLoad, spans []planner.WalkSpan) ([]float64, error) {
	return []float64{6, 6, 6}[:len(spans)], nil
}

func visitTerrain(_ context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	e := planner.WalkTerrain{Site: site, Drivable: true, Connected: true, AreasClear: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, KnownSurface: true, CompleteProfile: true}
	for _, span := range spans {
		grade := &planner.GroundGrade{Load: site.Load, Span: span, Source: "synthetic visit", StartMetres: new(float64), EndMetres: new(float64)}
		e.Samples = append(e.Samples, planner.WalkSample{Span: span, Ground: grade, Surface: "paved"})
	}
	return e, nil
}

func visitTimings(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.StopComponents, error) {
	return planner.StopComponents{Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second, ParkAndWalk: &planner.WalkComponents{ExitAndLock: time.Second, UnlockAndEnter: time.Second}}, nil
}

func TestPrivateGroupHTTP(t *testing.T) {
	const plan = "/recommendations"
	const opt = editAccept + ", " + walkDistanceMedia + ", " + privateVisitsMedia + ", " + privateReviewMedia
	const journey = `{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.004},"additional_time_seconds":300}`
	var stale bool
	handler := visitHandler(t, visitRoad{zoneCopy: zoneCopy{held: true}, grouped: true, stale: &stale}, true, time.Minute)
	plain := privatePost(t, handler, plan, editAccept+", "+privateVisitsMedia, journey, 200, privateVisitsMedia)
	if !strings.Contains(plain, `"additionalZones":[8,9]`) || strings.Contains(plain, "review") {
		t.Fatal("expected read-only group")
	}
	start := privatePost(t, handler, plan, opt, journey, 200, privateReviewMedia)
	type response struct {
		Review    wireReview
		RouteInfo []struct{ Map recommendationMap }
		Routes    [][]privateVisit
	}
	var token string
	read := func(frame string, rev int, removed int32, additional ...int32) recommendationMap {
		t.Helper()
		var out response
		if err := json.Unmarshal([]byte(frame), &out); err != nil {
			t.Fatal(err)
		}
		if rev == 0 {
			token = out.Review.Token
		}
		want := wireReview{Token: token, Revision: rev, Routes: []bool{true}, Removed: removed, CanUndo: removed != 0}
		if len(token) != 43 || !reflect.DeepEqual(out.Review, want) || len(out.RouteInfo) != 1 || len(out.Routes) != 1 || len(out.Routes[0]) != 1 {
			t.Fatal("unexpected group review", rev)
		}
		m := out.RouteInfo[0].Map
		if m.PrivateAccess == nil || len(m.PrivateAccess.Warnings) != 1 || len(m.PrivateAccess.Visits) != 1 || len(m.Zones) != 1+len(additional) {
			t.Fatal("missing group proof", rev)
		}
		visit := m.PrivateAccess.Visits[0]
		if visit.Mark == nil || *visit.Mark != 0 || visit.Leg != 0 || visit.Vertex != 2 {
			t.Fatal("wrong warned visit", rev)
		}
		for _, v := range []privateVisit{visit, out.Routes[0][0]} {
			if v.Zone != 7 || !slices.Equal(v.AdditionalZones, additional) {
				t.Fatal("wrong capture order", rev)
			}
		}
		for i, id := range append([]int32{7}, additional...) {
			z := m.Zones[i]
			if z.ID != id || z.Walk == nil || z.Walk.OutboundMetres <= 0 || z.Walk.ReturnMetres != z.Walk.OutboundMetres {
				t.Fatal("missing measured walk", id)
			}
		}
		return m
	}
	initial := read(start, 0, 0, 8, 9)
	edit := func(accept string, rev int, action string, status int) string {
		t.Helper()
		body := fmt.Sprintf(`{"token":"%s","revision":%d,"route":0,%s}`, token, rev, action)
		typ := ""
		if status < 400 {
			typ = privateReviewMedia
		}
		return privatePost(t, handler, plan+"/review", accept, body, status, typ)
	}
	const reject = `"action":"reject","zone":8`
	const verify = `"action":"verify"`
	edit(editAccept, 0, reject, 400)
	remaining := edit(opt, 0, reject, 200)
	short := read(remaining, 1, 8, 9)
	if !reflect.DeepEqual(short.Legs, initial.Legs) || !reflect.DeepEqual(short.PrivateAccess.Warnings, initial.PrivateAccess.Warnings) || !reflect.DeepEqual(short.Zones, []recommendationZone{initial.Zones[0], initial.Zones[2]}) {
		t.Fatal("retained members or warning changed")
	}
	edit(opt, 1, verify, 204)
	back := edit(opt, 1, `"action":"undo"`, 200)
	if !reflect.DeepEqual(initial, read(back, 2, 0, 8, 9)) {
		t.Fatal("undo changed map")
	}
	edit(opt, 1, verify, 409)
	stale = true
	edit(opt, 2, verify, 410)
	stale = false
	edit(opt, 2, verify, 204)
	checkPrivateReplay(t, "../../../web/src/testdata/private-group.json", token, start, remaining, back)
	withoutDistance := strings.Replace(opt, walkDistanceMedia, walkDistanceMedia+";q=0", 1)
	if strings.Contains(privatePost(t, handler, plan, withoutDistance, journey, 200, privateVisitsMedia), "review") {
		t.Fatal("unexpected token without measured walks")
	}
	edit(withoutDistance, 2, reject, 400)
	edit(withoutDistance, 2, verify, 400)
	// Even a singleton can Undo back to the original shared visit.
	read(edit(opt, 2, reject, 200), 3, 8, 9)
	one := read(edit(opt, 3, `"action":"reject","zone":9`, 200), 4, 9)
	if !reflect.DeepEqual(one.Zones, initial.Zones[:1]) {
		t.Fatal("last member changed")
	}
	edit(withoutDistance, 4, `"action":"undo"`, 400)
	read(edit(opt, 4, `"action":"undo"`, 200), 5, 0, 9)
	edit(opt, 5, verify, 204)
}

func TestPrivateGroupFactsReplay(t *testing.T) {
	const opt = editAccept + ", " + walkDistanceMedia + ", " + privateVisitsMedia + ", " + privateReviewMedia + ", " + factsAccept
	const journey = `{"origin":{"latitude":57,"longitude":11},"destination":{"latitude":57,"longitude":11.004},"additional_time_seconds":180}`
	h := visitHandler(t, visitRoad{zoneCopy: zoneCopy{held: true}, grouped: true, withFacts: true}, true, time.Minute)
	start := privatePost(t, h, "/recommendations", opt, journey, 200, privateReviewMedia)
	var result struct{ Review wireReview }
	if err := json.Unmarshal([]byte(start), &result); err != nil {
		t.Fatal(err)
	}
	token := result.Review.Token
	body := fmt.Sprintf(`{"token":"%s","revision":0,"route":0,"action":"reject","zone":8}`, token)
	remaining := privatePost(t, h, "/recommendations/review", opt, body, 200, privateReviewMedia)
	checkPrivateReplay(t, "../../../web/src/testdata/private-group-facts.json", token, start, remaining)
}
