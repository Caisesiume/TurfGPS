package planner

import (
	"context"
	"errors"
	"math"
	"testing"
)

type parkingNoticeSource struct {
	clearAccess
	load       AccessLoad
	lookup     func(Point) (bool, error)
	rechecks   int
	recheckErr error
}

func (s *parkingNoticeSource) CurrentLoad(context.Context) (AccessLoad, error) {
	panic("notice repeated route load validation")
}
func (s *parkingNoticeSource) RestrictedParking(_ context.Context, p Point) (bool, AccessLoad, error) {
	load := s.load
	notice, err := s.lookup(p)
	return notice, load, err
}
func (s *parkingNoticeSource) NoticePublication(context.Context) (AccessLoad, error) {
	s.rechecks++
	return s.load, s.recheckErr
}

func TestStoppingNotice(t *testing.T) {
	at := Point{Latitude: 59, Longitude: 18}
	for _, tc := range []string{"inside", "outside", "reload", "digest", "stale pin", "pinned", "missing ID", "missing SHA", "recheck failure", "failure", "cancel", "invalid", "unavailable"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			source := &parkingNoticeSource{load: AccessLoad{ID: 1, SHA256: testExtract}}
			p := &Planner{markings: source}
			if tc == "unavailable" {
				p.markings = clearAccess{}
			}
			switch tc {
			case "stale pin", "pinned":
				p.publication = source.load
				if tc == "stale pin" {
					p.publication.ID++
				}
			case "missing ID":
				source.load.ID = 0
			case "missing SHA":
				source.load.SHA256 = ""
			case "recheck failure":
				source.recheckErr = errors.New("read failed")
			}
			point := at
			if tc == "invalid" {
				point.Longitude = math.NaN()
			}
			source.lookup = func(got Point) (bool, error) {
				if got != at {
					t.Fatal("lookup lost its location")
				}
				switch tc {
				case "reload":
					source.load.ID++
				case "digest":
					source.load.SHA256 = "other"
				case "failure":
					return false, errors.New("query failed")
				case "cancel":
					cancel()
				}
				return tc == "inside", nil
			}
			got, err := p.StoppingNotice(ctx, point)
			if (err == nil) != (tc == "inside" || tc == "outside" || tc == "pinned") || got != (tc == "inside") {
				t.Fatalf("notice=%v error=%v", got, err)
			}
			if err == nil && source.rechecks != 1 {
				t.Fatalf("identity reads=%d", source.rechecks)
			}
			if (tc == "reload" || tc == "digest" || tc == "stale pin") && !errors.Is(err, ErrExtractMismatch) {
				t.Fatalf("reload: %v", err)
			}
			if tc == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation: %v", err)
			}
		})
	}
}
