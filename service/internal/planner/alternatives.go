package planner

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

var (
	ErrStopNotOnRoute   = errors.New("stop is not on the checked route in visit order")
	ErrDurationOverflow = errors.New("alternative duration would overflow")
)

// OnRouteStops supplies already eligible, priced captures for this precise
// drive, in visit order. The selector owns eligibility, including access and
// direction. Only stops at existing route vertices are supported here.
// A stop that requires changing the drive needs separate routing and checks.
// An empty selection keeps the road itself as an alternative.
type OnRouteStops func(context.Context, Journey) ([]Stop, error)

// Alternatives builds on every checked road (#70, FR-060), before scoring,
// budget checks or offer curation. The quickest drive remains a reference
// even when it has no eligible stops. No stop changes the entered locations
// or the geometry, warnings or duration of its checked drive.
func (p *Planner) Alternatives(ctx context.Context, req Request, selectStops OnRouteStops) ([]Alternative, error) {
	alternatives, _, err := p.alternatives(ctx, req, selectStops)
	return alternatives, err
}

func (p *Planner) alternatives(ctx context.Context, req Request, selectStops OnRouteStops) ([]Alternative, AccessLoad, error) {
	if err := ctx.Err(); err != nil {
		return nil, AccessLoad{}, err
	}
	if selectStops == nil {
		return nil, AccessLoad{}, errors.New("missing on-route stop selector")
	}

	load, err := p.oneExtract(ctx)
	if err != nil {
		return nil, AccessLoad{}, err
	}
	bases, err := p.generalRoutes(ctx, req, roadsForStops)
	if err != nil {
		return nil, AccessLoad{}, err
	}
	result, err := p.buildAlternatives(ctx, load, bases, func(ctx context.Context, _ int, road Journey) ([]Stop, error) {
		stops, err := selectStops(ctx, road)
		if err != nil {
			return nil, err
		}
		return req.MaximumWalk.admit(stops)
	})
	return result, load, err
}

// Keep the checked route and its evaluation paired by index, even when
// several routes have the same endpoints or share geometry.
func (p *Planner) buildAlternatives(ctx context.Context, load AccessLoad, bases []Journey, selectStops func(context.Context, int, Journey) ([]Stop, error)) ([]Alternative, error) {
	result := make([]Alternative, 0, len(bases))
	for i, base := range bases {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if base.ordinary != nil && base.ordinary.load != load {
			return nil, ErrExtractMismatch
		}
		stops, err := selectStops(ctx, i, selectionCopy(base))
		if err != nil {
			return nil, fmt.Errorf("selecting stops for route %d: %w", i, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := checkOnRoute(base, stops); err != nil {
			return nil, fmt.Errorf("building on route %d: %w", i, err)
		}
		a := Alternative{Base: base, Journey: base, Stops: slices.Clone(stops)}
		if _, err := a.AdditionalTime(); err != nil {
			return nil, fmt.Errorf("building on route %d: %w", i, err)
		}
		result = append(result, a)
	}

	again, err := p.oneExtract(ctx)
	if err != nil {
		return nil, err
	}
	if again != load {
		return nil, fmt.Errorf("%w: access load changed while building alternatives", ErrExtractMismatch)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// Selection must not be able to rewrite checked evidence shared by routes.
func selectionCopy(j Journey) Journey {
	j.Locations = slices.Clone(j.Locations)
	j.placed = slices.Clone(j.placed)
	j.Legs = slices.Clone(j.Legs)
	for i := range j.Legs {
		l := &j.Legs[i]
		l.Shape = slices.Clone(l.Shape)
		l.Marked = slices.Clone(l.Marked)
		l.admitted = slices.Clone(l.admitted)
		l.Edges = slices.Clone(l.Edges)
		for k := range l.Edges {
			l.Edges[k].Shape = slices.Clone(l.Edges[k].Shape)
		}
	}
	return j
}

// Match stops in one forward walk. Several captures may share a place.
// A geometric match alone never establishes eligibility.
func checkOnRoute(base Journey, stops []Stop) error {
	next, offset := 0, 0
	for i, leg := range base.Legs {
		var partition visitPartition
		for j, point := range leg.Shape {
			for next < len(stops) && stops[next].At == point {
				stop := stops[next]
				// Discovery counts both copies of a waypoint. A bound stop
				// needs its driving evidence at that exact occurrence.
				if stop.routeVertex != nil && (*stop.routeVertex != offset+j || stop.network == nil) {
					break
				}
				if stop.network != nil && !stop.network.onRoute(base, i, j) {
					break
				}
				if verified := stop.verified; verified != nil {
					if verified.drive != base.ordinary || verified.visit != (offerVisit{i, j}) ||
						verified.zone != stop.Zone || verified.network != stop.network || stop.routeVertex == nil {
						break
					}
				}
				if leg.Warned || len(leg.Marked) > 0 || stop.verified != nil {
					if stop.verified == nil {
						return ErrStopNotOnRoute
					}
					if partition.edges == nil {
						if !base.unchangedWarning(i) {
							return ErrStopNotOnRoute
						}
						partition.edges = base.ordinary.route.Legs[i].Edges
						partition.shape = leg.Shape
					}
					if !partition.through(j) {
						return ErrStopNotOnRoute
					}
				}
				next++
			}
			if next == len(stops) {
				break
			}
		}
		if partition.edges != nil {
			last := len(leg.Shape) - 1
			if !partition.through(last) || len(partition.edges) != 0 {
				return ErrStopNotOnRoute
			}
		}
		offset += len(leg.Shape)
	}
	if next != len(stops) {
		return fmt.Errorf("%w at stop %d", ErrStopNotOnRoute, next)
	}
	return nil
}
