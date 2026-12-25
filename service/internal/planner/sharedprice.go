package planner

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/ownership"
)

// StopTimings supplies the configured non-walking components. For a walking
// stop include car exit and re-entry and leave RoundTrip unset.
type StopTimings func(context.Context, corridor.Zone, StoppingPosition, AccessClass) (StopComponents, error)

// WalkingRecommendations binds pricing to one session for use as the
// evaluator of PresentRecommendations. This supplies AccessChecks.BasePrice
// so the first and all additional captures use the same takeover time.
func WalkingRecommendations(checks AccessChecks, between ValidateBetween, timings StopTimings, player *ownership.Player, regionLord bool) EvaluatePromoted {
	takeover := takeoverTime(player, regionLord)
	checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, class AccessClass) (Stop, error) {
		c, err := timings(ctx, z, pos, class)
		if err != nil {
			return Stop{}, err
		}
		if (class == AccessParkAndWalk) != (c.ParkAndWalk != nil) {
			return Stop{}, errors.New("stop timings do not match access")
		}
		return priceComponents(pos.At, z.ID, c, takeover, true)
	}
	return func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		if between == nil || timings == nil {
			return nil, errors.New("missing walk validator or stop timings")
		}
		candidates, err := b.ClassifyAccess(ctx, checks)
		if err != nil {
			return nil, err
		}
		ordered := slices.Clone(candidates)
		nearestFirst(ordered)
		groups, err := b.groupWalks(ctx, checks, between, ordered)
		if err != nil {
			return nil, err
		}
		return priceGroups(ctx, candidates, groups, takeover)
	}
}

// At a common parking position, try the shorter routed approaches first.
// An intermediate capture still needs an independently validated next leg.
func nearestFirst(candidates []DetourCandidate) {
	for i, d := range candidates {
		c := d.Candidate()
		if c.class != AccessParkAndWalk {
			continue
		}
		for j := i + 1; j < len(candidates); j++ {
			other := candidates[j].Candidate()
			if other.class == AccessParkAndWalk && other.position == c.position && other.walk.OutboundMetres < candidates[i].candidate.walk.OutboundMetres {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}
}

// Keep the original visit order for the remaining parking positions.
// A circuitous connection need not be cheaper than independent walks.
func priceGroups(ctx context.Context, candidates []DetourCandidate, groups []WalkingStop, takeover time.Duration) ([]DetourCandidate, error) {
	selected := make(map[int32]DetourCandidate, len(candidates))
	for _, d := range candidates {
		selected[d.candidate.zone.ID] = d
	}
	for _, group := range groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(group.zones) < 2 {
			continue
		}
		shared, err := group.priced(takeover)
		if err != nil {
			return nil, err
		}
		left := shared.candidate.estimate.stop.Time
		for _, id := range group.zones {
			left -= selected[id].candidate.estimate.stop.Time
			if left < 0 {
				break
			}
		}
		if left >= 0 {
			continue
		}
		for _, id := range group.zones {
			delete(selected, id)
		}
		selected[group.zones[0]] = shared
	}
	var result []DetourCandidate
	for _, d := range candidates {
		if kept, ok := selected[d.candidate.zone.ID]; ok {
			result = append(result, kept)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// CalculationSpecification.md § Elevation-aware walking time (FR-079).
func (g WalkingStop) priced(takeover time.Duration) (DetourCandidate, error) {
	result := g.anchor
	c := &result.candidate
	stop := &c.estimate.stop
	total := stop.Time - c.walk.RoundTrip
	if g.walk.RoundTrip > math.MaxInt64-total {
		return DetourCandidate{}, ErrDurationOverflow
	}
	total += g.walk.RoundTrip
	for range g.zones[1:] {
		if takeover > math.MaxInt64-total {
			return DetourCandidate{}, ErrDurationOverflow
		}
		total += takeover
	}
	stop.Time = total
	stop.additional = &walkCaptures{ids: slices.Clone(g.zones[1:])}
	stop.walk, c.walk = g.walk, g.walk
	return result, nil
}
