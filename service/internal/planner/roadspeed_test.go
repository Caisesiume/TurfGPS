package planner

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestOSMWayLimits(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"40": "40", "30 mph": "48.28032", "60 mph": "96.56064", "20.50 km/h": "20.5", "10 knots": "18.52",
		"30.0001 mph": "48.2804809344", "0.1 knots": "0.1852", "50.000000000000001": "50.000000000000001",
	} {
		if got := wayLimit(map[string]string{"maxspeed": raw}); got != want {
			t.Errorf("%q => %q want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"", "none", "walk", "variable", "signals", "DE:urban", "GB:national", "zone:30", "0", "-1", "1e2", "30 mph;60 mph", "30 xyz", "1/2", "NaN", "50 mph extra", "30 "} {
		if got := wayLimit(map[string]string{"maxspeed": raw}); got != "" {
			t.Errorf("%q => %q", raw, got)
		}
	}
	for _, tc := range []struct {
		tags map[string]string
		want string
	}{
		{nil, ""},
		{map[string]string{"maxspeed:type": "GB:nsl_single"}, ""},
		{map[string]string{"maxspeed:type": "sign", "maxspeed": "40"}, "40"},
		{map[string]string{"maxspeed:forward": "45"}, ""},
		{map[string]string{"maxspeed:forward": "45", "maxspeed:backward": "30 mph"}, "48.28032"},
		{map[string]string{"maxspeed": "60 mph", "maxspeed:forward": "50"}, "96.56064"},
		{map[string]string{"maxspeed": "50", "maxspeed:backward": "60 mph"}, "96.56064"},
	} {
		if got := wayLimit(tc.tags); got != tc.want {
			t.Errorf("%v => %q want %q", tc.tags, got, tc.want)
		}
	}
	for _, key := range []string{"forward", "backward", "conditional", "motorcar", "lanes:forward", "variable", "unknown"} {
		if got := wayLimit(map[string]string{"maxspeed": "30", "maxspeed:" + key: "none"}); got != "" {
			t.Errorf("dropped %s", key)
		}
	}
}

func TestOSMSpeedExactMaximum(t *testing.T) {
	t.Parallel()
	policy, err := ParseStoppingRoadPolicy("48.28032", "boundary fixture", timingSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{"30 mph": true, "30.000000000001 mph": false, "29.999999999999 mph": true} {
		road := StoppingRoadFromWay(osmpbf.Way{ID: 1, Tags: map[string]string{"highway": "residential", "maxspeed": raw}}, Roadside)
		if policy.admits(road) != want {
			t.Errorf("%q resolved to %q", raw, road.EstablishedLimitKPH)
		}
	}
}

func TestOSMSpeedBeforePricing(t *testing.T) {
	t.Parallel()
	policy, _ := roadFixture(t)
	times, err := ProposedStopTimings(timingSpec(t), policy, time.Second, time.Second, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		tags  map[string]string
		admit bool
	}{
		{"urban", map[string]string{"maxspeed": "30 mph"}, true},
		{"rural", map[string]string{"maxspeed": "60 mph"}, false},
		{"other direction", map[string]string{"maxspeed": "30 mph", "maxspeed:forward": "60 mph"}, false},
		{"condition", map[string]string{"maxspeed": "30 mph", "maxspeed:conditional": "60 mph @ (wet)"}, false},
		{"refused class", map[string]string{"maxspeed": "30 mph"}, false},
		{"wrong way", map[string]string{"maxspeed": "30 mph"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, checks := chainFixture(t, 1)
			checks.road = func(_ context.Context, pos StoppingPosition) (StoppingRoad, error) {
				way := osmpbf.Way{ID: pos.DrivingWayID, Tags: tc.tags}
				way.Tags["highway"] = "residential"
				if tc.name == "refused class" {
					way.Tags["highway"] = "trunk_link"
				}
				if tc.name == "wrong way" {
					way.ID++
				}
				return StoppingRoadFromWay(way, Roadside), nil
			}
			priced := false
			evaluate := WalkingRecommendations(checks, func(_ context.Context, a, z corridor.Zone) (WalkingLeg, error) { return verifiedLink(a, z), nil },
				func(ctx context.Context, z corridor.Zone, pos StoppingPosition, r StoppingRoad, class AccessClass) (StopComponents, error) {
					if priced || !tc.admit || r.EstablishedLimitKPH != "48.28032" || r.Manoeuvre != Roadside {
						t.Fatalf("unexpected pricing %+v", r)
					}
					priced = true
					return times(ctx, z, pos, r, class)
				}, nil, false)
			candidates, err := evaluate(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			stops, err := b.admittedStops(candidates)
			if err != nil || priced != tc.admit || (len(stops) == 1) != tc.admit {
				t.Fatalf("priced %v, stops %+v, %v", priced, stops, err)
			}
		})
	}
}

type speedSample struct{ mph, symbolic, numeric, trunks, ramps, admitted, forbidden int }

func (*speedSample) Header(osmpbf.Header) error     { return nil }
func (*speedSample) Node(osmpbf.Node) error         { return nil }
func (*speedSample) Relation(osmpbf.Relation) error { return nil }
func (s *speedSample) Way(w osmpbf.Way) error {
	if w.ID >= 9e18 || w.Tags["highway"] == "" {
		return nil
	}
	r := StoppingRoadFromWay(w, 0)
	switch w.Tags["highway"] {
	case "trunk", "trunk_link":
		if r.ClassAdmitted {
			s.forbidden++
		}
		if w.Tags["highway"] == "trunk" {
			s.trunks++
		} else {
			s.ramps++
		}
	case "residential", "service":
		if r.ClassAdmitted && r.EstablishedLimitKPH != "" {
			s.admitted++
		}
	}
	if r.EstablishedLimitKPH != "" {
		s.numeric++
	}
	switch w.Tags["maxspeed"] {
	case "20 mph":
		if r.EstablishedLimitKPH == "32.18688" {
			s.mph++
		}
	case "walk":
		if r.EstablishedLimitKPH == "" {
			s.symbolic++
		}
	}
	return nil
}
func TestOSMSpeedExtract(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../valhalla/testdata/goteborg-inom-vallgraven.osm.pbf")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	var s speedSample
	if err := osmpbf.Read(f, &s); err != nil {
		t.Fatal(err)
	}
	if s.mph == 0 || s.symbolic == 0 || s.numeric <= s.mph || s.trunks == 0 || s.ramps == 0 || s.forbidden != 0 || s.admitted == 0 {
		t.Fatalf("missing fixture evidence %+v", s)
	}
	t.Logf("Göteborg numeric %d incl. %d converted mph, %d unresolved walk", s.numeric, s.mph, s.symbolic)
	t.Logf("Class refused %d trunks and %d ramps, %d ordinary ways with class and speed evidence", s.trunks, s.ramps, s.admitted)
}
