package config

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func timingFixture(t *testing.T) (map[string]string, *planner.StoppingRoadPolicy) {
	t.Helper()
	t.Chdir("../../..")
	policy, err := LoadStoppingMaximum(env(map[string]string{EnvStoppingMaximum: "1", EnvStoppingOrigin: "fixture"}))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		EnvExitAndLock: "3s", EnvUnlockAndEnter: "5s", EnvCarTimingOrigin: "fixture",
		EnvWalkingMPS: "2", EnvWalkingOrigin: "fixture",
		EnvWalkingCalibration: "asphalt:0:1:1;asphalt:0.1:0.8:0.5;asphalt:0.2:0.4:0.25;gravel:0:0.6:0.6",
	}, policy
}

func TestRecommendationTimingStartup(t *testing.T) {
	if got, err := LoadRecommendationTiming(env(nil), nil); err != nil || got != nil {
		t.Fatalf("unset: %v %v", got, err)
	}
	settings, policy := timingFixture(t)
	reject := func(p *planner.StoppingRoadPolicy, reason string) {
		t.Helper()
		if got, err := LoadRecommendationTiming(env(settings), p); err == nil || got != nil {
			t.Errorf("accepted %s", reason)
		}
	}
	reject(nil, "missing policy")
	reject(&planner.StoppingRoadPolicy{}, "empty policy")
	for key, raw := range settings {
		settings[key] = "  "
		reject(policy, "blank "+key)
		delete(settings, key)
		reject(policy, "missing "+key)
		settings[key] = raw
	}
	for key, cases := range map[string][]string{
		EnvExitAndLock: {"0s", "-1s", "1"}, EnvUnlockAndEnter: {"0", "-1s", "bad"},
		EnvWalkingMPS: {"0", "-1", "NaN", "+Inf", "1e309"},
		EnvWalkingCalibration: {
			"unknown:0:1:1", "mixed:0:1:1", ":0:1:1", "*:0:1:1", "asphalt:0:1:2",
			"a:0.1:1:1", "a:0:1:1;b:0.1:1:1", "a:0:1:1;a:0:1:1", "a:0:1:1;a:0.2:1:1;a:0.1:1:1",
			"a:0:1:1;a:0.1:1", "a:0:1:1;a:0.1:0:1", "a:0:1:1;a:0.1:1:-1",
			"a:0:1:1;a:NaN:1:1", "a:0:1:1;a:+Inf:1:1", "a:0:1:1;a:0.1:1:NaN", "a:0:1:1;a:0.1:1e308:1",
		},
	} {
		old := settings[key]
		for _, bad := range cases {
			settings[key] = bad
			reject(policy, key+"="+bad)
		}
		settings[key] = old
	}
	t.Chdir(t.TempDir())
	reject(policy, "missing release document")
	if err := os.Mkdir("docs", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("docs/CalculationSpecification.md", []byte("no proposals"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(policy, "missing proposals")
}

func TestRecommendationTimingWalking(t *testing.T) {
	settings, policy := timingFixture(t)
	got, err := LoadRecommendationTiming(env(settings), policy)
	if err != nil {
		t.Fatal(err)
	}
	model := got.Walking
	if model.ConfiguredMPS != 2 {
		t.Fatal(model.ConfiguredMPS)
	}
	for _, tc := range []struct {
		surface     string
		grade, want float64
	}{
		{"asphalt", 0, 2}, {"asphalt", 0.05, 1}, {"asphalt", -0.05, 1.6}, {"asphalt", 0.1, 1}, {"asphalt", -0.1, 1.6},
		{"asphalt", math.Nextafter(0.1, 1), 0.5}, {"asphalt", -0.2, 0.8}, {"gravel", 0, 1.2},
		{"gravel", 0.01, 0}, {"gravel", -0.01, 0}, {"asphalt", 0.21, 0}, {"asphalt", -0.21, 0}, {"asphalt", math.NaN(), 0},
		{"unknown", 0, 0}, {"mixed", 0, 0}, {"", 0, 0}, {"sand", 0, 0}, {"Asphalt", 0, 0},
	} {
		if v := model.SegmentMPS(model.ConfiguredMPS, tc.grade, tc.surface); v != tc.want {
			t.Errorf("%+v: got %g", tc, v)
		}
	}
	if model.SegmentMPS(4, 0.05, "asphalt") != 2 {
		t.Error("ignored session speed")
	}
	// The uphill speed underflows at this session speed. Neither direction is usable.
	for _, grade := range []float64{-0.05, 0.05} {
		if model.SegmentMPS(math.SmallestNonzeroFloat64, grade, "asphalt") != 0 {
			t.Errorf("priced one direction at grade %g", grade)
		}
	}
}

func TestRecommendationTimingPrices(t *testing.T) {
	settings, policy := timingFixture(t)
	const path = "docs/CalculationSpecification.md"
	spec, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, edited := range []bool{false, true} {
		if edited {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("docs", 0755); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(spec), "\n")
			for i, line := range lines {
				if strings.HasPrefix(line, "| Parking area or rest area |") {
					lines[i] = "| Parking area or rest area | 113 s | 117 s |"
				}
			}
			if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := LoadRecommendationTiming(env(settings), policy)
		if err != nil {
			t.Fatal(err)
		}
		pos := planner.StoppingPosition{DrivingWayID: 7}
		road := planner.StoppingRoad{WayID: 7, ClassAdmitted: true, EstablishedLimitKPH: "1", Manoeuvre: planner.ParkingOrRest}
		price := func(class planner.AccessClass) planner.StopComponents {
			t.Helper()
			c, err := got.Timings(t.Context(), corridor.Zone{ID: 7}, pos, road, class)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		direct := price(planner.AccessDirectRoad)
		walk := price(planner.AccessParkAndWalk)
		if direct.ParkAndWalk != nil || walk.ParkAndWalk == nil || *walk.ParkAndWalk != (planner.WalkComponents{ExitAndLock: 3 * time.Second, UnlockAndEnter: 5 * time.Second}) {
			t.Fatalf("direct %+v walk %+v", direct, walk)
		}
		walk.ParkAndWalk = nil
		if walk != direct || direct.Buffer <= 0 || edited && (direct.Slowdown != 113*time.Second || direct.Rejoin != 117*time.Second) {
			t.Fatalf("release pricing %+v", direct)
		}
	}
}
