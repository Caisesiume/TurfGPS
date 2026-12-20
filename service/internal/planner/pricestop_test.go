package planner

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/ownership"
)

// Load the #23 session once, with synthetic lock durations unrelated to
// game timings. An absent rank is distinct from rank zero.
func stopPlayer(t *testing.T, rank string, blocktime int) *ownership.Player {
	t.Helper()

	if rank != "" {
		rank = `,"rank":` + rank
	}
	calls := 0
	p, err := ownership.LoadPlayer(t.Context(), func(context.Context, string) ([]byte, error) {
		calls++
		return fmt.Appendf(nil, `[{"id":7,"zones":[99],"blocktime":%d%s}]`, blocktime, rank), nil
	}, "rider")
	if err != nil || calls != 1 || !p.Holds(99) {
		t.Fatalf("LoadPlayer: player %v, calls %d, error %v", p, calls, err)
	}
	return p
}

// Both stops lie on the unchanged drive. Check the actual #8 charge as
// well as each price so a change at either boundary is visible.
func chargedStops(t *testing.T, blocktime int, lord bool) (direct, walk, charged time.Duration) {
	t.Helper()

	player := stopPlayer(t, "17", blocktime)
	isLord, err := ownership.RegionLord(t.Context(), func(context.Context) ([]byte, error) {
		if lord {
			return []byte(`[{"regionLord":{"id":7}}]`), nil
		}
		return []byte(`[{"regionLord":{"id":8}}]`), nil
	}, player.ID)
	if err != nil || isLord != lord {
		t.Fatalf("RegionLord = %v, %v, want %v", isLord, err, lord)
	}

	a, b := Point{Latitude: 51}, Point{Latitude: 52}
	base := Journey{Locations: []Point{a, b}, Legs: []Leg{{Shape: []Point{a, b}, Duration: time.Hour}}}
	alt := Alternative{Journey: base, Base: base}
	for i, c := range []StopComponents{
		{Slowdown: 11 * time.Second, Rejoin: 7 * time.Second, Buffer: 3 * time.Second},
		{Slowdown: 13 * time.Second, Rejoin: 9 * time.Second, Buffer: 2 * time.Second,
			ParkAndWalk: &WalkComponents{ExitAndLock: 4 * time.Second, RoundTrip: 83 * time.Second, UnlockAndEnter: 6 * time.Second}},
	} {
		at, zone := base.Locations[i], int32(i+1)
		s, err := PriceStop(at, zone, c, player, isLord)
		if err != nil || s.Zone != zone || s.At != at {
			t.Fatalf("PriceStop at %v for zone %d: %+v, %v", at, zone, s, err)
		}
		alt.Stops = append(alt.Stops, s)
	}

	charged, err = alt.AdditionalTime()
	if err != nil {
		t.Fatal(err)
	}
	return alt.Stops[0].Time, alt.Stops[1].Time, charged
}

// FR-027 AC1. Only blocktime changes between the two responses.
func TestBlocktimeDoesNotChangeStopTime(t *testing.T) {
	t.Parallel()
	for _, lord := range []bool{false, true} {
		d1, w1, c1 := chargedStops(t, 101, lord)
		d2, w2, c2 := chargedStops(t, 203, lord)
		if d1 != d2 || w1 != w2 || c1 != c2 {
			t.Fatalf("changing only blocktime changed direct/walk/charged from %v/%v/%v to %v/%v/%v", d1, w1, c1, d2, w2, c2)
		}
	}
}

