package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestReviewIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		set     bool
		want    time.Duration
		invalid bool
	}{
		{"", false, 30 * time.Minute, false},
		{" 45m ", true, 45 * time.Minute, false},
		{"1s", true, time.Second, false},
		{"", true, 0, true},
		{"  ", true, 0, true},
		{"60", true, 0, true},
		{"0s", true, 0, true},
		{"-1s", true, 0, true},
	} {
		got, err := reviewIdleTimeout(func(key string) (string, bool) {
			return tc.raw, tc.set && key == "TURFGPS_REVIEW_IDLE_TIMEOUT"
		})
		if got != tc.want || (err != nil) != tc.invalid {
			t.Errorf("timeout(%q, set=%t) = %v, %v", tc.raw, tc.set, got, err)
		}
	}
}

type zoneReviewMap struct {
	sameWayParking
	load          int64
	searches      int
	checks        int
	staleID       int32
	reloadAtCheck int
}

func (m *zoneReviewMap) ReviewTargetsCurrent(_ context.Context, targets []planner.MapZone) (bool, error) {
	m.checks++
	if m.reloadAtCheck == m.checks {
		m.load++
	}
	for _, target := range targets {
		if target.ID == m.staleID {
			return false, nil
		}
	}
	return true, nil
}

func (m *zoneReviewMap) CurrentLoad(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: m.load, SHA256: clearSHA256}, nil
}

// The highest-ranked zone (9) is on the marked parking node. Its service
// review must never permit a fallback there, even after both rejections.
func (m *zoneReviewMap) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	m.searches++
	return []corridor.Zone{
		{ID: 7, Name: "West", Latitude: 59.000012, Longitude: 17.998989, TypeID: new(int16(6))},
		{ID: 9, Name: "Marked", Latitude: 59, Longitude: 18, TypeID: new(int16(3))},
		{ID: 8, Name: "East", Latitude: 58.999981, Longitude: 18.001023, TypeID: new(int16(8))},
	}, nil
}

func (*zoneReviewMap) Route(_ context.Context, from, to planner.Point, _ []planner.Point) (planner.Route, error) {
	shape := []planner.Point{from}
	for _, lon := range []float64{17.999, 18, 18.001} {
		if from.Longitude < lon && lon < to.Longitude {
			shape = append(shape, planner.Point{Latitude: 59, Longitude: lon})
		}
	}
	shape = append(shape, to)
	return planner.Route{Duration: 30 * time.Second, Edges: []planner.Edge{{WayID: 1, Shape: shape}}}, nil
}

func zoneReviewHandler(t *testing.T, plans *planner.Planner, parking bool) http.Handler {
	return reviewFixture(t, plans, parking, "", "1s")
}

