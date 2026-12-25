package planner

import (
	"context"
	"math/big"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func timingSpec(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func TestProposedStopTimings(t *testing.T) {
	t.Parallel()
	policy, max := roadFixture(t)
	spec := timingSpec(t)
	table, err := readManoeuvres(spec)
	if err != nil {
		t.Fatal(err)
	}
	const exit, entry = time.Second, time.Minute
	times, err := ProposedStopTimings(strings.ReplaceAll(spec, "\n", "\r\n"), policy, exit, entry, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	pos := StoppingPosition{DrivingWayID: 7}
	road := StoppingRoad{WayID: 7, ClassAdmitted: true, EstablishedLimitKPH: max, Manoeuvre: ParkingOrRest}
	check := func(want StopComponents) {
		t.Helper()
		direct, err := times(t.Context(), corridor.Zone{ID: 7}, pos, road, AccessDirectRoad)
		if err != nil || direct != want || direct.Buffer <= 0 || direct.ParkAndWalk != nil {
			t.Fatalf("%+v direct %+v want %+v (%v)", road, direct, want, err)
		}
		walk, err := times(t.Context(), corridor.Zone{ID: 7}, pos, road, AccessParkAndWalk)
		if err != nil || walk.ParkAndWalk == nil || *walk.ParkAndWalk != (WalkComponents{ExitAndLock: exit, UnlockAndEnter: entry}) {
			t.Fatalf("%+v walk %+v (%v)", road, walk, err)
		}
		walk.ParkAndWalk = nil
		if walk != direct {
			t.Fatalf("manoeuvre changed for walking stop %+v", road)
		}
	}
	check(table.parking)
	road.Manoeuvre = ViaIntersection
	check(table.intersection)
	road.Manoeuvre = Roadside
	previous := new(big.Rat)
	for _, row := range table.roadside {
		road.EstablishedLimitKPH = new(big.Rat).Add(previous, big.NewRat(1, 100)).FloatString(2)
		check(row.stop)
		road.EstablishedLimitKPH = row.upTo.FloatString(0)
		check(row.stop)
		previous = row.upTo
	}
}

func TestReleaseTimingChanges(t *testing.T) {
	t.Parallel()
	spec := timingSpec(t)
	edit := regexp.MustCompile("(?m)^.[ ]Parking area or rest area .*?$")
	spec = edit.ReplaceAllString(spec, "| Parking area or rest area | 113 s | 117 s |")
	spec = regexp.MustCompile("[0-9]+-second buffer").ReplaceAllString(spec, "119-second buffer")
	table, err := readManoeuvres(spec)
	want := StopComponents{Slowdown: 113 * time.Second, Rejoin: 117 * time.Second, Buffer: 119 * time.Second}
	if err != nil || table.parking != want {
		t.Fatalf("release override %+v, %v", table.parking, err)
	}
}

func TestProposedStopTimingsRefuseMissingEvidence(t *testing.T) {
	t.Parallel()
	policy, max := roadFixture(t)
	spec := timingSpec(t)
	times, err := ProposedStopTimings(spec, policy, time.Second, time.Second, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	road := StoppingRoad{WayID: 7, ClassAdmitted: true, EstablishedLimitKPH: max, Manoeuvre: ParkingOrRest}
	reject := func(ctx context.Context, r StoppingRoad, class AccessClass) {
		t.Helper()
		if _, err := times(ctx, corridor.Zone{ID: 7}, StoppingPosition{DrivingWayID: 7}, r, class); err == nil {
			t.Fatalf("accepted %+v class %v", r, class)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reject(ctx, road, AccessDirectRoad)
	reject(t.Context(), road, AccessUncertain)
	for _, change := range []func(*StoppingRoad){
		func(r *StoppingRoad) { r.WayID++ },
		func(r *StoppingRoad) { r.ClassAdmitted = false },
		func(r *StoppingRoad) { r.EstablishedLimitKPH = "" },
		func(r *StoppingRoad) { r.EstablishedLimitKPH = max + " mph" },
		func(r *StoppingRoad) {
			r.EstablishedLimitKPH = new(big.Rat).Add(positiveDecimal(max), big.NewRat(1, 1)).FloatString(2)
		},
		func(r *StoppingRoad) { r.Manoeuvre = 0 },
	} {
		r := road
		change(&r)
		reject(t.Context(), r, AccessParkAndWalk)
	}
	for _, tc := range []struct {
		p           StoppingRoadPolicy
		exit, entry time.Duration
		origin      string
	}{
		{StoppingRoadPolicy{}, 1, 1, "fixture"}, {policy, 0, 1, "fixture"}, {policy, 1, -1, "fixture"}, {policy, 1, 1, " "},
	} {
		if _, err := ProposedStopTimings(spec, tc.p, tc.exit, tc.entry, tc.origin); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
	for _, bad := range []string{spec + spec, "", strings.ReplaceAll(spec, "A further **", "Missing "), strings.ReplaceAll(spec, "Parking area or rest area", "Unknown"), strings.ReplaceAll(spec, "Regional roadside,", "Missing,")} {
		if _, err := readManoeuvres(bad); err == nil {
			t.Fatal("accepted invalid table")
		}
	}
}
