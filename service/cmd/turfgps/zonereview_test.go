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
	load     int64
	searches int
}

func (m *zoneReviewMap) CurrentLoad(context.Context) (planner.AccessLoad, error) {
	return planner.AccessLoad{ID: m.load, SHA256: clearSHA256}, nil
}

// The highest-ranked zone (9) is on the marked parking node. Its service
// review must never permit a fallback there, even after both rejections.
func (m *zoneReviewMap) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	m.searches++
	return []corridor.Zone{
		{ID: 7, Name: "West", Latitude: 59, Longitude: 17.999, TypeID: new(int16(6))},
		{ID: 9, Name: "Marked", Latitude: 59, Longitude: 18, TypeID: new(int16(3))},
		{ID: 8, Name: "East", Latitude: 59, Longitude: 18.001, TypeID: new(int16(8))},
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
	t.Helper()
	if err := planner.WithPromotionCap(3, "fixture")(plans); err != nil {
		t.Fatal(err)
	}
	t.Chdir("../../..")
	const ground = "ground\tclear\tclear\tconflicts-clear\tknown-surface\tcomplete-compatible\tprofile-2\n" +
		"way\t73\tarea:highway=service\tsurface=asphalt\n" +
		"1\t58.999\t17.998\n2\t59.001\t17.998\n3\t59.001\t18.002\n4\t58.999\t18.002\n1\t58.999\t17.998\n"
	evidence := "stops-v2\t1\t" + clearSHA256 + "\n"
	for i, lon := range []string{"17.999", "18.001", "18"} {
		if parking && i == 1 {
			evidence += "8\t59\t18.001\t1\t59\t18.001\tparking-direct\tparking-or-rest\tfield-27\t88\n" + ground
			continue
		}
		evidence += fmt.Sprintf("%d\t59\t%s\t1\t59\t%s\tservice-direct\troadside\tfield-27\n", 7+i, lon, lon) + ground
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
		config.EnvDirectTolerance: "0", config.EnvDirectToleranceOrigin: "fixture",
		config.EnvPromotionCap: "3", config.EnvPromotionCapOrigin: "fixture",
		config.EnvCorridorFloor: "25", config.EnvCorridorCap: "50", config.EnvCorridorGrowth: "1", config.EnvCorridorOrigin: "fixture",
		config.EnvGradient: "0.1", config.EnvGradientOrigin: "fixture",
		config.EnvUncertainBound: "1s", config.EnvUncertainBoundOrigin: "reserve-bound-fixture",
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

type liveReviewReport struct {
	Routes [][]struct {
		Zone            int32
		Notices         []string
		AdditionalZones []int32
	}
	RouteInfo []struct {
		AdditionalTimeSeconds string
		Gain                  []int32
		Stretch               bool
		Map                   struct {
			Locations json.RawMessage
			Placed    []int `json:"placed_stop_indices"`
			Legs      json.RawMessage
			Zones     []struct {
				ID   int32
				Name string
			}
		}
	}
	Review struct {
		Token              string
		Revision           int
		Routes             []bool
		Removed, Suggested int32
		CanUndo            bool
	}
}

func reviewPost(t *testing.T, h http.Handler) func(string, string, int) liveReviewReport {
	return func(path, body string, status int) liveReviewReport {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Accept", "application/vnd.turfgps.review+json, application/vnd.turfgps.route+json, application/json")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s status %d, want %d", path, w.Code, status)
		}
		var got liveReviewReport
		if status == http.StatusOK {
			if strings.Contains(w.Body.String(), "reserve-bound-fixture") {
				t.Fatal("review disclosed reserve bound provenance")
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Routes) != 1 || len(got.RouteInfo) != 1 {
				t.Fatalf("expected one route, got %v", got.Routes)
			}
		}
		return got
	}
}

const reviewSearch = `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},
 "placed_stops":[{"after":0,"at":{"latitude":59,"longitude":17.995},"access_confirmed_at":{"latitude":59,"longitude":17.995}}],
 "additional_time_seconds":120,"attribute_order":[3,6,8,9,13,14,15,16,21,22,23]}`

func TestLiveZoneReview(t *testing.T) {
	synctest.Test(t, testLiveZoneReview)
}

func testLiveZoneReview(t *testing.T) {
	m := &zoneReviewMap{sameWayParking: sameWayParking{parkingReportMap{highway: "service", marked: true}}, load: 1}
	post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, false))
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
		name := map[int32]string{7: "West", 8: "East"}[shown]
		if len(stops) != 1 || stops[0].Zone != shown || len(stops[0].AdditionalZones) != 0 ||
			!slices.Equal(stops[0].Notices, []string{"We’re unsure whether you can stop here."}) ||
			len(zones) != 1 || zones[0].ID != shown || zones[0].Name != name {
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
}

var eastParking = planner.Point{Latitude: 59, Longitude: 18.001}

func (m *parkingReviewMap) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	w, err := m.zoneReviewMap.StoppingWay(ctx, load, id)
	w.ParkingNodes = append(w.ParkingNodes, planner.ParkingNode{
		ID: 88, At: eastParking, Restriction: planner.NoRestrictionRecorded, SiteChecked: true,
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
	return !m.membership, nil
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
			post := reviewPost(t, zoneReviewHandler(t, reportInputsWithMap(t, m).Planner, true))
			start := func() liveReviewReport {
				t.Helper()
				r := post("/recommendations", reviewSearch, 200)
				if r.Review.Token == "" || r.Review.Revision != 0 || len(r.Routes[0]) != 1 || r.Routes[0][0].Zone != 7 || r.RouteInfo[0].AdditionalTimeSeconds != "84" {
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
				len(info.Map.Zones) != 1 || info.Map.Zones[0].ID != 8 || info.Map.Zones[0].Name != "East" {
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