func reviewFixture(t *testing.T, plans *planner.Planner, parking bool, coordinates, bound string) http.Handler {
	t.Helper()
	if err := planner.WithPromotionCap(3, "fixture")(plans); err != nil {
		t.Fatal(err)
	}
	const tolerance = "4"
	direct, err := planner.ParseDirectTolerance(tolerance, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := planner.WithDirectTolerance(direct)(plans); err != nil {
		t.Fatal(err)
	}
	t.Chdir("../../..")
	const ground = "ground\tclear\tclear\tconflicts-clear\tknown-surface\tcomplete-compatible\tprofile-2\n" +
		"way\t73\tarea:highway=service\tsurface=asphalt\n" +
		"1\t58.999\t17.998\n2\t59.001\t17.998\n3\t59.001\t18.002\n4\t58.999\t18.002\n1\t58.999\t17.998\n"
	evidence := "stops-v2\t1\t" + clearSHA256 + "\n"
	evidence += "7\t59.000012\t17.998989\t1\t59\t17.999\tservice-direct\troadside\tfield-27\n" + ground
	evidence += "9\t59\t18\t1\t59\t18\tservice-direct\troadside\tfield-27\n" + ground
	evidence += "10\t59.000016\t18.001511\t1\t59\t18.0015\tservice-direct\troadside\tfield-27\n" + ground
	evidence += "8\t58.999981\t18.001023\t1\t59\t18.001\t"
	if parking {
		evidence += "parking-direct\tparking-or-rest\tfield-27\t88\n" + ground
	} else {
		evidence += "service-direct\troadside\tfield-27\n" + ground
	}
	if coordinates != "" {
		evidence = strings.Replace(evidence, "stops-v2", "stops-v3", 1) + coordinates
	}
	path := filepath.Join(t.TempDir(), "stops.tsv")
	if err := os.WriteFile(path, []byte(evidence), 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		config.EnvValhallaURL: "http://127.0.0.1:8002", config.EnvTileIdentityFile: "unused-in-startup",
		config.EnvZoneFeedMaxAge: "7m", config.EnvZoneFullSyncMaxAge: "31h",
		config.EnvAccessBarrierTolerance: "1", config.EnvAccessBarrierToleranceOrigin: "fixture",
		config.EnvEndTolerance: "1", config.EnvEndToleranceOrigin: "fixture",
		config.EnvCeilingMultiplier: "1", config.EnvCeilingMultiplierOrigin: "fixture",
		config.EnvDirectTolerance: tolerance, config.EnvDirectToleranceOrigin: "fixture",
		config.EnvPromotionCap: "3", config.EnvPromotionCapOrigin: "fixture",
		config.EnvCorridorFloor: "25", config.EnvCorridorCap: "50", config.EnvCorridorGrowth: "1", config.EnvCorridorOrigin: "fixture",
		config.EnvGradient: "0.1", config.EnvGradientOrigin: "fixture",
		config.EnvUncertainBound: bound, config.EnvUncertainBoundOrigin: "reserve-bound-fixture",
		config.EnvStoppingMaximum: "5", config.EnvStoppingOrigin: "fixture",
		"TURFGPS_EXIT_AND_LOCK": "3s", "TURFGPS_UNLOCK_AND_ENTER": "5s", "TURFGPS_CAR_TIMING_ORIGIN": "fixture",
		"TURFGPS_WALKING_MPS": "1", "TURFGPS_WALKING_CALIBRATION": "stone:0:1:1", "TURFGPS_WALKING_ORIGIN": "fixture",
		"TURFGPS_RANKING_WEIGHTS": "12,11,10,9,8,7,6,5,4,3,2", "TURFGPS_RANKING_ORDINARY": "1", "TURFGPS_RANKING_ORIGIN": "fixture",
		"TURFGPS_STOP_EVIDENCE_FILE": path, "TURFGPS_STOP_EVIDENCE_SHA256": fmt.Sprintf("%x", sha256.Sum256([]byte(evidence))),
	}
	pinObstacles(t, env)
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

type reviewWalk struct {
	Outbound, Return []planner.Point
	OutboundMetres   float64 `json:"outbound_metres"`
	ReturnMetres     float64 `json:"return_metres"`
}

type reviewFacts struct {
	TakeoverPoints, PointsPerHour, TypeID int16
	AdditionalTimeSeconds                 string
}

type reviewZone struct {
	Facts               *reviewFacts
	Walk                *reviewWalk
	ID                  int32
	Name                string
	Latitude, Longitude float64
	Stop                planner.Point
}

var westZone = reviewZone{nil, nil, 7, "West", 59.000012, 17.998989, planner.Point{Latitude: 59, Longitude: 17.999}}
var eastZone = reviewZone{nil, nil, 8, "East", 58.999981, 18.001023, planner.Point{Latitude: 59, Longitude: 18.001}}

type liveReviewReport struct {
	Routes [][]struct {
		Zone            int32
		Notices         []string
		AdditionalZones []int32
		Reserve         json.RawMessage
	}
	RouteInfo []struct {
		AdditionalTimeSeconds      string
		AdditionalTimeRangeSeconds *struct{ Lower, Upper string }
		Gain                       []int32
		Stretch                    bool
		Map                        struct {
			Locations json.RawMessage
			Placed    []int `json:"placed_stop_indices"`
			Legs      json.RawMessage
			Zones     []reviewZone
		}
	}
	Review struct {
		Token              string
		Revision           int
		Routes             []bool
		Removed, Suggested int32
		CanUndo            bool
		Reserve            json.RawMessage
	}
}

func reviewPost(t *testing.T, h http.Handler, initialRoutes int, extraAccept ...string) func(string, string, int) liveReviewReport {
	return func(path, body string, status int) liveReviewReport {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Accept", "application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json")
		r.Header.Set("Content-Type", "application/json")
		for _, media := range extraAccept {
			r.Header.Add("Accept", media)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s status %d, want %d", path, w.Code, status)
		}
		if (status != http.StatusOK || !slices.Contains(extraAccept, zoneFactsMedia)) && strings.Contains(w.Body.String(), `"facts"`) {
			t.Fatalf("%s status %d unexpectedly disclosed zone facts", path, status)
		}
		if path == "/recommendations/review" {
			switch status {
			case http.StatusGone:
				if w.Body.String() != "review expired; plan again\n" {
					t.Fatal("stale review response must contain only the expiry message")
				}
			case http.StatusGatewayTimeout:
				if w.Body.String() != "review request expired\n" {
					t.Fatal("timed out review response must contain only the timeout message")
				}
			}
		}
		var got liveReviewReport
		if status == http.StatusOK {
			if strings.Contains(w.Body.String(), "reserve-bound-fixture") {
				t.Fatal("review disclosed reserve bound provenance")
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := 1
			if path == "/recommendations" {
				want = initialRoutes
			}
			if len(got.Routes) != want || len(got.RouteInfo) != want {
				t.Fatalf("expected %d routes, got %v", want, got.Routes)
			}
		}
		return got
	}
}

const reviewSearch = `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},
 "placed_stops":[{"after":0,"at":{"latitude":59,"longitude":17.995},"access_confirmed_at":{"latitude":59,"longitude":17.995}}],
 "additional_time_seconds":120,"attribute_order":[3,6,8,9,13,14,15,16,21,22,23]}`

const reserveMedia = "application/vnd.turfgps.reserve+json"

// The placed waypoint occurs at both leg boundaries. East is vertex 5.
const eastScreen = "measured-m\t3\tsurvey-A\nborderline\t5\t4\t3\tsurvey-A\tvisit-B\n"

func TestLiveReserveProposal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}
		h := reviewFixture(t, reportInputsWithMap(t, m).Planner, false, eastScreen, "120s")
		post := reviewPost(t, h, 1, reserveMedia)
		first := post("/recommendations", reviewSearch, 200)
		if first.Review.Reserve != nil || len(first.Routes[0]) != 1 || first.Routes[0][0].Zone != 7 {
			t.Fatal("unexpected initial selection")
		}
		const path = "/recommendations/review"
		body := fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":7}`, first.Review.Token)
		next := post(path, body, 200)
		r := next.Review
		if r.Removed != 7 || !r.CanUndo || r.Suggested != 0 || len(next.Routes[0]) != 0 || len(next.RouteInfo[0].Map.Zones) != 0 || next.RouteInfo[0].AdditionalTimeSeconds != "0" {
			t.Fatal("proposal changed selection or time")
		}
		var want, got any
		const proposal = `{"zone":{"id":8,"name":"East","latitude":58.999981,"longitude":18.001023,"stop":{"latitude":59,"longitude":18.001}},"coordinateBorderline":true,"stoppingUnverified":true,"upperBoundSeconds":"120"}`
		if json.Unmarshal([]byte(proposal), &want) != nil || json.Unmarshal(r.Reserve, &got) != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected proposal %s", r.Reserve)
		}
		post(path, body, 409)
		undo := fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, r.Token)
		back := post(path, undo, 200)
		if back.Review.Reserve != nil || back.Review.CanUndo || !reflect.DeepEqual(back.RouteInfo, first.RouteInfo) || !reflect.DeepEqual(back.Routes, first.Routes) {
			t.Fatal("Undo did not restore original selection")
		}
		retry := post(path, strings.Replace(body, `"revision":0`, `"revision":2`, 1), 200)
		if !reflect.DeepEqual(retry.Review.Reserve, r.Reserve) {
			t.Fatal("lost proposal after Undo")
		}
		time.Sleep(30 * time.Minute)
		post(path, strings.Replace(undo, `"revision":1`, `"revision":3`, 1), 410)
	})
}

