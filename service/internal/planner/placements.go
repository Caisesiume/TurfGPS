package planner

import "errors"

// PlacedStop is an explicit driver placement, never a candidate reference.
// After counts preceding intermediate destinations. Ties follow request
// order. Confirmation belongs to the exact point, not to an offer or zone.
type PlacedStop struct {
	After             int
	At                Point
	AccessConfirmedAt *Point
}

var ErrPlacement = errors.New("a placed stop needs an ordered position and access confirmation at its point")

// requiredVisits merges two ordered sequences without turning a placement
// into an intermediate destination or changing the identity of a system
// stop at the same coordinates.
func (r Request) requiredVisits() (Journey, error) {
	var j Journey
	count := len(r.Intermediates) + len(r.PlacedStops) + 2
	j.Locations = make([]Point, 0, count)
	if len(r.PlacedStops) > 0 {
		j.placed = make([]bool, count)
	}
	j.Locations = append(j.Locations, r.Origin)
	next := 0
	for after := 0; after <= len(r.Intermediates); after++ {
		for next < len(r.PlacedStops) && r.PlacedStops[next].After == after {
			stop := r.PlacedStops[next]
			if stop.AccessConfirmedAt == nil || *stop.AccessConfirmedAt != stop.At {
				return Journey{}, ErrPlacement
			}
			j.placed[len(j.Locations)] = true
			j.Locations = append(j.Locations, stop.At)
			next++
		}
		if after < len(r.Intermediates) {
			j.Locations = append(j.Locations, r.Intermediates[after])
		}
	}
	if next != len(r.PlacedStops) {
		return Journey{}, ErrPlacement
	}
	j.Locations = append(j.Locations, r.Destination)
	return j, nil
}

// LocationEnd gives the role of this visit only. An offered stop is never
// looked up by point in the required visits.
func (j Journey) LocationEnd(i int) LegEnd {
	return LegEnd{At: j.Locations[i], EnteredByUser: true, UserStop: j.placed != nil && j.placed[i]}
}

// All visits to a directed pair share the final set of checked choices
// in GeneralRoutes. Apply the strongest gap checks to that shared set
// from the first lookup, even if a later visit is the placed one.
func (j Journey) sharedChecks() map[[2]Point]legEnds {
	checks := make(map[[2]Point]legEnds)
	for i := 1; i < len(j.Locations); i++ {
		pair := [2]Point{j.Locations[i-1], j.Locations[i]}
		ends := endsOf(j.LocationEnd(i-1), j.LocationEnd(i))
		prev := checks[pair]
		ends.fromUserStop = ends.fromUserStop || prev.fromUserStop
		ends.toUserStop = ends.toUserStop || prev.toUserStop
		checks[pair] = ends
	}
	return checks
}

func (l Leg) warnedShort(from, to LegEnd) bool {
	return l.Warned && ((from.UserStop && from.At != l.Shape[0]) || (to.UserStop && to.At != l.Shape[len(l.Shape)-1]))
}
