package planner

import "slices"

// PrivateVisit indexes the checked leg, its shape vertex and its Marked
// entry, all zero-based. It conveys no permission to drive or stop.
type PrivateVisit struct{ Leg, Vertex, Mark int }

// PrivateVisits reports one proven private way per stop in presentation
// order (RD-109). A missing proof withholds the entire report.
func (a PresentedAlternative) PrivateVisits() ([]PrivateVisit, bool) {
	drive := a.Journey.ordinary
	if drive == nil || drive != a.Base.ordinary || len(a.Stops) == 0 || a.JourneyUpper != nil ||
		!a.Base.sameCheckedDrive(drive.route) || !a.Journey.sameCheckedDrive(drive.route) {
		return nil, false
	}
	stops := make([]Stop, len(a.Stops))
	seen := make(map[int32]bool, len(stops))
	for i, p := range a.Stops {
		s := p.Stop
		if s.verified == nil || s.network == nil || s.network.NodeID != 0 || len(s.network.JoinedWays) != 0 || len(s.network.admitted) != 0 ||
			s.additional != nil || p.ReserveUpperBound != 0 || s.Uncertainty.CoordinateBorderline ||
			s.Zone <= 0 || seen[s.Zone] || s.Time <= 0 || (s.access != AccessDirectRoad && s.access != AccessParkAndWalk) {
			return nil, false
		}
		seen[s.Zone] = true
		stops[i] = s
	}
	// Recheck identity, global vertex, visit order and the full partition
	// against the retained ordinary edges before indexing by a visit.
	if checkOnRoute(a.Journey, stops) != nil {
		return nil, false
	}
	visits := make([]PrivateVisit, len(stops))
	for i, s := range stops {
		v := s.verified.visit
		mark, ok := drive.route.Legs[v.leg].privateWayAt(v.vertex, s.network.WayID)
		if !ok {
			return nil, false
		}
		visits[i] = PrivateVisit{Leg: v.leg, Vertex: v.vertex, Mark: mark}
	}
	return visits, true
}

// Journey.same deliberately ignores warning evidence for cost comparisons.
func (j Journey) sameCheckedDrive(original Journey) bool {
	return j.same(original) && slices.EqualFunc(j.Legs, original.Legs, func(l, r Leg) bool {
		return l.Warned == r.Warned && l.areaFrom == r.areaFrom && l.areaTo == r.areaTo && slices.Equal(l.Marked, r.Marked)
	})
}

func (l Leg) privateWayAt(vertex int, way int64) (int, bool) {
	if vertex <= 0 || vertex >= len(l.Shape)-1 || way <= 0 {
		return 0, false
	}
	found := -1
	for i, m := range l.Marked {
		if vertex < m.From || vertex > m.To {
			continue
		}
		if found >= 0 || m.Kind != "way" || m.OSMType != "w" || m.OSMID != way || m.At != (Point{}) ||
			vertex == m.From || vertex == m.To {
			return 0, false
		}
		found = i
	}
	if found < 0 || l.Shape[vertex-1] == l.Shape[vertex] || l.Shape[vertex+1] == l.Shape[vertex] {
		return 0, false
	}

	// stretches joins consecutive edges. Require the complete occurrence
	// of this way, including both moving sides of the stop.
	m := l.Marked[found]
	start := 0
	for _, e := range l.Edges {
		end := start + len(e.Shape) - 1
		if start < m.To && end > m.From {
			if e.WayID != way || start < m.From || end > m.To {
				return 0, false
			}
		} else if (end == m.From || start == m.To) && e.WayID == way {
			return 0, false
		}
		start = end
	}
	return found, m.From >= 0 && m.To <= start
}
