package planner

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// Only the checked-prefix evaluator records this provenance. Keep the
// evidence providers, never request pricing or cached access decisions.
type prefixProof struct {
	original Stop
	member   Stop
	ids      []int32
	takeover time.Duration
	checks   AccessChecks
	frozen   ClassifiedCandidate
}

func bindPrefixes(priced []DetourCandidate, checks AccessChecks, takeover time.Duration) {
	evidence := AccessChecks{routeServices: true, routeWalks: true, Excluded: checks.Excluded, ground: checks.ground,
		coordinateScreen: checks.coordinateScreen, walkTerrain: checks.walkTerrain, approaches: checks.approaches,
		Walking: checks.Walking, Labels: checks.Labels}
	for i := range priced {
		d := &priced[i]
		original := d.candidate.estimate.stop
		ids := original.ZoneIDs()
		members := d.individuals
		if members == nil {
			members = priced[i : i+1]
		}
		for j := range members {
			c := members[j].candidate
			if !c.matchesReviewUse(ReviewReplacement) {
				continue
			}
			member := c.estimate.stop
			c.zone = c.Zone()
			c.outbound = copyWalk(c.outbound)
			s := &c.estimate.stop
			s.routeVertex = new(*s.routeVertex)
			car := *s.network
			car.admitted = slices.Clone(car.admitted)
			car.JoinedWays = slices.Clone(car.JoinedWays)
			s.network = &car
			if s.path != nil {
				p := *s.path
				p.outbound = slices.Clone(p.outbound)
				p.back = slices.Clone(p.back)
				p.retraced = slices.Clone(p.retraced)
				s.path = &p
			}
			members[j].prefix = &prefixProof{original: original, member: member, ids: ids, takeover: takeover, checks: evidence, frozen: c}
		}
		d.prefix = members[0].prefix
	}
}

// Check identity as well as value. A newly assembled stop with identical
// coordinates cannot substitute for one of the evaluated constituents.
func (r *reviewIndex) matchesPrefix(id int32, original Stop) bool {
	d := r.candidates[id]
	p := d.prefix
	if original.additional == nil || p == nil || p.original != original || r.prefixes[original.additional] != original ||
		!slices.Equal(p.ids, original.ZoneIDs()) || len(p.ids) != len(original.additional.paths) {
		return false
	}
	i := slices.Index(p.ids, id)
	return i >= 0 && original.additional.paths[i] == p.member.path && r.base.prefixEligible(d)
}

// Rediscover only this target on the original road. Classification repeats
// the exclusions, offer at the exact occurrence, routing and terrain checks.
// The non-walking component stays fixed at the original session price.
func (b DetourBase) replayPrefix(ctx context.Context, d DetourCandidate) error {
	proof := d.prefix
	c := proof.frozen
	checks := proof.checks
	checks.BasePrice = func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, class AccessClass) (Stop, error) {
		if z.ID != c.zone.ID || pos != c.position || class != c.class {
			return Stop{}, ErrReviewStale
		}
		return Stop{Zone: z.ID, At: pos.At, Time: c.estimate.stop.Time - c.walk.RoundTrip}, nil
	}
	road := *b.road
	road.Zones = []corridor.Zone{c.Zone()}
	b.road = &road
	fresh, err := b.ClassifyAccess(ctx, checks)
	if err != nil || len(fresh) != 1 || !reflect.DeepEqual(fresh[0].candidate, c) {
		return reviewFailure(ctx, err)
	}
	return nil
}

// A group can only lose members. Re-anchor at the first remaining visit
// and use the complete checked walk to the last remaining capture.
func (r *reviewIndex) prefixStop(ctx context.Context, ids []int32, original Stop) (Stop, error) {
	first := r.candidates[ids[0]]
	group := WalkingStop{anchor: first, zones: ids, prefix: true}
	var previous ClassifiedCandidate
	var paths []*checkedWalkPath
	for i, id := range ids {
		d := r.candidates[id]
		c := d.candidate
		if _, ok := r.priced(id); !ok || !r.matchesPrefix(id, original) || d.prefix.takeover != first.prefix.takeover {
			return Stop{}, ErrReviewStale
		}
		if i > 0 {
			if checkedSuffix(previous, c) == nil {
				return Stop{}, ErrReviewStale
			}
			allowed, err := first.candidate.canShare(ctx, c.Zone(), first.prefix.checks)
			if err != nil || !allowed {
				return Stop{}, reviewFailure(ctx, err)
			}
		}
		paths = append(paths, c.estimate.stop.path)
		previous = c
	}
	if len(ids) == 1 {
		return first.candidate.estimate.stop, nil
	}
	group.walk = previous.walk
	shared, err := group.priced(first.prefix.takeover)
	if err != nil {
		return Stop{}, err
	}
	s := shared.candidate.estimate.stop
	s.additional.paths = paths
	s.recordPrefixMarginals(ids, r.candidates, first.prefix.takeover)
	return s, nil
}

func (r *reviewIndex) reviewStops(ctx context.Context, ids []int32) ([]Stop, error) {
	stops := make([]Stop, 0, len(ids))
	seen := make(map[int32]bool, len(ids))
	for i := 0; i < len(ids); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := ids[i]
		var s Stop
		end := i + 1
		if original, grouped := r.terms.groups[id]; grouped {
			for end < len(ids) && r.terms.groups[ids[end]] == original {
				end++
			}
			var err error
			s, err = r.prefixStop(ctx, ids[i:end], original)
			if err != nil {
				return nil, err
			}
		} else {
			var ok bool
			s, ok = r.priced(id)
			if !ok {
				return nil, ErrReviewStale
			}
		}
		for _, member := range ids[i:end] {
			if member <= 0 || seen[member] {
				return nil, ErrReviewChange
			}
			seen[member] = true
		}
		stops = append(stops, s)
		i = end
	}
	slices.SortStableFunc(stops, compareReviewVisits)
	return stops, ctx.Err()
}