func TestLiveReserveWithheld(t *testing.T) {
	for _, tc := range []struct {
		name, media, evidence, bound string
		reload, status               int
		suggested                    int32
	}{
		{"legacy", "", eastScreen, "120s", 0, 200, 0},
		{"declined", reserveMedia + ";q=0", eastScreen, "120s", 0, 200, 0},
		{"over ceiling", reserveMedia, eastScreen, "120.000000001s", 0, 200, 0},
		{"wrong visit", reserveMedia, strings.Replace(eastScreen, "borderline\t5", "borderline\t4", 1), "120s", 0, 200, 0},
		{"priced", reserveMedia, "", "120s", 0, 200, 8},
		{"reload during final target check", reserveMedia, eastScreen, "120s", 2, 410, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1, reloadAtCheck: tc.reload}
			h := reviewFixture(t, reportInputsWithMap(t, m).Planner, false, tc.evidence, tc.bound)
			post := reviewPost(t, h, 1, tc.media)
			first := post("/recommendations", reviewSearch, 200)
			body := fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":7}`, first.Review.Token)
			next := post("/recommendations/review", body, tc.status)
			if next.Review.Reserve != nil || next.Review.Suggested != tc.suggested {
				t.Fatalf("reserve %s, suggested %d", next.Review.Reserve, next.Review.Suggested)
			}
		})
	}
}

