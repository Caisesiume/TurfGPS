package planner

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if selectStops == nil {
		return nil, errors.New("missing on-route stop selector")
	}

	load, err := p.oneExtract(ctx)
	if err != nil {
		return nil, err
	}
	bases, err := p.GeneralRoutes(ctx, req)
	if err != nil {
		return nil, err
	}
	result := make([]Alternative, 0, len(bases))
	for i, base := range bases {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stops, err := selectStops(ctx, selectionCopy(base))
		if err != nil {
			return nil, fmt.Errorf("selecting stops for route %d: %w", i, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := checkOnRoute(base, stops); err != nil {
			return nil, fmt.Errorf("building on route %d: %w", i, err)
		}
		result = append(result, Alternative{Base: base, Journey: base, Stops: slices.Clone(stops)})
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
	j.Legs = slices.Clone(j.Legs)
	for i := range j.Legs {
		l := &j.Legs[i]
		l.Shape = slices.Clone(l.Shape)
		l.Marked = slices.Clone(l.Marked)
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
	var total time.Duration
	next := 0
	for _, leg := range base.Legs {
		if leg.Duration > math.MaxInt64-total {
			return ErrDurationOverflow
		}
		total += leg.Duration
		for _, point := range leg.Shape {
			for next < len(stops) && stops[next].At == point {
				stop := stops[next]
				if stop.Time <= 0 {
					return fmt.Errorf("%w at stop %d", ErrUnpricedStop, next)
				}
				if stop.Time > math.MaxInt64-total {
					return ErrDurationOverflow
				}
				total += stop.Time
				next++
			}
			if next == len(stops) {
				break
			}
		}
	}
	if next != len(stops) {
		return fmt.Errorf("%w at stop %d", ErrStopNotOnRoute, next)
	}
	return nil
}
