package planner

import (
	"context"
	"errors"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// WalkingLeg is provider evidence for one zone-to-zone leg. From and To
// are the actual routed endpoints. ReturnVerified requires the same path
// usable in reverse. Ways and terrain cover both directions.
type WalkingLeg struct {
	From, To                                      Point
	Terrain                                       TerrainEvidence
	Ways                                          []PedestrianWay
	Profile                                       []WalkSegment
	BarrierFree, LevelsCompatible, ReturnVerified bool
}

// ValidateBetween returns a zero leg when no usable walk exists.
// Provider errors abort formation, just as on the approach from the car.
type ValidateBetween func(context.Context, corridor.Zone, corridor.Zone) (WalkingLeg, error)

// WalkingStop binds a proposed group to the first zone's checked parking
// position on this road. Direct stops remain singletons. A group has no
// price yet, so it cannot enter ranking as a single-zone estimate.
type WalkingStop struct {
	anchor DetourCandidate
	zones  []int32
	walk   WalkMeasurement
	prefix bool
}

func (s WalkingStop) ZoneIDs() []int32 { return slices.Clone(s.zones) }

// Providers may reuse buffers between calls. Keep the samples we checked.
func copyWalk(path []WalkSegment) []WalkSegment {
	out := slices.Clone(path)
	for i, s := range out {
		if s.RiseMetres != nil {
			out[i].RiseMetres = new(*s.RiseMetres)
		}
	}
	return out
}

func (l WalkingLeg) supported(from, to corridor.Zone, model WalkingModel) bool {
	return l.From == (Point{Latitude: from.Latitude, Longitude: from.Longitude}) &&
		l.To == (Point{Latitude: to.Latitude, Longitude: to.Longitude}) &&
		l.ReturnVerified && l.BarrierFree && l.LevelsCompatible && !l.Terrain.weak(true) &&
		usableWays(l.Ways) && hasElevations(l.Profile) && !model.Threshold.steep(l.Profile)
}

// FormWalkingStops evaluates each promoted zone from its own stop first.
// Compare validated orders at each parking position (FR-078). If the
// search cannot finish, retain the separate stops for this road.
func (b DetourBase) FormWalkingStops(ctx context.Context, checks AccessChecks, between ValidateBetween) ([]WalkingStop, error) {
	if between == nil {
		return nil, errors.New("missing inter-zone walking validator")
	}
	candidates, err := b.ClassifyAccess(ctx, checks)
	if err != nil {
		return nil, err
	}
	return b.groupWalks(ctx, checks, between, candidates)
}

func (b DetourBase) groupWalks(ctx context.Context, checks AccessChecks, between ValidateBetween, candidates []DetourCandidate) ([]WalkingStop, error) {
	return b.searchWalks(ctx, checks, between, candidates, walkOrderBudget)
}

// One fully connected six-zone stop costs 30 sharing checks and 1,950
// extensions across all starting points. Round up the work budget and
// bound provider calls separately. Both limits apply per road.
const (
	walkOrderBudget = 2048
	walkLinkBudget  = 6 * 5
)

var errWalkBudget = errors.New("shared walk search budget exhausted")

func (b DetourBase) searchWalks(ctx context.Context, checks AccessChecks, between ValidateBetween, candidates []DetourCandidate, budget int) ([]WalkingStop, error) {
	var singles []WalkingStop
	remaining := make(map[int32]DetourCandidate, len(candidates))
	for _, d := range candidates {
		c := d.Candidate()
		if _, ok := c.Estimate(); !ok {
			continue
		}
		prefix := between == nil && checks.routeServices && checks.routeWalks && b.prefixEligible(d)
		singles = append(singles, WalkingStop{anchor: d, zones: []int32{c.zone.ID}, walk: c.walk, prefix: prefix})
		if c.class == AccessParkAndWalk && (between != nil || prefix) {
			remaining[c.zone.ID] = d
		}
	}
	search := walkSearch{
		checks: checks, limit: b.road.maximumWalk, budget: budget,
		links: walkLinks{between: between, model: checks.Walking, profiles: make(map[[2]int32][]WalkSegment)},
	}
	var stops []WalkingStop
	for _, single := range singles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if single.anchor.candidate.class != AccessParkAndWalk || between == nil && !single.prefix {
			stops = append(stops, single)
			continue
		}
		seed := single.zones[0]
		if _, ok := remaining[seed]; !ok {
			continue
		}
		best := single
		if len(remaining) > 1 {
			neighbours, err := b.road.WalkingNeighbours(seed)
			if err != nil {
				return nil, err
			}
			group := []DetourCandidate{single.anchor}
			for _, n := range neighbours {
				if next, ok := remaining[n.ZoneID]; ok {
					group = append(group, next)
				}
			}
			err = search.compare(ctx, group, &best)
			if err == errWalkBudget {
				// Discard every provisional choice on this road. Reuse the
				// original classifications without calling providers again.
				stops = singles
				break
			}
			if err != nil {
				return nil, err
			}
		}
		for _, id := range best.zones {
			delete(remaining, id)
		}
		stops = append(stops, best)
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return stops, nil
}

// Independent exclusions can depend on both the zone and the position.
// Check every position the anchor permits, including before correlation.
func (c ClassifiedCandidate) canShare(ctx context.Context, z corridor.Zone, checks AccessChecks) (bool, error) {
	positions := []StoppingPosition{c.identified, c.position}
	for _, way := range c.estimate.stop.network.admitted {
		pos := c.position
		pos.DrivingWayID = way
		positions = append(positions, pos)
	}
	for _, pos := range positions {
		blocked, err := checks.Excluded(ctx, z, pos)
		if err != nil || blocked {
			return false, err
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
	}
	return true, nil
}

type walkSearch struct {
	checks AccessChecks
	limit  WalkingLimit
	links  walkLinks
	budget int
}

func (s *walkSearch) spend(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.budget <= 0 {
		return errWalkBudget
	}
	s.budget--
	return nil
}

// Keep the parking position of the next separate stop. Any supported
// approach from that position may start the walk, and the original zone
// must be included. Distance orders trials but never decides admission.
func (s *walkSearch) compare(ctx context.Context, group []DetourCandidate, best *WalkingStop) error {
	seed := group[0].candidate
	for _, start := range group {
		first := start.candidate
		if first.position != seed.position {
			continue
		}
		var choices []ClassifiedCandidate
		for _, d := range group {
			next := d.candidate
			if next.zone.ID == first.zone.ID {
				continue
			}
			if err := s.spend(ctx); err != nil {
				return err
			}
			allowed, err := first.canShare(ctx, next.Zone(), s.checks)
			if err != nil {
				return err
			}
			if allowed {
				choices = append(choices, next)
			}
		}
		if err := s.visit(ctx, start, seed.zone.ID, first, choices, []int32{first.zone.ID}, slices.Clip(first.outbound), best); err != nil {
			return err
		}
	}
	return nil
}

// Examine all simple orders, including every viable intermediate set.
// For the same capture count prefer the shortest validated round trip.
// A prefix that violates the cumulative terrain limits cannot recover by
// appending more sections. No partial winner escapes budget exhaustion.
func (s *walkSearch) visit(ctx context.Context, start DetourCandidate, seed int32, last ClassifiedCandidate, choices []ClassifiedCandidate, ids []int32, path []WalkSegment, best *WalkingStop) error {
	for i, next := range choices {
		if err := s.spend(ctx); err != nil {
			return err
		}
		leg, err := s.links.validated(ctx, last, next)
		if err != nil {
			return err
		}
		if leg == nil {
			continue
		}
		trial := append(path, leg...)
		walk := s.checks.Walking.measureProfile(trial)
		if !s.limit.permits(walk) {
			continue
		}
		order := append(ids, next.zone.ID)
		if slices.Contains(order, seed) && (len(order) > len(best.zones) || len(order) == len(best.zones) && walk.RoundTrip < best.walk.RoundTrip) {
			*best = WalkingStop{anchor: start, zones: slices.Clone(order), walk: walk, prefix: s.links.between == nil}
		}
		tail := len(choices) - 1
		choices[i], choices[tail] = choices[tail], choices[i]
		err = s.visit(ctx, start, seed, next, choices[:tail], order, trial, best)
		choices[i], choices[tail] = choices[tail], choices[i]
		if err != nil {
			return err
		}
	}
	return nil
}

// Cache only within one road evaluation. Reverse routing is a distinct
// query, and a missing route is not permission to infer one.
type walkLinks struct {
	between  ValidateBetween
	model    WalkingModel
	profiles map[[2]int32][]WalkSegment
}

func (links *walkLinks) validated(ctx context.Context, from, to ClassifiedCandidate) ([]WalkSegment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := [2]int32{from.zone.ID, to.zone.ID}
	if profile, seen := links.profiles[key]; seen {
		return profile, nil
	}
	if len(links.profiles) >= walkLinkBudget {
		return nil, errWalkBudget
	}
	if links.between == nil {
		profile := checkedSuffix(from, to)
		links.profiles[key] = profile
		return profile, nil
	}
	leg, err := links.between(ctx, from.Zone(), to.Zone())
	if err != nil {
		return nil, err
	}
	var profile []WalkSegment
	if leg.supported(from.zone, to.zone, links.model) {
		profile = copyWalk(leg.Profile)
	}
	links.profiles[key] = profile
	return profile, nil
}