func TestLiveZoneReviewTargetFreshness(t *testing.T) {
	for _, tc := range []struct {
		name    string
		undo    bool
		staleID int32
		want    int
	}{
		{"reject selected stale", false, 7, http.StatusGone},
		{"reject replacement stale", false, 8, http.StatusGone},
		{"reject current", false, 0, http.StatusOK},
		{"undo selected stale", true, 8, http.StatusGone},
		{"undo restored stale", true, 7, http.StatusGone},
		{"undo current", true, 0, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}
			post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, false), 1)
			first := post("/recommendations", reviewSearch, http.StatusOK)
			if m.checks != 0 {
				t.Fatal("initial recommendation rechecked review targets")
			}
			const path = "/recommendations/review"
			body := fmt.Sprintf(`{"token":%q,"revision":0,"route":0,"action":"reject","zone":7}`, first.Review.Token)
			if tc.undo {
				next := post(path, body, http.StatusOK)
				if next.Review.Suggested != 8 || !next.Review.CanUndo {
					t.Fatal("expected undoable replacement with zone 8")
				}
				body = fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, next.Review.Token)
			}
			m.staleID = tc.staleID
			post(path, body, tc.want)
		})
	}
}

func TestLiveZoneReview(t *testing.T) {
	synctest.Test(t, testLiveZoneReview)
}

