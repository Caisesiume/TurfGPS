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
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestTerrainReport(t *testing.T) {
	in := reportInputs(t)
	plans := in.Planner
	in.Planner = nil
	in.Walks = nil
	in.Checks.Walking.Threshold = planner.GradientThreshold{}
	inputs := func(_ context.Context, _ planner.Request, load planner.AccessLoad, _ *elevation.Stops) (recommendationInputs, error) {
		if load.ID != 1 || load.SHA256 != clearSHA256 {
			t.Fatalf("unbound publication %v", load)
		}
		return in, nil
	}
	env := map[string]string{
		config.EnvGradient: "0.1", config.EnvGradientOrigin: "test",
		config.EnvUncertainBound: "1s", config.EnvUncertainBoundOrigin: "test",
	}
	pin := func(key, stringData string) {
		t.Helper()
		data := []byte(stringData)
		path := filepath.Join(t.TempDir(), "evidence.tsv")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		env[key+"_FILE"] = path
		env[key+"_SHA256"] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	open := func(provider reportProvider) http.Handler {
		t.Helper()
		h, err := newServiceHandler(lookupOnly(env), plans, nil, provider)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	post := func(h http.Handler, limit string, want int) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/recommendations", strings.NewReader(`{"origin":{"latitude":59,"longitude":17.99},"destination":{"latitude":59,"longitude":18.01},"additional_time_seconds":`+limit+`}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	check := func(h http.Handler, want int) {
		t.Helper()
		// 24 s walking, 24 s takeover at unknown rank, 5 s stop components.
		body := post(h, "53", want)
		if want != http.StatusOK {
			return
		}
		var report struct {
			Routes [][]struct {
				Zone    int32
				Notices []string
			}
		}
		if err := json.Unmarshal([]byte(body), &report); err != nil || len(report.Routes) != 1 || len(report.Routes[0]) != 1 {
			t.Fatalf("expected a single walking stop: %s", body)
		}
		stop := report.Routes[0][0]
		if stop.Zone != 8 || len(stop.Notices) != 1 || stop.Notices[0] != "We’re unsure whether you can stop here." {
			t.Fatalf("wrong stop or disclosure: %s", body)
		}
	}
	check(open(inputs), 503)
	pin("TURFGPS_GROUND_SURVEY", "ground-grade-v1\t1\t"+clearSHA256+"\tEGM2008\n2\t59\t18\t59.0001\t18\t10\t10\tfield-27\n")
	pin("TURFGPS_WALK_CLEARANCE", "terrain-clearance-v1\t1\t"+clearSHA256+"\nsite\t8\t59.0001\t18\t1\t59\t18\tservice-road\tw\t1\tnone\tyes\nout\tfield-A\tyes\tyes\tclear\tclear\t1\n2\t59\t18\t59.0001\t18\tstone\nback\tfield-B\tyes\tyes\tclear\tclear\t1\n2\t59.0001\t18\t59\t18\tstone\n")
	check(open(nil), 503)
	delete(env, config.EnvGradientOrigin)
	if _, err := newServiceHandler(lookupOnly(env), plans, nil, inputs); err == nil {
		t.Fatal("enabled reports without gradient calibration")
	}
	env[config.EnvGradientOrigin] = "test"
	h := open(inputs)
	check(h, 200)
	if body := post(h, "52.999999999", 200); strings.Contains(body, `"zone"`) {
		t.Fatalf("stop admitted one nanosecond over the ceiling: %s", body)
	}
	for _, key := range []string{"TURFGPS_WALK_CLEARANCE_FILE", "TURFGPS_GROUND_SURVEY_FILE"} {
		path := env[key]
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, 'x'), 0600); err != nil {
			t.Fatal(err)
		}
		check(h, 200) // Immutable verified bytes for this publication.
		check(open(inputs), 503)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// A trusted file from a different publication of these same map bytes
	// must not fall back to clearance alone.
	pin("TURFGPS_GROUND_SURVEY", "ground-grade-v1\t2\t"+clearSHA256+"\tEGM2008\n2\t59\t18\t59.0001\t18\t10\t10\tfield-27\n")
	check(open(inputs), 503)
	for _, bad := range []string{"", strings.Repeat("A", 64), "not-a-pin"} {
		env["TURFGPS_WALK_CLEARANCE_SHA256"] = bad
		if _, err := newServiceHandler(lookupOnly(env), nil, nil, nil); err == nil {
			t.Fatal("accepted malformed clearance configuration")
		}
	}
	delete(env, "TURFGPS_WALK_CLEARANCE_SHA256")
	if _, err := newServiceHandler(lookupOnly(env), nil, nil, nil); err == nil {
		t.Fatal("accepted partial clearance configuration")
	}
}

func TestTerrainRefresh(t *testing.T) {
	first := planner.AccessLoad{ID: 1, SHA256: clearSHA256}
	current := first
	var reads atomic.Int32
	snapshots := newEvidenceCache(func(load planner.AccessLoad) (*mapEvidence, error) {
		reads.Add(1)
		if load.ID == 3 {
			return nil, fmt.Errorf("file for %d unavailable", load.ID)
		}
		terrain, err := elevation.NewTerrain(load, nil, nil)
		return &mapEvidence{terrain: terrain}, err
	})
	verify := func(context.Context) error { return nil }
	var wg sync.WaitGroup
	results := make([]*mapEvidence, 20)
	for i := range results {
		wg.Go(func() {
			got, err := snapshots.open(t.Context(), first, verify)
			if err != nil {
				t.Error(err)
			}
			results[i] = got
		})
	}
	wg.Wait()
	for _, got := range results {
		if got == nil || got != results[0] || reads.Load() != 1 {
			t.Fatalf("expected one shared read, got %d", reads.Load())
		}
	}
	current.ID = 2
	changed := func(context.Context) error { return fmt.Errorf("current load moved during read") }
	if got, err := snapshots.open(t.Context(), current, changed); err == nil || got != nil {
		t.Fatal("cached obsolete publication")
	}
	if got, err := snapshots.open(t.Context(), current, verify); err != nil || got == nil || got == results[0] || reads.Load() != 3 {
		t.Fatalf("bad refresh %p, %v, %d reads", got, err, reads.Load())
	}
	current.ID = 3
	if got, err := snapshots.open(t.Context(), current, verify); err == nil || got != nil {
		t.Fatal("fell back after failed read")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := snapshots.open(ctx, first, verify); err == nil || got != nil || reads.Load() != 4 {
		t.Fatal("read after cancellation")
	}
}
