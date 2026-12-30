package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func pinObstacles(t *testing.T, env map[string]string, rows ...string) {
	t.Helper()
	data := fmt.Sprintf("obstacles-v1\t1\t%s\t%d\n", clearSHA256, 1+len(rows)) +
		"coverage\tsurvey-1\tPOLYGON ((17.99 58.99,18.01 58.99,18.01 59.01,17.99 59.01,17.99 58.99))\n"
	for _, row := range rows {
		data += row + "\n"
	}
	path := filepath.Join(t.TempDir(), "obstacles.tsv")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	env[config.EnvObstaclesFile] = path
	env[config.EnvObstaclesSHA256] = fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

type parkingReportMap struct {
	reportMap
	highway string
	marked  bool
}

func (m parkingReportMap) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	w, err := m.reportMap.StoppingWay(ctx, load, id)
	w.Tags["highway"] = m.highway
	w.ParkingNodes = []planner.ParkingNode{{
		ID: 3, At: planner.Point{Latitude: 59, Longitude: 18},
		Restriction: planner.NoRestrictionRecorded, SiteChecked: true, NamedByMarkedSite: m.marked,
	}}
	return w, err
}

type sameWayParking struct{ parkingReportMap }

// Valhalla correlates the car to one way without identifying a junction.
func (sameWayParking) ResolveDrivingStop(_ context.Context, p planner.StoppingPosition) (*planner.DrivingStop, error) {
	return &planner.DrivingStop{At: p.At, WayID: 1}, nil
}

func (sameWayParking) PedestrianPath(_ context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	return planner.PedestrianPath{RequestedFrom: from, RequestedTo: to, Edges: []planner.Edge{{WayID: 1, Shape: []planner.Point{from, to}}}}, nil
}

func (m sameWayParking) PedestrianWays(ctx context.Context, load planner.AccessLoad, _ []int64) (planner.PedestrianWayBatch, error) {
	w, err := m.StoppingWay(ctx, load, 1)
	return planner.PedestrianWayBatch{Load: load, Ways: map[int64]osmpbf.Way{1: w.Way}}, err
}

type nearBankMap struct{ reportMap }

func (nearBankMap) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	return []corridor.Zone{{ID: 8, Latitude: 59.00008, Longitude: 18, TypeID: new(int16(6))}}, nil
}

