package planner

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// DetourBase retains one checked general route and its promoted candidates.
// Only DetourBases creates a usable base. A caller-supplied Journey cannot
// establish which route passed the checks or which access load it used.
type DetourBase struct {
	selecting bool // PresentRecommendations selects stops on this road before pricing.
	planner   *Planner
	load      AccessLoad
	road      *Promotion
}

// DetourBases prepares each road once, before access classification (FR-086).
func (p *Planner) DetourBases(ctx context.Context, req Request, choose SelectCandidates) ([]DetourBase, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	load, err := p.oneExtract(ctx)
	if err != nil {
		return nil, err
	}
	roads, err := p.Promote(ctx, req, choose)
	if err != nil {
		return nil, err
	}
	bases := make([]DetourBase, len(roads))
	for i := range roads {
		bases[i] = DetourBase{planner: p, load: load, road: &roads[i]}
	}
	if err := p.checkDetourLoad(ctx, load); err != nil {
		return nil, err
	}
	return bases, nil
}

// Promotion returns an independent copy for classification on this road.
func (b DetourBase) Promotion() Promotion {
	if b.road == nil {
		return Promotion{}
	}
	road := *b.road
	road.halfWidths = slices.Clone(road.halfWidths)
	road.Route = selectionCopy(road.Route)
	road.Zones = zoneCopyForSelection(road.Zones)
	return road
}

// DetourCandidate binds a classification to the exact road evaluated.
// Neither the road nor the classification can be replaced by the caller.
type DetourCandidate struct {
	road        *Promotion
	candidate   ClassifiedCandidate
	prefix      *prefixProof
	individuals []DetourCandidate // Original verified stops in visit order, nil for a single.
}

func (c DetourCandidate) Candidate() ClassifiedCandidate { return c.candidate }

// ClassifyAccess retains the road identity even for a zone promoted on
// several roads. Access evidence and estimates remain road-specific.
func (b DetourBase) ClassifyAccess(ctx context.Context, checks AccessChecks) ([]DetourCandidate, error) {
	if b.road == nil {
		return nil, ErrNotCorresponding
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return nil, err
	}
	checks.sites, _ = b.planner.markings.(parkingSites)
	checks.load = b.load
	if source, ok := b.planner.markings.(stoppingWays); ok {
		checks.road = publishedRoad(source, b.load)
	} else if checks.routeServices {
		return nil, fmt.Errorf("%w: discovery requires published ways", ErrAccessUnchecked)
	}
	if checks.road == nil {
		return nil, fmt.Errorf("%w: missing stopping way source", ErrAccessUnchecked)
	}
	if checks.routeWalks {
		checks.Walk = b.routedWalk(checks.walkTerrain, checks.approaches)
		checks.routeWalks = false
	}
	if checks.routeServices || b.selecting {
		checks.routeOffers = b.roadOffers()
		if !checks.routeServices {
			checks.selectOffer = checks.routeOffers.selectOffer
		}
	}
	candidates, err := b.Promotion().ClassifyAccess(ctx, checks)
	if err != nil {
		return nil, err
	}
	out := make([]DetourCandidate, len(candidates))
	for i, c := range candidates {
		out[i] = DetourCandidate{road: b.road, candidate: c}
	}
	if err := b.planner.checkDetourLoad(ctx, b.load); err != nil {
		return nil, err
	}
	return out, nil
}