func testLiveZoneReview(t *testing.T) {
	m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}
	post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, false), 1)
	first := post("/recommendations", reviewSearch, 200)
	searches := m.searches
	original := first.RouteInfo[0]
	if !slices.Equal(original.Map.Placed, []int{1}) || len(original.Map.Legs) == 0 || len(original.Map.Locations) == 0 {
		t.Fatalf("missing placed drive: %s", original.Map.Locations)
	}
	token := first.Review.Token
	if raw, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil || len(raw) != 32 {
		t.Fatalf("missing or malformed review token for %v", first.Routes)
	}
	edit := func(rev int, action string, status int) liveReviewReport {
		t.Helper()
		return post("/recommendations/review", fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,%s}`, token, rev, action), status)
	}
	check := func(got liveReviewReport, rev int, removed, suggested, shown int32) {
		t.Helper()
		r := got.Review
		if r.Token != token || r.Revision != rev || !slices.Equal(r.Routes, []bool{true}) || r.Removed != removed || r.Suggested != suggested || r.CanUndo != (removed != 0) {
			t.Fatalf("revision %d: unexpected review revision %d, routes %v, removed %d suggested %d undo %t", rev, r.Revision, r.Routes, r.Removed, r.Suggested, r.CanUndo)
		}
		info := got.RouteInfo[0]
		if info.Stretch || len(info.Gain) > 0 || !slices.Equal(info.Map.Placed, original.Map.Placed) || !slices.Equal(info.Map.Locations, original.Map.Locations) || !slices.Equal(info.Map.Legs, original.Map.Legs) {
			t.Fatalf("revision %d changed drive or comparison", rev)
		}
		stops, zones := got.Routes[0], info.Map.Zones
		if shown == 0 {
			if len(stops) != 0 || len(zones) != 0 || info.AdditionalTimeSeconds != "0" {
				t.Fatalf("expected exhausted route, got %v %v %s", stops, zones, info.AdditionalTimeSeconds)
			}
			return
		}
		want := map[int32]reviewZone{7: westZone, 8: eastZone}[shown]
		if len(stops) != 1 || stops[0].Zone != shown || len(stops[0].AdditionalZones) != 0 ||
			!slices.Equal(stops[0].Notices, []string{"We’re unsure whether you can stop here."}) ||
			len(zones) != 1 || zones[0] != want {
			t.Fatalf("revision %d: stops %v, map %v", rev, stops, zones)
		}
		if d, err := time.ParseDuration(info.AdditionalTimeSeconds + "s"); err != nil || d <= 0 || d > 120*time.Second {
			t.Fatalf("invalid time %s", info.AdditionalTimeSeconds)
		}
	}
	const reject7 = `"action":"reject","zone":7`
	const reject8 = `"action":"reject","zone":8`
	const undo = `"action":"undo"`
	check(first, 0, 0, 0, 7)
	const almostIdle = 30*time.Minute - time.Nanosecond
	time.Sleep(almostIdle)
	replacement := edit(0, reject7, 200)
	check(replacement, 1, 7, 8, 8)
	time.Sleep(almostIdle)
	edit(0, reject7, 409)
	edit(1, reject7, 400)
	check(edit(1, reject8, 200), 2, 8, 0, 0)
	time.Sleep(almostIdle)
	restored := edit(2, undo, 200)
	check(restored, 3, 0, 0, 8)
	if !reflect.DeepEqual(restored.RouteInfo, replacement.RouteInfo) || !reflect.DeepEqual(restored.Routes, replacement.Routes) {
		t.Fatal("undo changed the preceding proposal")
	}
	time.Sleep(almostIdle)
	edit(3, undo, 400)
	check(edit(3, reject8, 200), 4, 8, 0, 0)
	if m.searches != searches || searches == 0 {
		t.Fatal("review must reuse the original corridor search")
	}
	// A conflicting edit must not extend the idle deadline.
	time.Sleep(almostIdle)
	edit(3, reject8, 409)
	time.Sleep(time.Nanosecond)
	edit(4, undo, 410)

	fresh := post("/recommendations", reviewSearch, 200)
	if fresh.Review.Token == token || fresh.Review.Token == "" {
		t.Fatal("new solve did not start a separate review")
	}
	token = post("/recommendations", reviewSearch, 200).Review.Token
	check(edit(0, reject7, 200), 1, 7, 8, 8)
	m.load++
	edit(1, undo, 410)
	token = fresh.Review.Token
	check(fresh, 0, 0, 0, 7)
	edit(0, reject7, 410)
}

type parkingReviewMap struct {
	zoneReviewMap
	carNode              int64
	resolved, membership bool
	parkingEvidenceChange
}

type parkingEvidenceChange struct {
	nodeNamed, siteNamed bool
	wayErr, siteErr      error
}

var eastParking = planner.Point{Latitude: 59, Longitude: 18.001}

func (m *parkingReviewMap) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	if m.wayErr != nil {
		return planner.StoppingWayEvidence{}, m.wayErr
	}
	w, err := m.zoneReviewMap.StoppingWay(ctx, load, id)
	w.ParkingNodes = append(w.ParkingNodes, planner.ParkingNode{
		ID: 88, At: eastParking, Restriction: planner.NoRestrictionRecorded, SiteChecked: true, NamedByMarkedSite: m.nodeNamed,
	})
	return w, err
}

func (m *parkingReviewMap) ResolveDrivingStop(ctx context.Context, p planner.StoppingPosition) (*planner.DrivingStop, error) {
	if p.At != eastParking {
		return m.zoneReviewMap.ResolveDrivingStop(ctx, p)
	}
	m.resolved = p.DrivingWayID == 1 && p.Feature.Kind == planner.MappedParking && p.Feature.OSMType == "n" && p.Feature.OSMID == 88
	return &planner.DrivingStop{At: eastParking, WayID: 1, NodeID: m.carNode}, nil
}

func (m *parkingReviewMap) ParkingSite(_ context.Context, load planner.AccessLoad, kind string, id int64) (bool, error) {
	m.membership = load == (planner.AccessLoad{ID: m.load, SHA256: clearSHA256}) && kind == "n" && id == 88
	return !m.membership || m.siteNamed, m.siteErr
}

func TestLiveParkingEvidenceReplay(t *testing.T) {
	const reject = `"action":"reject","zone":7`
	const undo = `"action":"undo"`
	for _, tc := range []struct {
		name   string
		change parkingEvidenceChange
		status int
	}{
		{"node membership", parkingEvidenceChange{nodeNamed: true}, 410},
		{"site membership", parkingEvidenceChange{siteNamed: true}, 410},
		{"way error", parkingEvidenceChange{wayErr: fmt.Errorf("way unavailable")}, 410},
		{"site error", parkingEvidenceChange{siteErr: fmt.Errorf("site unavailable")}, 410},
		{"site deadline", parkingEvidenceChange{siteErr: context.DeadlineExceeded}, 504},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &parkingReviewMap{zoneReviewMap: zoneReviewMap{
				sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1,
			}, carNode: 88}
			post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, true), 1, zoneFactsMedia)
			first := post("/recommendations", reviewSearch, 200)
			// Retry the identical request after restoring only the evidence.
			replay := func(revision int, action string) liveReviewReport {
				t.Helper()
				const path = "/recommendations/review"
				body := fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,%s}`, first.Review.Token, revision, action)
				m.parkingEvidenceChange = tc.change
				post(path, body, tc.status)
				m.parkingEvidenceChange = parkingEvidenceChange{}
				return post(path, body, 200)
			}
			check := func(r liveReviewReport, rev int, zone reviewZone, kind int16, seconds string) {
				t.Helper()
				zone.Facts = &reviewFacts{TypeID: kind, AdditionalTimeSeconds: seconds}
				if r.Review.Token == "" || r.Review.Token != first.Review.Token || r.Review.Revision != rev ||
					len(r.Routes[0]) != 1 || r.Routes[0][0].Zone != zone.ID ||
					!reflect.DeepEqual(r.RouteInfo[0].Map.Zones, []reviewZone{zone}) {
					t.Fatalf("want revision %d with verified visit to %s, got revision %d zones %+v", rev, zone.Name, r.Review.Revision, r.RouteInfo[0].Map.Zones)
				}
			}
			check(first, 0, westZone, 6, "84")
			next := replay(0, reject)
			check(next, 1, eastZone, 8, "114")
			if next.Review.Suggested != 8 || !next.Review.CanUndo {
				t.Fatal("missing parking replacement or Undo")
			}
			back := replay(1, undo)
			check(back, 2, westZone, 6, "84")
			if back.Review.CanUndo || !reflect.DeepEqual(back.RouteInfo, first.RouteInfo) || !reflect.DeepEqual(back.Routes, first.Routes) {
				t.Fatal("Undo did not restore original visit")
			}
		})
	}
}