// The map and zone store are local doubles. Everything from the release
// timing document through the files, request, planning and report is real.
func TestLiveRecommendations(t *testing.T) {
	plans := reportInputs(t).Planner
	near := reportInputsWithMap(t, nearBankMap{}).Planner
	parking := reportInputsWithMap(t, sameWayParking{parkingReportMap{highway: "residential"}}).Planner
	markedParking := reportInputsWithMap(t, sameWayParking{parkingReportMap{highway: "residential", marked: true}}).Planner
	markedService := reportInputsWithMap(t, parkingReportMap{highway: "service", marked: true}).Planner
	t.Chdir("../../..")
	env := liveFixtureEnv()
	pin := func(key, content string) { t.Helper(); pinLiveEvidence(t, env, key, content) }
	pinWalkAt := func(feature string, way int64, lat string) {
		t.Helper()
		pin("TURFGPS_GROUND_SURVEY", fmt.Sprintf("ground-grade-v1\t1\t%s\tEGM2008\n%d\t59\t18\t"+lat+"\t18\t10\t10\tfield-27\n", clearSHA256, way))
		pin("TURFGPS_WALK_CLEARANCE", fmt.Sprintf("terrain-clearance-v1\t1\t%s\n"+
			"site\t8\t"+lat+"\t18\t1\t59\t18\t%s\tnone\tyes\n"+
			"out\tfield-A\tyes\tyes\tclear\tclear\t1\n%d\t59\t18\t"+lat+"\t18\tstone\n"+
			"back\tfield-B\tyes\tyes\tclear\tclear\t1\n%d\t"+lat+"\t18\t59\t18\tstone\n", clearSHA256, feature, way, way))
	}
	pinWalk := func(feature string, way int64) { pinWalkAt(feature, way, "59.0001") }
	pinWalk("service-road\tw\t1", 2)
	const row = "8\t59.0001\t18\t1\t59\t18\tservice-walk\troadside\tfield-27\n"
	pinObstacles(t, env)
	header := "stops-v1\t1\t" + clearSHA256 + "\n"
	pin("TURFGPS_STOP_EVIDENCE", header+row)
	lookup := lookupOnly(env)
	cfg, err := loadPlanning(lookup)
	if err != nil {
		t.Fatal(err)
	}
	requireBoundError := func() {
		t.Helper()
		if _, err := newRuntime(lookup, unreachedPool()); err == nil || !strings.Contains(err.Error(), config.EnvUncertainBound) {
			t.Fatalf("expected reserve bound configuration error, got %v", err)
		}
	}
	requireBoundError()
	env[config.EnvUncertainBound] = "0s"
	env[config.EnvUncertainBoundOrigin] = "fixture"
	requireBoundError()
	env[config.EnvUncertainBound] = "1s"
	env[config.EnvUncertainBoundOrigin] = " "
	requireBoundError()
	env[config.EnvUncertainBoundOrigin] = "fixture"
	if _, err := newRuntime(lookup, unreachedPool()); err != nil {
		t.Fatal(err)
	}
	if _, err := newRuntime(lookup, nil); err == nil {
		t.Fatal("enabled without store")
	}
	open := func(p *planner.Planner) http.Handler {
		t.Helper()
		h, err := newLiveHandler(lookup, cfg, p)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	const order = `,"attribute_order":[3,6,8,9,13,14,15,16,21,22,23]`
	post := func(h http.Handler, extra string, status int) string {
		t.Helper()
		body := `{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},"additional_time_seconds":240` + extra + "}"
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "field-27") {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	total := func(body string, zone int32) time.Duration {
		t.Helper()
		var report struct {
			Routes [][]struct {
				Zone    int32
				Notices []string
			}
			RouteInfo []struct{ AdditionalTimeSeconds string }
		}
		if err := json.Unmarshal([]byte(body), &report); err != nil || len(report.Routes) != 1 || len(report.RouteInfo) != 1 || len(report.Routes[0]) != 1 || report.Routes[0][0].Zone != zone || !slices.Equal(report.Routes[0][0].Notices, []string{"We’re unsure whether you can stop here."}) {
			t.Fatalf("unexpected report %s", body)
		}
		d, err := time.ParseDuration(report.RouteInfo[0].AdditionalTimeSeconds + "s")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	h := open(plans)
	post(h, "", 400)
	// Only the farther zone (8) has evidence. Prioritising 7 must neither
	// authorise it nor allow 8 to slip past the one-candidate cap.
	limited := *plans
	if err := planner.WithPromotionCap(1, "fixture")(&limited); err != nil {
		t.Fatal(err)
	}
	capped := open(&limited)
	const walkFirst = `,"attribute_order":[6,3,8,9,13,14,15,16,21,22,23]`
	checkCap := func(h http.Handler, preference string) string {
		t.Helper()
		body := post(h, preference, 200)
		var report struct{ CandidateLimitNotice string }
		if err := json.Unmarshal([]byte(body), &report); err != nil || !strings.Contains(report.CandidateLimitNotice, "Some nearby zones were not checked") {
			t.Fatalf("missing cap disclosure: %s", body)
		}
		return body
	}
	if body := checkCap(capped, order); strings.Contains(body, `"zone":`) {
		t.Fatalf("unexpected stop without evidence for zone 7: %s", body)
	}
	total(checkCap(capped, walkFirst), 8)
	before := total(post(h, order, 200), 8)
	const canal = "barrier\tcanal\tPOLYGON ((17.999 59.00004,18.001 59.00004,18.001 59.00006,17.999 59.00006,17.999 59.00004))"
	pinObstacles(t, env, canal)
	if body := post(open(plans), order, 200); strings.Contains(body, `"zone":`) {
		t.Errorf("walk across water offered: %s", body)
	}
	pinObstacles(t, env)
	v3 := "stops-v3\t1\t" + clearSHA256 + "\n"
	pin("TURFGPS_STOP_EVIDENCE", v3+row)
	total(post(open(plans), order, 200), 8)
	const measurement = "measured-m\t12\tsurvey-8\n"
	const review = "borderline\t1\t0\t12\tsurvey-8\tvisit-8\n"
	for _, evidence := range []string{measurement, measurement + review} {
		pin("TURFGPS_STOP_EVIDENCE", v3+row+evidence)
		if body := post(open(plans), order, 200); strings.Contains(body, `"zone":`) || strings.Contains(body, "survey-8") || strings.Contains(body, "visit-8") {
			t.Fatalf("borderline walk disclosed or ranked: %s", body)
		}
	}
	pin("TURFGPS_STOP_EVIDENCE", v3+row+review)
	post(open(plans), order, 503)
	pin("TURFGPS_STOP_EVIDENCE", header+row)
	if body := post(h, order+`,"max_walk_metres":0`, 200); strings.Contains(body, `"zone":`) {
		t.Fatalf("ignored limit: %s", body)
	}
	env["TURFGPS_EXIT_AND_LOCK"] = "4s"
	after := total(post(open(plans), order, 200), 8)
	if after-before != time.Second || total(post(h, order, 200), 8) != before {
		t.Fatalf("timing settings not isolated: %s %s", before, after)
	}

	// A marked parking node vetoes even an independently reviewed service walk.
	v2 := "stops-v2\t1\t" + clearSHA256 + "\n"
	pin("TURFGPS_STOP_EVIDENCE", v2+row)
	total(post(open(plans), order, 200), 8)
	if body := post(open(markedService), order, 200); strings.Contains(body, `"zone":`) {
		t.Fatalf("service fallback at marked parking: %s", body)
	}

	pin("TURFGPS_STOP_EVIDENCE", v2+"8\t59.0001\t18\t1\t59\t18\tparking-walk\tparking-or-rest\tfield-27\t3\n")
	pinWalk("parking\tn\t3", 1)
	walk := open(parking)
	normal := total(post(walk, order, 200), 8)
	if body := post(open(markedParking), order, 200); strings.Contains(body, `"zone":`) {
		t.Fatalf("marked site parking offered: %s", body)
	}
	if body := post(walk, order+`,"max_walk_metres":0`, 200); strings.Contains(body, `"zone":`) {
		t.Fatalf("parking ignored walk limit: %s", body)
	}
	env[config.EnvWalkingMPS] = "2"
	// Both 12 m traversals should take six seconds less.
	if faster := total(post(open(parking), order, 200), 8); normal-faster != 12*time.Second {
		t.Fatalf("parking walk timing: %s at 1 m/s, %s at 2 m/s", normal, faster)
	}
	env[config.EnvWalkingMPS] = "1"
	pinWalk("service-road\tw\t1", 2)

	pin("TURFGPS_STOP_EVIDENCE", header+strings.Replace(row, "service-walk\troadside", "exclude\t-", 1))
	if body := post(open(plans), order, 200); strings.Contains(body, `"zone":`) {
		t.Fatalf("excluded stop returned: %s", body)
	}
	const direct = "7\t59\t18\t1\t59\t18\tservice-direct\troadside\tfield-27\n" +
		"ground\tclear\tclear\tconflicts-clear\tknown-surface\tcomplete-compatible\tprofile-2\n" +
		"way\t73\tarea:highway=service\tsurface=asphalt\n" +
		"1\t58.999\t17.999\n2\t59.001\t17.999\n3\t59.001\t18.001\n4\t58.999\t18.001\n1\t58.999\t17.999\n"
	// Keep the target, car, reviewed ground and routing identical. Only
	// the independent obstacle vectors and crossing evidence change.
	pinWalkAt("service-road\tw\t1", 2, "59.00008")
	directRange, err := planner.ParseDirectTolerance("10", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := planner.WithDirectTolerance(directRange)(near); err != nil {
		t.Fatal(err)
	}
	across := strings.Replace(direct, "7\t59\t18", "8\t59.00008\t18", 1)
	pin("TURFGPS_STOP_EVIDENCE", header+across)
	driveOnly := total(post(open(near), order, 200), 8)
	pinObstacles(t, env, canal)
	if body := post(open(near), order, 200); strings.Contains(body, `"zone":`) {
		t.Fatalf("clear review overrode canal: %s", body)
	}
	pinObstacles(t, env, canal, "crossing\tbridge-1\tcanal\t2\t59\t18\t59.00008\t18")
	if viaBridge := total(post(open(near), order, 200), 8); viaBridge-driveOnly != (4+2*12+5)*time.Second {
		t.Fatalf("expected exit, both 12 m traversals and re-entry, got %v over direct", viaBridge-driveOnly)
	}
	pinWalk("service-road\tw\t1", 2)
	pin("TURFGPS_STOP_EVIDENCE", header+row+direct)
	// The same canal leaves the direct stop on the near bank clear.
	pinObstacles(t, env, canal)
	total(post(open(plans), order, 200), 7)
	pinObstacles(t, env)
	// With both stops verified, changing only the rank changes the visit.
	capped = open(&limited)
	total(checkCap(capped, order), 7)
	total(checkCap(capped, walkFirst), 8)
	// Removing both walking files must withhold a walk without suppressing a
	// directly reachable zone with a complete independent ground review.
	for _, key := range []string{"TURFGPS_GROUND_SURVEY", "TURFGPS_WALK_CLEARANCE"} {
		delete(env, key+"_FILE")
		delete(env, key+"_SHA256")
	}
	if got := total(post(open(plans), order, 200), 7); got >= before {
		t.Fatalf("direct stop charged %v, walk %v", got, before)
	}
	pin("TURFGPS_OBSTACLES", "obstacles-v1\t2\t"+clearSHA256+"\t1\ncoverage\told\tPOLYGON ((17 58,19 58,19 60,17 60,17 58))\n")
	post(open(plans), order, 503)
	pinObstacles(t, env)
	env[config.EnvObstaclesSHA256] = strings.Repeat("0", 64)
	post(open(plans), order, 503)
	for _, key := range []string{config.EnvObstaclesSHA256, config.EnvObstaclesFile} {
		delete(env, key)
		if _, err := newLiveHandler(lookup, cfg, plans); err == nil {
			t.Fatalf("enabled without %s", key)
		}
	}
	for _, kind := range []string{"unknown", "barrier"} {
		pinObstacles(t, env, kind+"\tfence\tPOINT (18 59)")
		if body := post(open(plans), order, 200); strings.Contains(body, `"zone":`) {
			t.Errorf("direct stop offered despite %s: %s", kind, body)
		}
	}
	pinObstacles(t, env)
	pin("TURFGPS_STOP_EVIDENCE", strings.Replace(header, "\t1\t", "\t2\t", 1)+row)
	post(open(plans), order, 503)
	env["TURFGPS_STOP_EVIDENCE_SHA256"] = strings.Repeat("0", 64)
	post(open(plans), order, 503)
	delete(env, "TURFGPS_STOP_EVIDENCE_SHA256")
	if _, err := newLiveHandler(lookup, cfg, plans); err == nil {
		t.Fatal("accepted partial evidence")
	}
	delete(env, "TURFGPS_STOP_EVIDENCE_FILE")
	if _, err := newLiveHandler(lookup, cfg, plans); err == nil {
		t.Fatal("enabled without reviewed stops")
	}
	disabled, err := newRuntime(lookupOnly(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	post(disabled, order, 503)
}

func liveFixtureEnv() map[string]string {
	return map[string]string{
		config.EnvValhallaURL: "http://127.0.0.1:8002", config.EnvTileIdentityFile: "unused-in-startup",
		config.EnvZoneFeedMaxAge: "7m", config.EnvZoneFullSyncMaxAge: "31h",
		config.EnvAccessBarrierTolerance: "1", config.EnvAccessBarrierToleranceOrigin: "fixture",
		config.EnvEndTolerance: "1", config.EnvEndToleranceOrigin: "fixture",
		config.EnvCeilingMultiplier: "1", config.EnvCeilingMultiplierOrigin: "fixture",
		config.EnvDirectTolerance: "0", config.EnvDirectToleranceOrigin: "fixture",
		config.EnvPromotionCap: "2", config.EnvPromotionCapOrigin: "fixture",
		config.EnvCorridorFloor: "25", config.EnvCorridorCap: "50", config.EnvCorridorGrowth: "1", config.EnvCorridorOrigin: "fixture",
		config.EnvGradient: "0.1", config.EnvGradientOrigin: "fixture",
		config.EnvStoppingMaximum: "5", config.EnvStoppingOrigin: "fixture",
		"TURFGPS_EXIT_AND_LOCK": "3s", "TURFGPS_UNLOCK_AND_ENTER": "5s", "TURFGPS_CAR_TIMING_ORIGIN": "fixture",
		"TURFGPS_WALKING_MPS": "1", "TURFGPS_WALKING_CALIBRATION": "stone:0:1:1", "TURFGPS_WALKING_ORIGIN": "fixture",
		"TURFGPS_RANKING_WEIGHTS": "12,11,10,9,8,7,6,5,4,3,2", "TURFGPS_RANKING_ORDINARY": "1", "TURFGPS_RANKING_ORIGIN": "fixture",
	}
}

func pinLiveEvidence(t *testing.T, env map[string]string, key, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "evidence.tsv")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	env[key+"_FILE"] = path
	env[key+"_SHA256"] = fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
}
