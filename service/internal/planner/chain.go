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
// Try extensions in measured order, retaining the original stop when a
// link fails (FR-078). Only positively classified walks can be combined.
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
	remaining := make(map[int32]ClassifiedCandidate, len(candidates))
	for _, d := range candidates {
		c := d.Candidate()
		if _, ok := c.Estimate(); ok {
			remaining[c.zone.ID] = c
		}
	}
	var stops []WalkingStop
	for _, d := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		first, ok := remaining[d.candidate.zone.ID]
		if !ok {
			continue
		}
		delete(remaining, first.zone.ID)
		stop := WalkingStop{anchor: d, zones: []int32{first.zone.ID}, walk: first.walk}
		if first.class == AccessParkAndWalk {
			if err := b.extendWalk(ctx, &stop, remaining, checks, between); err != nil {
				return nil, err
			}
		}
		stops = append(stops, stop)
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

func (b DetourBase) extendWalk(ctx context.Context, stop *WalkingStop, remaining map[int32]ClassifiedCandidate, checks AccessChecks, between ValidateBetween) error {
	first := stop.anchor.Candidate()
	visits := []walkVisit{{first, first.outbound}}
	for len(remaining) > 0 {
		last := visits[len(visits)-1].candidate
		neighbours, err := b.road.WalkingNeighbours(last.zone.ID)
		if err != nil {
			return err
		}
		extended := false
		for _, n := range neighbours {
			if err := ctx.Err(); err != nil {
				return err
			}
			next, ok := remaining[n.ZoneID]
			if !ok || next.class != AccessParkAndWalk {
				continue
			}
			allowed, err := first.canShare(ctx, next.Zone(), checks)
			if err != nil {
				return err
			}
			if !allowed {
				continue
			}
			best, measured, err := b.road.maximumWalk.insertVisit(ctx, visits, next, checks.Walking, between)
			if err != nil {
				return err
			}
			if best == nil {
				continue
			}
			visits, stop.walk = best, measured
			delete(remaining, n.ZoneID)
			extended = true
			break
		}
		if !extended {
			break
		}
	}
	stop.zones = make([]int32, len(visits))
	for i, v := range visits {
		stop.zones[i] = v.candidate.zone.ID
	}
	return nil
}

// Each profile starts at the preceding visit, or at the parking position
// for the anchor. A new interior visit replaces exactly one existing leg.
type walkVisit struct {
	candidate ClassifiedCandidate
	profile   []WalkSegment
}

func (limit WalkingLimit) insertVisit(ctx context.Context, visits []walkVisit, next ClassifiedCandidate, model WalkingModel, between ValidateBetween) ([]walkVisit, WalkMeasurement, error) {
	var best []walkVisit
	var shortest WalkMeasurement
	for i := len(visits); i > 0; i-- {
		from := visits[i-1].candidate
		incoming, err := validatedLink(ctx, between, model, from, next)
		if err != nil {
			return nil, WalkMeasurement{}, err
		}
		if incoming == nil {
			continue
		}
		trial := slices.Insert(slices.Clone(visits), i, walkVisit{next, incoming})
		if i < len(visits) {
			onward, err := validatedLink(ctx, between, model, next, visits[i].candidate)
			if err != nil {
				return nil, WalkMeasurement{}, err
			}
			if onward == nil {
				continue
			}
			trial[i+1].profile = onward
		}
		var path []WalkSegment
		for _, visit := range trial {
			path = append(path, visit.profile...)
		}
		walk := model.measureProfile(path)
		if limit.permits(walk) && (best == nil || walk.RoundTrip < shortest.RoundTrip) {
			best, shortest = trial, walk
		}
	}
	return best, shortest, nil
}

func validatedLink(ctx context.Context, between ValidateBetween, model WalkingModel, from, to ClassifiedCandidate) ([]WalkSegment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	leg, err := between(ctx, from.Zone(), to.Zone())
	if err != nil {
		return nil, err
	}
	if !leg.supported(from.zone, to.zone, model) {
		return nil, nil
	}
	return copyWalk(leg.Profile), nil
}
