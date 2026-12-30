package planner

import "slices"

// Only discovery binds a priced walk to an exact car occurrence. A nearby
// snap or an unprofiled connector cannot supply a missing part of the proof.
func (b DetourBase) prefixEligible(d DetourCandidate) bool {
	c := d.candidate
	s := c.estimate.stop
	p := s.path
	site := GroundSite{Load: b.load, Stop: c.position, ZoneID: c.zone.ID, Target: Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}}
	return d.road == b.road && c.class == AccessParkAndWalk && !c.restricted &&
		s.routeVertex != nil && *s.routeVertex == c.routeIndex && s.At == c.position.At && s.network.matchesPosition(c.position) &&
		p != nil && p.site == site && p.matchesProfile(c.outbound)
}

func (p *checkedWalkPath) matchesProfile(profile []WalkSegment) bool {
	n := len(p.retraced)
	if n != len(profile) || !hasElevations(profile) || len(p.outbound) != n+1 || len(p.back) != n+1 ||
		p.outbound[0] != p.site.Stop.At || p.outbound[n] != p.site.Target {
		return false
	}
	for i, span := range p.retraced {
		if span.WayID <= 0 || span.From != p.outbound[i] || span.To != p.outbound[i+1] ||
			span.From != p.back[n-i] || span.To != p.back[n-i-1] {
			return false
		}
	}
	return true
}

// Both full profiles already passed access and retrace checks. Require the
// shared portion to agree exactly so appending the suffix reproduces the
// longer walk, including its measured grades and surfaces.
func checkedSuffix(from, to ClassifiedCandidate) []WalkSegment {
	a, b := from.estimate.stop, to.estimate.stop
	if from.routeIndex != to.routeIndex || from.position != to.position || from.identified != to.identified ||
		a.network.NodeID != b.network.NodeID || !slices.Equal(a.network.admitted, b.network.admitted) ||
		!slices.Equal(a.network.JoinedWays, b.network.JoinedWays) {
		return nil
	}
	n := len(from.outbound)
	if n >= len(to.outbound) || !slices.Equal(a.path.retraced, b.path.retraced[:n]) {
		return nil
	}
	for i, s := range from.outbound {
		t := to.outbound[i]
		if s.Metres != t.Metres || *s.RiseMetres != *t.RiseMetres || s.Surface != t.Surface {
			return nil
		}
	}
	return to.outbound[n:]
}
