package planner

import "slices"

// PrivateVisit indexes the checked leg and its shape vertex. Mark indexes
// Marked on a warned leg, or is -1 for a proved clean visit. Neither
// result grants permission to drive or stop.
type PrivateVisit struct{ Leg, Vertex, Mark int }

// PrivateVisits reports one result per presented stop (RD-109). A missing
// proof for any capture withholds the entire report.
func (a PresentedAlternative) PrivateVisits() ([]PrivateVisit, bool) {
	drive := a.Journey.ordinary
	if drive == nil || drive != a.Base.ordinary || drive.load.ID <= 0 || drive.load.SHA256 == "" ||
		(len(a.Stops) == 0 && a.privateProof == nil) || (a.JourneyUpper != nil) != (a.privateReserve != nil) || len(drive.route.Locations) != len(drive.route.Legs)+1 ||
		!a.Base.sameCheckedDrive(drive.route) || !a.Journey.sameCheckedDrive(drive.route) {
		return nil, false
	}
	warned := false
	for _, l := range drive.route.Legs {
		if l.Warned != (len(l.Marked) > 0) {
			return nil, false
		}
		warned = warned || l.Warned
	}
	if !warned {
		return nil, false
	}

	r := a.review
	if a.privateProof != nil {
		r = a.privateProof
	}
	if r != nil && (r.base.road == nil || r.base.load != drive.load || r.base.road.Route.ordinary != drive ||
		!r.base.road.Route.sameCheckedDrive(drive.route)) {
		return nil, false
	}
	seen := make(map[int32]bool)
	var members []Stop
	visits := make([]PrivateVisit, len(a.Stops))
	previous := -1
	sawReserve := false
	for i, p := range a.Stops {
		s := p.Stop
		reserve := p.ReserveUpperBound != 0
		if s.routeVertex == nil || !s.network.singleWay() || (!reserve && !s.reportableVisit()) || *s.routeVertex <= previous {
			return nil, false
		}
		previous = *s.routeVertex
		v, ok := drive.visitAccess(s)
		if !ok {
			return nil, false
		}
		ids := s.ZoneIDs()
		for _, id := range ids {
			if id <= 0 || seen[id] || (r != nil && r.shown[id] != 1) {
				return nil, false
			}
			seen[id] = true
		}
		if reserve {
			if sawReserve || !a.matchesPrivateReserve(p, v) {
				return nil, false
			}
			sawReserve = true
			members = append(members, s)
		} else if s.verified != nil && s.additional == nil && r == nil {
			members = append(members, s)
		} else {
			checked, ok := r.visitMembers(s, ids)
			if !ok {
				return nil, false
			}
			members = append(members, checked...)
		}
		visits[i] = v
	}
	if sawReserve != (a.privateReserve != nil) {
		return nil, false
	}
	// Recheck every individual network correlation and warnedVisit against
	// the exact global occurrence, in the order of the presented captures.
	if (r != nil && len(seen) != len(r.shown)) || checkOnRoute(a.Journey, members) != nil {
		return nil, false
	}
	return visits, true
}

// Discovery counts both copies of a waypoint. Resolve its global index
// without searching by coordinate, which may occur on several legs.
func (drive *warnedDrive) visitAccess(s Stop) (PrivateVisit, bool) {
	vertex := *s.routeVertex
	for i, l := range drive.route.Legs {
		if vertex >= len(l.Shape) {
			vertex -= len(l.Shape)
			continue
		}
		if vertex <= 0 || vertex >= len(l.Shape)-1 || l.Shape[vertex] != s.At || l.Shape[vertex-1] == s.At || l.Shape[vertex+1] == s.At {
			return PrivateVisit{}, false
		}
		if l.Warned {
			mark, ok := l.privateWayAt(vertex, s.network.WayID)
			return PrivateVisit{Leg: i, Vertex: vertex, Mark: mark}, ok && s.verified != nil
		}
		// checkOnRoute partitions warned edges. Check the retained clean
		// geometry too, independently of the displayed copies.
		partition := visitPartition{edges: l.Edges, shape: l.Shape}
		if s.verified != nil || !partition.through(vertex) || !partition.through(len(l.Shape)-1) || len(partition.edges) != 0 {
			return PrivateVisit{}, false
		}
		return PrivateVisit{Leg: i, Vertex: vertex, Mark: -1}, true
	}
	return PrivateVisit{}, false
}

func (n *DrivingStop) singleWay() bool {
	return n != nil && n.NodeID == 0 && len(n.JoinedWays) == 0 && len(n.admitted) == 0
}

func (s Stop) reportableVisit() bool {
	return s.routeVertex != nil && s.network.singleWay() &&
		s.Time > 0 && !s.Uncertainty.CoordinateBorderline && (s.access == AccessDirectRoad || s.access == AccessParkAndWalk)
}

// Clean stops have no warnedVisit. Use the private classification index
// retained before presentation. For a group require the original evaluated
// prefix and each frozen, individually priced walk, without replaying it.
func (r *reviewIndex) visitMembers(s Stop, ids []int32) ([]Stop, bool) {
	if r == nil || (s.additional != nil && len(ids) < 2) {
		return nil, false
	}
	original := s
	if s.additional != nil {
		if len(s.additional.paths) != len(ids) {
			return nil, false
		}
		if r.rebuilt != nil {
			var ok bool
			original, ok = r.rebuilt[s]
			if !ok {
				return nil, false
			}
		}
	}
	members := make([]Stop, len(ids))
	var previous ClassifiedCandidate
	for i, id := range ids {
		m, ok := r.priced(id)
		if !ok || !m.reportableVisit() || *m.routeVertex != *s.routeVertex ||
			(m.verified == nil) != (s.verified == nil) {
			return nil, false
		}
		d := r.candidates[id]
		if s.additional == nil {
			if m != s || (m.verified == nil && m.access == AccessParkAndWalk && !r.base.prefixEligible(d)) {
				return nil, false
			}
		} else {
			if !r.matchesPrefix(id, original) || s.additional.paths[i] != m.path || (i > 0 && checkedSuffix(previous, d.candidate) == nil) {
				return nil, false
			}
			previous = d.candidate
		}
		members[i] = m
	}
	return members, true
}

// Journey.same deliberately ignores warning evidence for cost comparisons.
func (j Journey) sameCheckedDrive(original Journey) bool {
	return j.same(original) && slices.EqualFunc(j.Legs, original.Legs, func(l, r Leg) bool {
		return l.Warned == r.Warned && l.areaFrom == r.areaFrom && l.areaTo == r.areaTo && slices.Equal(l.Marked, r.Marked)
	})
}

func (l Leg) privateWayAt(vertex int, way int64) (int, bool) {
	if way <= 0 {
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
	if found < 0 {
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