// FR-027 AC2. Independent rank 17 examples (no bonus and one bonus)
// from https://wiki.turfgame.com/en/wiki/Ranks, checked 2026-12-20.
// Every zone is captured once. Even a fixed extra wait fails this check.
func TestEachStopChargesOnlyItsComponents(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lord    bool
		capture time.Duration
	}{{false, 26600 * time.Millisecond}, {true, 21600 * time.Millisecond}} {
		direct, walk, charged := chargedStops(t, 101, tc.lord)
		wantDirect := (11+7+3)*time.Second + tc.capture
		wantWalk := (13+4+83+6+9+2)*time.Second + tc.capture
		if direct != wantDirect || walk != wantWalk || charged != wantDirect+wantWalk {
			t.Fatalf("lord=%v direct/walk/charged = %v/%v/%v, want %v/%v/%v", tc.lord, direct, walk, charged, wantDirect, wantWalk, wantDirect+wantWalk)
		}
	}
}

func TestTakeoverRankBoundaries(t *testing.T) {
	t.Parallel()
	const top = len(baseTakeoverMS) - 1
	for rank, ms := range baseTakeoverMS {
		p := stopPlayer(t, fmt.Sprint(rank), 101)
		if got := takeoverTime(p, false); got != time.Duration(ms)*time.Millisecond {
			t.Fatalf("rank %d: got %v, want %dms", rank, got, ms)
		}
		if rank > 0 && ms-baseTakeoverMS[rank-1] != baseTakeoverMS[1]-baseTakeoverMS[0] {
			t.Fatalf("nonlinear takeover table at rank %d", rank)
		}
	}
	for rank := top + 1; rank <= 65; rank++ {
		p := stopPlayer(t, fmt.Sprint(rank), 101)
		if got, want := takeoverTime(p, true), time.Duration(baseTakeoverMS[top])*time.Millisecond-regionLordBonus; got != want {
			t.Fatalf("rank %d with lordship: got %v, want %v", rank, got, want)
		}
	}
	for _, rank := range []string{"", "null", "-1", "66", "1.5", `"bad"`} {
		p := stopPlayer(t, rank, 101)
		if got, want := takeoverTime(p, true), time.Duration(baseTakeoverMS[top/2])*time.Millisecond; got != want {
			t.Fatalf("unavailable rank %q: got %v, want %v without bonus", rank, got, want)
		}
	}
}

func TestPriceStopRejectsNegativeAndOverflowingComponents(t *testing.T) {
	t.Parallel()
	for _, c := range []StopComponents{
		{Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second,
			ParkAndWalk: &WalkComponents{ExitAndLock: time.Second, RoundTrip: -time.Second, UnlockAndEnter: time.Second}},
		{Slowdown: math.MaxInt64, Rejoin: time.Second, Buffer: time.Second},
	} {
		if _, err := PriceStop(Point{}, 1, c, nil, false); err == nil {
			t.Fatalf("accepted invalid stop components %+v", c)
		}
	}
}

func TestPriceStopRejectsMissingComponents(t *testing.T) {
	t.Parallel()
	player := stopPlayer(t, "17", 101)
	for _, model := range []string{"direct", "walk"} {
		c := StopComponents{Slowdown: 13 * time.Second, Rejoin: 9 * time.Second, Buffer: 2 * time.Second}
		parts := map[string]*time.Duration{
			"slowdown": &c.Slowdown, "rejoin": &c.Rejoin, "buffer": &c.Buffer,
		}
		if model == "walk" {
			w := &WalkComponents{ExitAndLock: 4 * time.Second, RoundTrip: 83 * time.Second, UnlockAndEnter: 6 * time.Second}
			c.ParkAndWalk = w
			parts["exit"] = &w.ExitAndLock
			parts["round_trip"] = &w.RoundTrip
			parts["reentry"] = &w.UnlockAndEnter
		}
		if _, err := PriceStop(Point{}, 1, c, player, false); err != nil {
			t.Fatalf("complete %s stop: %v", model, err)
		}

		for name, part := range parts {
			t.Run(model+"/"+name, func(t *testing.T) {
				saved := *part
				*part = 0
				stop, err := PriceStop(Point{}, 1, c, player, false)
				*part = saved
				if err == nil || stop != (Stop{}) {
					t.Fatalf("missing %s: got stop time %v, error %v, want no stop and an error", name, stop.Time, err)
				}
			})
		}
	}
}
