package planner

import (
	"errors"
	"testing"
	"time"
)

func TestAccessEstimateRecordsConfidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		walk       *WalkComponents
		confidence string
	}{
		{"direct road", nil, " deployment/A "},
		{"park and walk", &WalkComponents{
			ExitAndLock: time.Second, RoundTrip: time.Minute, UnlockAndEnter: time.Second,
		}, "lokal nivå"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stop, err := PriceStop(Point{Latitude: 59, Longitude: 18}, 7, StopComponents{
				Slowdown: time.Second, Rejoin: time.Second, Buffer: time.Second,
				ParkAndWalk: tc.walk,
			}, nil, false)
			if err != nil {
				t.Fatal(err)
			}

			estimate, err := NewAccessEstimate(stop, tc.confidence)
			if err != nil || !estimate.valid() {
				t.Fatalf("NewAccessEstimate = %+v, %v", estimate, err)
			}
			if got := estimate.Confidence(); got != tc.confidence {
				t.Errorf("Confidence() = %q, want %q", got, tc.confidence)
			}

			copyOfStop := estimate.Stop()
			copyOfStop.At = Point{}
			if got := estimate.Stop(); got != stop || got == copyOfStop {
				t.Errorf("Stop() = %+v, want unchanged %+v", got, stop)
			}
		})
	}
}

func TestAccessEstimateRejectsIncompleteEstimates(t *testing.T) {
	t.Parallel()
	if (AccessEstimate{}).valid() {
		t.Error("zero estimate is valid")
	}

	stop := Stop{At: Point{Latitude: 59}, Zone: 7, Time: time.Minute}
	for _, level := range []string{"", " ", "\t\n\u00a0"} {
		if got, err := NewAccessEstimate(stop, level); err == nil || got != (AccessEstimate{}) {
			t.Errorf("confidence %q: got %+v, %v, want zero estimate and error", level, got, err)
		}
	}
	for _, duration := range []time.Duration{0, -time.Second} {
		stop.Time = duration
		if got, err := NewAccessEstimate(stop, "deployment/B"); !errors.Is(err, ErrUnpricedStop) || got != (AccessEstimate{}) {
			t.Errorf("duration %v: got %+v, %v, want zero estimate and ErrUnpricedStop", duration, got, err)
		}
	}
}
