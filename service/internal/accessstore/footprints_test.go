package accessstore

import (
	"math"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestParkingFootprintClip(t *testing.T) {
	// Two interiors separated by a hole, with a partial span in either direction.
	for _, tc := range []struct {
		from, to, lo, hi, wantFrom, wantTo float64
		boundary, reject                   bool
	}{
		{.2, .8, .1, .4, .2, .4, false, false},
		{.2, .8, .6, .9, .6, .8, false, false},
		{.8, .2, .6, .9, .8, .6, false, false},
		{.8, .2, .1, .4, .4, .2, false, false},
		{.4, .6, .1, .4, 0, 0, false, false},
		{.4, .6, .6, .9, 0, 0, true, false},
		{.8, .2, .5, .9, 0, 0, true, true},
		{.2, .8, .1, .3, 0, 0, true, true},
	} {
		s := planner.SourceSpan{From: tc.from, To: tc.to}
		part, ok, err := clipParkingPart(3, s, tc.lo, tc.hi, tc.boundary)
		if (err != nil) != tc.reject || ok != (tc.wantFrom != tc.wantTo) || ok && part != (ParkingPart{3, tc.wantFrom, tc.wantTo}) {
			t.Errorf("%+v got %+v, %v, %v", tc, part, ok, err)
		}
	}
}

func TestParkingFootprintInvalidEvidence(t *testing.T) {
	good := planner.SourceSpan{WayID: 7, A: 1, B: 2, To: 1}
	if !validParkingSpan(good) {
		t.Fatal("valid span rejected")
	}
	for _, change := range []func(*planner.SourceSpan){
		func(s *planner.SourceSpan) { s.WayID = 0 },
		func(s *planner.SourceSpan) { s.Segment = -1 },
		func(s *planner.SourceSpan) { s.Segment = math.MaxInt32 },
		func(s *planner.SourceSpan) { s.A = 0 },
		func(s *planner.SourceSpan) { s.B = s.A },
		func(s *planner.SourceSpan) { s.To = 0 },
		func(s *planner.SourceSpan) { s.From = math.NaN() },
		func(s *planner.SourceSpan) { s.To = math.Inf(1) },
		func(s *planner.SourceSpan) { s.From = -.1 },
		func(s *planner.SourceSpan) { s.To = 1.1 },
	} {
		s := good
		change(&s)
		if validParkingSpan(s) {
			t.Errorf("accepted %+v", s)
		}
	}
}
