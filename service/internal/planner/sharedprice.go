package planner

import (
	"cmp"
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
type StopTimings func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (StopComponents, error)

// WalkingRecommendations binds pricing to one session for use as the
// evaluator of PresentRecommendations. This supplies AccessChecks.BasePrice
// so the first and all additional captures use the same takeover time.
func WalkingRecommendations(checks AccessChecks, between ValidateBetween, timings StopTimings, player *ownership.Player, regionLord bool) EvaluatePromoted {
	if between == nil {
		return func(context.Context, DetourBase) ([]DetourCandidate, error) {
			return nil, errors.New("missing walk validator or stop timings")
		}
	}
	return walkingRecommendations(checks, between, timings, player, regionLord)
}

// CheckedPrefixRecommendations opts into sharing only nested, fully checked
// walks at one discovered car visit. Live callers must support shared visits.
func CheckedPrefixRecommendations(checks AccessChecks, timings StopTimings, player *ownership.Player, regionLord bool) EvaluatePromoted {
	return walkingRecommendations(checks, nil, timings, player, regionLord)
}

// A nil validator is reserved for the explicit checked-prefix evaluator.
func walkingRecommendations(checks AccessChecks, between ValidateBetween, timings StopTimings, player *ownership.Player, regionLord bool) EvaluatePromoted {
	takeover := takeoverTime(player, regionLord)
	checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
		c, err := timings(ctx, z, pos, road, class)
		if err != nil {
			return Stop{}, err
		}
		if (class == AccessParkAndWalk) != (c.ParkAndWalk != nil) {
			return Stop{}, errors.New("stop timings do not match access")
		}
		return priceComponents(pos.At, z.ID, c, takeover, true)
	}
	return func(ctx context.Context, b DetourBase) ([]DetourCandidate, error) {
		if timings == nil {
			return nil, errors.New("missing walk validator or stop timings")
		}
		candidates, err := b.ClassifyAccess(ctx, checks)
		if err != nil {
			return nil, err
		}
		groups, err := b.groupWalks(ctx, checks, between, candidates)
		if err != nil {
			return nil, err
		}
		priced, err := priceGroups(ctx, candidates, groups, takeover)
		if err == nil && between == nil && checks.routeServices && checks.routeWalks {
			bindPrefixes(priced, checks, takeover)
		}
		if err == nil && checks.routeServices {
			// A shared visit follows its chosen anchor, independent of promotion order.
			slices.SortStableFunc(priced, func(a, b DetourCandidate) int {
				return cmp.Compare(a.candidate.routeIndex, b.candidate.routeIndex)
			})
		}
		return priced, err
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
		if group.prefix {
			shared.candidate.estimate.stop.recordPrefixMarginals(group.zones, selected, takeover)
		}
		shared.individuals = make([]DetourCandidate, len(group.zones))
		for i, id := range group.zones {
			shared.individuals[i] = selected[id]
			if group.prefix {
				captures := shared.candidate.estimate.stop.additional
				captures.paths = append(captures.paths, selected[id].candidate.estimate.stop.path)
			}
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