func TestLiveParkingReplacement(t *testing.T) {
	for _, tc := range []struct {
		name    string
		carNode int64
		want    int32
	}{
		{"shared node", 88, 8},
		{"different node at same point", 89, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &parkingReviewMap{zoneReviewMap: zoneReviewMap{
				sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1,
			}, carNode: tc.carNode}
			post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, true), 1)
			start := func() liveReviewReport {
				t.Helper()
				r := post("/recommendations", reviewSearch, 200)
				if r.Review.Token == "" || r.Review.Revision != 0 || len(r.Routes[0]) != 1 || r.Routes[0][0].Zone != 7 || !slices.Equal(r.RouteInfo[0].Map.Zones, []reviewZone{westZone}) || r.RouteInfo[0].AdditionalTimeSeconds != "84" {
					t.Fatalf("expected a single 84s service stop, got %v at %s", r.Routes, r.RouteInfo[0].AdditionalTimeSeconds)
				}
				return r
			}
			edit := func(r liveReviewReport, action string, status int) liveReviewReport {
				t.Helper()
				return post("/recommendations/review", fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,%s}`, r.Review.Token, r.Review.Revision, action), status)
			}
			const reject = `"action":"reject","zone":7`
			const undo = `"action":"undo"`
			first := start()
			if !m.resolved {
				t.Fatal("expected car resolution for parking node 88 on way 1")
			}
			m.resolved, m.membership = false, false
			next := edit(first, reject, 200)
			r, stops, info := next.Review, next.Routes[0], next.RouteInfo[0]
			if r.Token != first.Review.Token || r.Revision != 1 || r.Removed != 7 || r.Suggested != tc.want || !r.CanUndo {
				t.Fatalf("revision %d removed %d suggested %d (want %d) undo %t", r.Revision, r.Removed, r.Suggested, tc.want, r.CanUndo)
			}
			if tc.want == 0 {
				if len(stops) != 0 || len(info.Map.Zones) != 0 || info.AdditionalTimeSeconds != "0" {
					t.Fatalf("mismatched node retained %v at %s", stops, info.AdditionalTimeSeconds)
				}
				return
			}
			if !m.resolved || !m.membership {
				t.Fatalf("replacement rechecks for node 88: car=%t membership=%t", m.resolved, m.membership)
			}
			if len(stops) != 1 || stops[0].Zone != 8 || len(stops[0].AdditionalZones) != 0 ||
				!slices.Equal(stops[0].Notices, []string{"We’re unsure whether you can stop here."}) ||
				len(info.Map.Zones) != 1 || info.Map.Zones[0] != eastZone {
				t.Fatalf("unexpected parking replacement %v, map %v", stops, info.Map.Zones)
			}
			if d, err := time.ParseDuration(info.AdditionalTimeSeconds + "s"); err != nil || d != 114*time.Second || d > 120*time.Second {
				t.Fatalf("parking time %s, want 114s within the requested budget of 120s", info.AdditionalTimeSeconds)
			}
			back := edit(next, undo, 200)
			if back.Review.Revision != 2 || back.Review.CanUndo || !reflect.DeepEqual(back.RouteInfo, first.RouteInfo) || !reflect.DeepEqual(back.Routes, first.Routes) {
				t.Fatal("undo did not restore original service stop and drive")
			}
			pending := start()
			replaced := edit(back, reject, 200)
			if replaced.Review.Suggested != 8 {
				t.Fatal("expected parking replacement before publication change")
			}
			m.load++
			edit(pending, reject, 410)
			edit(replaced, undo, 410)
		})
	}
}

type alternativeReviewMap struct{ zoneReviewMap }

func (*alternativeReviewMap) SamePath(_ context.Context, a, b []planner.Point) (bool, error) {
	return slices.Equal(a, b), nil
}

func (m *alternativeReviewMap) Routes(ctx context.Context, from, to planner.Point) ([]planner.Route, error) {
	if to.Longitude != 18.01 {
		r, err := m.Route(ctx, from, to, nil)
		return []planner.Route{r}, err
	}
	road := func(d time.Duration, via ...planner.Point) planner.Route {
		shape := append([]planner.Point{from}, via...)
		return planner.Route{Duration: d, Edges: []planner.Edge{{WayID: 1, Shape: append(shape, to)}}}
	}
	// The middle road is too slow. Displayed B must use the third promotion.
	return []planner.Route{
		road(30*time.Second, planner.Point{Latitude: 59, Longitude: 17.999}, planner.Point{Latitude: 59.002, Longitude: 18.001}),
		road(3*time.Minute, planner.Point{Latitude: 59.004, Longitude: 18}),
		road(31*time.Second, planner.Point{Latitude: 58.998, Longitude: 17.999}, planner.Point{Latitude: 59, Longitude: 18.001}, planner.Point{Latitude: 59, Longitude: 18.0015}),
	}, nil
}

func (*alternativeReviewMap) ZonesInCorridor(_ context.Context, line []corridor.Point, _ float64) ([]corridor.Zone, error) {
	if line[len(line)-1].Longitude != 18.01 {
		return nil, nil
	}
	// B costs a second more but offers the preferred type. Only B has a replacement.
	switch line[1].Latitude {
	case 59:
		return []corridor.Zone{{ID: 7, Name: "West", Latitude: 59.000012, Longitude: 17.998989, TypeID: new(int16(6))}}, nil
	case 58.998:
		return []corridor.Zone{
			{ID: 8, Name: "East", Latitude: 58.999981, Longitude: 18.001023, TypeID: new(int16(3))},
			{ID: 10, Name: "Far East", Latitude: 59.000016, Longitude: 18.001511, TypeID: new(int16(9))},
		}, nil
	}
	return nil, nil
}

func TestLiveAlternativeReview(t *testing.T) {
	m := &alternativeReviewMap{zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}}
	post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, false), 2)
	// An intermediate creates two budget legs, allowing B to retain a priced fallback.
	const search = `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},
 "intermediates":[{"latitude":59,"longitude":17.995}],
 "additional_time_seconds":120,"attribute_order":[3,6,8,9,13,14,15,16,21,22,23]}`
	first := post("/recommendations", search, 200)
	check := func(r liveReviewReport, i int, want reviewZone) {
		t.Helper()
		stops, zones := r.Routes[i], r.RouteInfo[i].Map.Zones
		if len(stops) != 1 || stops[0].Zone != want.ID || len(stops[0].AdditionalZones) != 0 || !slices.Equal(zones, []reviewZone{want}) {
			t.Fatalf("route %d: stops %v zones %v want %v", i, stops, zones, want)
		}
	}
	check(first, 0, westZone)
	check(first, 1, eastZone)
	next := post("/recommendations/review", fmt.Sprintf(`{"token":%q,"revision":0,"route":1,"action":"reject","zone":8}`, first.Review.Token), 200)
	check(next, 0, reviewZone{nil, nil, 10, "Far East", 59.000016, 18.001511, planner.Point{Latitude: 59, Longitude: 18.0015}})
	if next.Review.Removed != 8 || next.Review.Suggested != 10 || !next.Review.CanUndo || !slices.Equal(next.RouteInfo[0].Map.Legs, first.RouteInfo[1].Map.Legs) {
		t.Fatal("replacement did not retain alternative B")
	}
	back := post("/recommendations/review", fmt.Sprintf(`{"token":%q,"revision":1,"route":0,"action":"undo"}`, first.Review.Token), 200)
	check(back, 0, eastZone)
	if !reflect.DeepEqual(back.RouteInfo, first.RouteInfo[1:]) || !reflect.DeepEqual(back.Routes, first.Routes[1:]) {
		t.Fatal("Undo did not restore alternative B")
	}
}

func TestLiveAcceptReserve(t *testing.T) {
	m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}
	h := reviewFixture(t, reportInputsWithMap(t, m).Planner, false, eastScreen, "120s")
	post, legacy := reviewPost(t, h, 1, reserveMedia), reviewPost(t, h, 1)
	const path = "/recommendations/review"
	token := post("/recommendations", reviewSearch, 200).Review.Token
	edit := func(rev int, action string, id int) string {
		return fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,"action":%q,"zone":%d}`, token, rev, action, id)
	}
	post(path, edit(0, "accept", 8), 400)
	legacy(path, edit(0, "reject", 7), 200)
	post(path, edit(1, "accept", 8), 400)
	token = post("/recommendations", reviewSearch, 200).Review.Token
	dropped := post(path, edit(0, "reject", 7), 200)
	legacy(path, edit(1, "accept", 8), 400)
	post(path, edit(1, "accept", 7), 400)

	for _, id := range []int32{7, 8} {
		m.staleID = id
		post(path, edit(1, "accept", 8), 410)
	}
	m.staleID = 0
	accepted := post(path, edit(1, "accept", 8), 200)
	info, r, stops := accepted.RouteInfo[0], accepted.Review, accepted.Routes[0]
	if r.Revision != 2 || r.Reserve != nil || !r.CanUndo || r.Removed != 0 || r.Suggested != 0 {
		t.Fatal("wrong acceptance revision")
	}
	if len(stops) != 1 || stops[0].Zone != 8 || string(stops[0].Reserve) != `{"coordinateBorderline":true,"stoppingUnverified":true,"upperBoundSeconds":"120"}` ||
		len(stops[0].Notices) != 1 || !slices.Equal(info.Map.Zones, []reviewZone{eastZone}) || !slices.Equal(info.Map.Placed, []int{1}) {
		t.Fatal("wrong reserve or placed locations")
	}
	if info.AdditionalTimeSeconds != "" || info.AdditionalTimeRangeSeconds == nil || info.AdditionalTimeRangeSeconds.Lower != "0" || info.AdditionalTimeRangeSeconds.Upper != "120" {
		t.Fatalf("wrong selection %v %+v", stops, info)
	}
	post(path, edit(1, "accept", 8), 409)
	post(path, edit(2, "accept", 8), 400)
	undo := fmt.Sprintf(`{"token":%q,"revision":2,"route":0,"action":"undo"}`, token)
	legacy(path, undo, 400)
	m.staleID = 8
	post(path, undo, 410)
	post(path, edit(2, "reject", 8), 410)
	m.staleID = 0
	back := post(path, undo, 200)
	if back.Review.CanUndo || back.Review.Reserve != nil || !reflect.DeepEqual(back.RouteInfo, dropped.RouteInfo) || !reflect.DeepEqual(back.Routes, dropped.Routes) {
		t.Fatal("undo did not restore post-rejection selection")
	}
}
