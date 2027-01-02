package planner

import (
	"context"
	"fmt"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// WithPedestrianRoutes asks DetourBase to use the driving engine and
// publication for walking too. A supplied Walk callback cannot substitute
// a different geometry or grant access to the resulting evidence.
func (checks AccessChecks) WithPedestrianRoutes() AccessChecks {
	checks.routeWalks = true
	checks.Walk = nil
	return checks
}

// WalkTrace carries the actual two paths and the evidence in visit order.
// It is neither a verified connection nor a price.
type WalkTrace struct {
	Outbound, Return PedestrianPath
	Ways             []PedestrianWay
}

// TraceWalk checks each direction against one publication. The router can
// reuse its buffers between calls. Keep the geometry that was checked.
func TraceWalk(ctx context.Context, router PedestrianRouter, source PedestrianWaySource, load AccessLoad, from, to Point) (WalkTrace, error) {
	if err := ctx.Err(); err != nil {
		return WalkTrace{}, err
	}
	if router == nil || source == nil || load.ID <= 0 || load.SHA256 == "" || !validPoint(from) || !validPoint(to) || from == to {
		return WalkTrace{}, fmt.Errorf("%w: incomplete walking request", ErrAccessUnchecked)
	}
	var trace WalkTrace
	for _, leg := range []struct {
		direction string
		path      *PedestrianPath
	}{{"outbound", &trace.Outbound}, {"return", &trace.Return}} {
		if err := ctx.Err(); err != nil {
			return WalkTrace{}, err
		}
		p, err := router.PedestrianPath(ctx, from, to)
		if err != nil {
			return WalkTrace{}, fmt.Errorf("%w: %s walking route: %w", ErrAccessUnchecked, leg.direction, err)
		}
		if err := ctx.Err(); err != nil {
			return WalkTrace{}, err
		}
		if p.RequestedFrom != from || p.RequestedTo != to {
			return WalkTrace{}, fmt.Errorf("%w: %s wrong pedestrian request", ErrAccessUnchecked, leg.direction)
		}
		shape, err := joinEdges(p.Edges)
		if err != nil {
			return WalkTrace{}, fmt.Errorf("%w: %s walking geometry: %w", ErrAccessUnchecked, leg.direction, err)
		}
		if shape[0] == shape[len(shape)-1] {
			return WalkTrace{}, fmt.Errorf("%w: %s collapsed walking leg", ErrAccessUnchecked, leg.direction)
		}
		p.Edges = slices.Clone(p.Edges)
		for i, e := range p.Edges {
			p.Edges[i].Shape = slices.Clone(e.Shape)
		}
		ways, err := p.CheckWays(ctx, load, source)
		if err != nil {
			if err == context.Canceled || err == context.DeadlineExceeded {
				return WalkTrace{}, err
			}
			return WalkTrace{}, fmt.Errorf("%s walking ways: %w", leg.direction, err)
		}
		*leg.path = p
		trace.Ways = append(trace.Ways, ways...)
		from, to = to, from
	}
	return trace, nil
}

func (b DetourBase) routedWalk(terrain CheckWalkTerrain, approaches MappedWalkProvider) ValidateWalk {
	return func(ctx context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
		router, _ := b.planner.routing.(PedestrianRouter)
		store, _ := b.planner.markings.(PedestrianWaySource)
		target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
		trace, err := TraceWalk(ctx, router, store, b.load, pos.At, target)
		if err != nil {
			return nil, err
		}
		site := GroundSite{Load: b.load, Stop: pos, ZoneID: z.ID, Target: target}
		trace, err = trace.withApproaches(ctx, site, store, approaches)
		if err != nil {
			return nil, err
		}
		start, end := trace.Outbound.ends()
		backStart, backEnd := trace.Return.ends()
		link := &AccessConnection{From: pos, To: target, WalkStart: &start, WalkEnd: &end, Ways: trace.Ways,
			Disconnected: backStart != end || backEnd != start}
		v := AccessValidation{Class: AccessUncertain, Connection: link}
		if terrain != nil && link.pedestrianAccess() && !link.unreachable(pos.At, target) {
			if err := b.checkWalkProfile(ctx, &v, site, trace, terrain); err != nil {
				return nil, err
			}
		}
		return []AccessValidation{v}, nil
	}
}

// Only called on paths already checked by joinEdges.
func (p PedestrianPath) ends() (Point, Point) {
	last := p.Edges[len(p.Edges)-1].Shape
	return p.Edges[0].Shape[0], last[len(last)-1]
}