// DetourCost returns the signed change in driving time for a candidate
// classified on this road, inserted on the zero-based leg between two
// required locations. Stop time is checked but charged separately (FR-009).
// The checked arrival and departure must agree with the driving
// resolution used by walking. A tolerance alone cannot bind costs.
func (b DetourBase) DetourCost(ctx context.Context, leg int, classified DetourCandidate) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if b.road == nil || b.road != classified.road || leg < 0 || leg >= len(b.road.Route.Legs) {
		return 0, ErrNotCorresponding
	}
	base := b.road.Route
	c := classified.Candidate()
	pos, identified := c.Position()
	estimate, priced := c.Estimate()
	if (c.Class() != AccessDirectRoad && c.Class() != AccessParkAndWalk) || c.Restricted() || !identified || !priced {
		return 0, errors.New("detour requires a classified stopping position")
	}
	stop := estimate.Stop()
	if stop.At != pos.At || stop.Zone != c.Zone().ID {
		return 0, errors.New("detour estimate does not match the classified stop")
	}

	p := b.planner
	if err := p.checkDetourLoad(ctx, b.load); err != nil {
		return 0, err
	}
	// A warned visit qualifies only on its original leg. Check the same
	// occurrence as selection before asking for either replacement leg.
	if verified := stop.verified; verified != nil {
		if verified.drive == nil || verified.drive != base.ordinary || verified.visit.leg != leg {
			return 0, fmt.Errorf("%w: warned stop belongs to another drive or leg", ErrNotCorresponding)
		}
		if verified.drive.load != b.load {
			return 0, fmt.Errorf("%w: warned stop publication changed", ErrExtractMismatch)
		}
		if stop.access != c.Class() || !stop.network.matchesPosition(pos) || checkOnRoute(base, []Stop{stop}) != nil {
			return 0, fmt.Errorf("%w: warned stop no longer matches its classified visit", ErrNotCorresponding)
		}
	}
	from := base.LocationEnd(leg)
	to := base.LocationEnd(leg + 1)
	at := LegEnd{At: pos.At}
	in, err := p.PlanLeg(ctx, from, at)
	if err != nil {
		return 0, fmt.Errorf("approaching stop on leg %d: %w", leg, err)
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	out, err := p.PlanLeg(ctx, at, to)
	if err != nil {
		return 0, fmt.Errorf("leaving stop on leg %d: %w", leg, err)
	}
	if stop.network == nil || stop.network.At != pos.At || stop.network.WayID != pos.DrivingWayID || !stop.network.arrival(in) || !stop.network.departure(out) {
		return 0, fmt.Errorf("%w: driving legs disagree with resolved stop", ErrNotCorresponding)
	}
	if !base.holdsAreaDetour(leg, in, out) {
		return 0, fmt.Errorf("%w: detour changes an area entrance", ErrCrossesMarking)
	}
	if err := p.checkDetourEntrances(ctx, base.Legs[leg], in, out, from, at, to); err != nil {
		return 0, err
	}
	if base.Legs[leg].Warned {
		if err := b.checkWarnedDetour(ctx, leg, in, out); err != nil {
			return 0, err
		}
	}
	if err := p.checkDetourLoad(ctx, b.load); err != nil {
		return 0, err
	}

	// Retain the drive through every other required location. Check the
	// whole duration, including the stop, even when the delta alone fits.
	baseline, err := base.checkedDrivingTime()
	if err != nil {
		return 0, err
	}
	via := baseline - base.Legs[leg].Duration
	for _, d := range []time.Duration{in.Duration, out.Duration} {
		if d > math.MaxInt64-via {
			return 0, ErrDurationOverflow
		}
		via += d
	}
	if stop.Time > math.MaxInt64-via {
		return 0, ErrDurationOverflow
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return via - baseline, nil
}

type warnedTraceSource interface {
	WarnedTrace(context.Context, AccessLoad, [][]Edge) ([][]SourceSpan, error)
}

// Two independently admitted legs can take another road. Veto that change
// without granting either leg a run, warning or parking exception.
func (b DetourBase) checkWarnedDetour(ctx context.Context, i int, in, out Leg) error {
	base := b.road.Route
	source, ok := b.planner.markings.(warnedTraceSource)
	if !ok || !base.unchangedWarning(i) || base.ordinary.load != b.load {
		return fmt.Errorf("%w: missing ordinary warned drive or source evidence", ErrCrossesMarking)
	}
	original := base.ordinary.route.Legs[i]
	if original.Shape[0] != in.Shape[0] || in.Shape[len(in.Shape)-1] != out.Shape[0] ||
		out.Shape[len(out.Shape)-1] != original.Shape[len(original.Shape)-1] {
		return fmt.Errorf("%w: warned detour endpoints changed", ErrCrossesMarking)
	}
	drives := [][]Edge{original.Edges, in.Edges, out.Edges}
	traces, err := source.WarnedTrace(ctx, b.load, drives)
	if err != nil {
		return fmt.Errorf("%w: tracing warned detour: %w", ErrAccessUnchecked, err)
	}
	if len(traces) != len(drives) || !sameWarnedDrive(b.load, traces) || !matchesWarnedGates(original, traces[0]) {
		return fmt.Errorf("%w: detour does not prove the same warned drive", ErrCrossesMarking)
	}
	return nil
}

// PlanLeg searches independently. Bind an entrance to the requested
// location, so a constraint from either half also holds on a return to
// the same waypoint. The network checks already put both halves at stop.
func (j Journey) holdsAreaDetour(i int, in, out Leg) bool {
	stop := in.Shape[len(in.Shape)-1]
	visits := [...]struct {
		location, point Point
		fixed           bool
	}{
		{j.Locations[i], in.Shape[0], in.areaFrom},
		{stop, stop, in.areaTo || out.areaFrom},
		{j.Locations[i+1], out.Shape[len(out.Shape)-1], out.areaTo},
	}
	for _, v := range visits {
		for _, other := range visits {
			if v.fixed && v.location == other.location && v.point != other.point {
				return false
			}
		}
		// A constraint may also originate on the base, including at a
		// different visit to the new stop's coordinates.
		for k, leg := range j.Legs {
			if (v.fixed || leg.areaFrom) && j.Locations[k] == v.location && leg.Shape[0] != v.point {
				return false
			}
			if (v.fixed || leg.areaTo) && j.Locations[k+1] == v.location && leg.Shape[len(leg.Shape)-1] != v.point {
				return false
			}
		}
	}
	return true
}

// PlanLeg has its own entrance history. Replay the three checked edge
// sequences against one history so an arrival or departure cannot switch
// the required location's entrance (#336). No route is requested here.
func (p *Planner) checkDetourEntrances(ctx context.Context, original, in, out Leg, from, at, to LegEnd) error {
	access := make(entrances)
	for i, part := range []struct {
		leg        Leg
		start, end LegEnd
	}{{original, from, to}, {in, from, at}, {out, at, to}} {
		if err := ctx.Err(); err != nil {
			return err
		}
		ends := endsOf(part.start, part.end)
		route := Route{Edges: part.leg.Edges, Duration: part.leg.Duration}
		a, err := p.read(ctx, i, route, part.start.At, part.end.At, ends)
		if err != nil {
			return err
		}
		if len(a.refused) != 0 && !part.leg.Warned {
			return &CrossingError{Leg: i, Edges: a.edges, Crossings: a.refused}
		}
		if err := access.observe([2]Point{part.start.At, part.end.At}, &a, false); err != nil {
			return fmt.Errorf("%w: inconsistent detour entrance", ErrAccessUnchecked)
		}
	}
	return nil
}

// PlanLeg checks each call in isolation. Also cover changes between calls,
// including a reload of the same extract since the baseline was checked.
func (p *Planner) checkDetourLoad(ctx context.Context, load AccessLoad) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := p.oneExtract(ctx)
	if err != nil {
		return err
	}
	if current != load {
		return fmt.Errorf("%w: access load changed during detour evaluation", ErrExtractMismatch)
	}
	return ctx.Err()
}
