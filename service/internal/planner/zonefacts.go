package planner

import (
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// ZoneFacts describes a selected capture on the current drive. Marginal
// times are independent removal costs and need not sum to the trip total.
type ZoneFacts struct {
	TakeoverPoints, PointsPerHour int16
	TypeID                        *int16
	AdditionalTime                *time.Duration
}

// Keep MapZone comparable for private review bindings. Only forStop
// selects records for display, never a pending reserve or a lookup target.
type zoneFacts struct {
	id                   int32
	name                 string
	point, stop          Point
	stopTime             time.Duration
	points, hourly, kind int16
	selected, timed      bool
	marginal             time.Duration
}

func freezeZoneFacts(z corridor.Zone) zoneFacts {
	if z.TakeoverPoints < 0 || z.PointsPerHour < 0 || (z.TypeID != nil && *z.TypeID <= 0) {
		return zoneFacts{}
	}
	f := zoneFacts{id: z.ID, points: z.TakeoverPoints, hourly: z.PointsPerHour}
	if z.TypeID != nil {
		f.kind = *z.TypeID
	}
	return f
}

// ReviewFacts returns independent copies of the optional fields.
func (z MapZone) ReviewFacts() (ZoneFacts, bool) {
	f := z.facts
	if !f.selected || z.ID <= 0 || f.id != z.ID || f.name != z.Name || f.point != z.Point || f.stop != z.Stop {
		return ZoneFacts{}, false
	}
	out := ZoneFacts{TakeoverPoints: f.points, PointsPerHour: f.hourly}
	if f.kind > 0 {
		out.TypeID = new(f.kind)
	}
	if f.timed {
		out.AdditionalTime = new(f.marginal)
	}
	return out, true
}

// Removing an interior capture leaves both the anchor and the complete
// retraced walk unchanged. At either end reprice with the surviving
// anchor and the last surviving profile, exactly as for a checked edit.
func (s Stop) recordPrefixMarginals(ids []int32, members map[int32]DetourCandidate, takeover time.Duration) {
	without := func(rest []int32) time.Duration {
		first := members[rest[0]]
		if len(rest) == 1 {
			return first.candidate.estimate.stop.Time
		}
		last := members[rest[len(rest)-1]]
		g := WalkingStop{anchor: first, zones: rest, walk: last.candidate.walk, prefix: true}
		d, err := g.priced(takeover)
		if err != nil {
			return -1
		}
		return d.candidate.estimate.stop.Time
	}
	costs := make([]time.Duration, len(ids))
	for i := range ids {
		remaining := s.Time - takeover
		switch i {
		case 0:
			remaining = without(ids[1:])
		case len(ids) - 1:
			remaining = without(ids[:i])
		}
		costs[i] = -1
		if remaining >= 0 && remaining <= s.Time {
			costs[i] = s.Time - remaining
		}
	}
	s.additional.marginals = costs
}
