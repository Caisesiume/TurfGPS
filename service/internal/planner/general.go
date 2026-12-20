package planner

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Each option changes just one leg of the first journey. This keeps the
// number of journeys linear in the options, even on a trip with many stops.
// The locations and the checked geometry shared by journeys are read-only.
func assembleRoutes(locations []Point, choices [][]Leg, stale bool) []Journey {
	base := Journey{Locations: locations, Legs: make([]Leg, len(choices)), ZoneDataStale: stale}
	for i, legs := range choices {
		base.Legs[i] = legs[0]
	}
	routes := []Journey{base}
	for i, legs := range choices {
		for _, leg := range legs[1:] {
			other := base
			other.Legs = slices.Clone(base.Legs)
			other.Legs[i] = leg
			routes = append(routes, other)
		}
	}
	return routes
}

// Compare paths only after avoidance. Two answers can converge on the same
// road, and a checked clean connection rules out a warning between these ends.
func (p *Planner) generalLegs(ctx context.Context, i int, ends legEnds, via provider, first []answer) ([]Leg, error) {
	var legs []Leg
	var refusal *CrossingError
	consider := func(a answer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		leg, err := p.resolveLeg(ctx, i, ends, via, &a)
		if errors.As(err, &refusal) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(legs) > 0 && legs[0].Warned != leg.Warned {
			if leg.Warned {
				return nil
			}
			legs = nil
		}
		if !slices.ContainsFunc(legs, func(other Leg) bool { return sameRoads(leg.Edges, other.Edges) }) {
			legs = append(legs, leg)
		}
		return nil
	}

	for _, a := range first {
		if err := consider(a); err != nil {
			return nil, err
		}
	}
	if len(legs) == 0 {
		return nil, refusal
	}

	// Providers can omit a viable alternative. Try leaving out one edge
	// at a time until a different checked path survives. Each probe is
	// independent. No path here says nothing about access or warnings.
	if len(legs) == 1 {
		for _, edge := range legs[0].Edges {
			if via.runWays[edge.WayID] {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			a, err := via.ask([]Point{onEdge(edge)})
			var failure *routeFailure
			if errors.As(err, &failure) && errors.Is(err, ErrNoRoute) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("routing leg %d: %w", i, err)
			}
			if err := consider(a); err != nil {
				return nil, err
			}
			if len(legs) > 1 {
				break
			}
		}
	}
	return legs, nil
}

// Compare the ordered roads between the same required locations. Provider
// edge splits and slightly different snaps on the same road are immaterial.
// Leaving a way and later rejoining it still records both traversals.
func sameRoads(a, b []Edge) bool {
	for len(a) > 0 && len(b) > 0 {
		way := a[0].WayID
		if b[0].WayID != way {
			return false
		}
		for len(a) > 0 && a[0].WayID == way {
			a = a[1:]
		}
		for len(b) > 0 && b[0].WayID == way {
			b = b[1:]
		}
	}
	return len(a) == 0 && len(b) == 0
}
