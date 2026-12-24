package planner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Each option changes just one leg of the first journey. This keeps the
// number of journeys linear in the options, even on a trip with many stops.
// The locations and the checked geometry shared by journeys are read-only.
func assembleRoutes(ctx context.Context, locations []Point, choices [][]Leg, stale bool) ([]Journey, error) {
	base := Journey{Locations: locations, Legs: make([]Leg, len(choices)), ZoneDataStale: stale}
	for i, legs := range choices {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		base.Legs[i] = legs[0]
	}
	routes := []Journey{base}
	for i, legs := range choices {
		for _, leg := range legs[1:] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			other := base
			other.Legs = slices.Clone(base.Legs)
			other.Legs[i] = leg
			routes = append(routes, other)
		}
	}
	return routes, nil
}

// Within one request, every occurrence of the same directed pair
// shares checked choices and evidence, including avoidance answers.
type legEvidence struct {
	choices  []Leg
	markings []map[feature]bool
}

func (e *legEvidence) observe(a answer) {
	if !warnable(a) || len(a.refused) == 0 {
		return
	}
	set := make(map[feature]bool)
	for _, c := range a.crossings {
		set[featureOf(c)] = true
	}
	if !slices.ContainsFunc(e.markings, func(other map[feature]bool) bool { return maps.Equal(other, set) }) {
		e.markings = append(e.markings, set)
	}
}

// FR-130 compares whole sets, including admitted runs. A connection
// with a strict subset rules out the warning even when the two exits
// use the same road. Keep equal and incomparable sets.
func (e *legEvidence) avoidable(leg Leg) bool {
	if !leg.Warned {
		return false
	}
	held := make(map[feature]bool)
	for _, m := range leg.Marked {
		held[feature{m.Kind, m.OSMType, m.OSMID}] = true
	}
	return slices.ContainsFunc(e.markings, func(other map[feature]bool) bool {
		if len(other) >= len(held) {
			return false
		}
		for f := range other {
			if !held[f] {
				return false
			}
		}
		return true
	})
}

// Compare paths only after avoidance. Two answers can converge on the same
// road, and a checked clean connection rules out a warning between these ends.
func (p *Planner) generalLegs(ctx context.Context, i int, ends legEnds, via provider, known *legEvidence, first []answer) ([]Leg, error) {
	legs := known.choices
	pending := slices.Clone(legs)
	var refusal *CrossingError
	consider := func(a answer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		leg, err := p.resolveLeg(ctx, i, ends, via, &a)
		legs = slices.DeleteFunc(legs, known.avoidable)
		if errors.As(err, &refusal) {
			return nil
		}
		if err != nil {
			return err
		}
		if known.avoidable(leg) {
			return nil
		}
		if len(legs) > 0 && legs[0].Warned != leg.Warned {
			if leg.Warned {
				return nil
			}
			legs = nil
		}
		for _, other := range legs {
			same, err := p.sameRoads(ctx, leg.Edges, other.Edges)
			if err != nil {
				return fmt.Errorf("comparing road paths on leg %d: %w", i, err)
			}
			if same {
				return nil
			}
		}
		legs = append(legs, leg)
		pending = append(pending, leg)
		return nil
	}

	for _, a := range first {
		if err := consider(a); err != nil {
			return nil, err
		}
	}

	// Every new path can expose an exit that avoids a marking on
	// an admitted run. Keep searching while warnings remain. The
	// queue is independent of legs, where consider removes dominated
	// warnings in place. Each midpoint starts at most one probe chain.
	enough := func() bool { return len(legs) > 1 && !legs[0].Warned }
	probed := make(map[Point]bool)
	for next := 0; next < len(pending) && !enough(); next++ {
		original := pending[next]
		if original.Warned && len(legs) > 0 && !legs[0].Warned {
			continue
		}
		for _, edge := range original.Edges {
			if !slices.ContainsFunc(edge.Shape, func(pt Point) bool { return pt != edge.Shape[0] }) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			// Retain the discovery exclusion while routing around markings
			// encountered on the detour. Only consider's separate, ordinary
			// access search can establish that a warning is justified.
			point := onEdge(edge)
			if probed[point] {
				continue
			}
			probed[point] = true
			avoid := avoidance{points: []Point{point}}
			for attempt := 0; attempt <= p.avoidUpTo; attempt++ {
				a, err := via.probe(avoid.points)
				if errors.Is(err, errUnproven) {
					break
				}
				var failure *routeFailure
				if errors.As(err, &failure) && errors.Is(err, ErrNoRoute) {
					break
				}
				if err != nil {
					return nil, fmt.Errorf("routing leg %d: %w", i, err)
				}
				if err := consider(a); err != nil {
					return nil, err
				}
				if enough() || avoid.add(a.places) == 0 {
					break
				}
			}
			if enough() {
				break
			}
		}
	}
	if len(legs) == 0 {
		if refusal != nil {
			return nil, refusal
		}
		return nil, fmt.Errorf("leg %d: %w", i, ErrCrossesMarking)
	}
	return legs, nil
}

// PathComparison is the geometric part of road identity. SamePath
// compares directed traversals of one way, allowing different snaps
// on the same straight end segments. The planner holds all junctions
// between ways fixed. The access store supplies this port.
type PathComparison interface {
	SamePath(ctx context.Context, a, b []Point) (bool, error)
}

// Join consecutive edges of each way, skipping point-only edges. An
// edge boundary is not evidence that the route went straight through it.
func drivenWays(edges []Edge) []Edge {
	var ways []Edge
	for _, e := range edges {
		for i := 1; i < len(e.Shape); i++ {
			from, to := e.Shape[i-1], e.Shape[i]
			if from == to {
				continue
			}
			if len(ways) == 0 || ways[len(ways)-1].WayID != e.WayID {
				ways = append(ways, Edge{WayID: e.WayID, Shape: []Point{from}})
			}
			last := &ways[len(ways)-1]
			last.Shape = append(last.Shape, to)
		}
	}
	return ways
}

func (p *Planner) sameRoads(ctx context.Context, a, b []Edge) (bool, error) {
	x, y := drivenWays(a), drivenWays(b)
	if !slices.EqualFunc(x, y, func(u, v Edge) bool { return u.WayID == v.WayID }) {
		return false, nil
	}
	for i, way := range x {
		// Only the leg's outer endpoints are snaps. A transition
		// between ways must still take place at the same vertex.
		if i > 0 && way.Shape[0] != y[i].Shape[0] {
			return false, nil
		}
		if slices.Equal(way.Shape, y[i].Shape) {
			continue
		}
		paths, ok := p.markings.(PathComparison)
		if !ok {
			return false, errors.New("cannot compare different shapes on the same road without path comparison")
		}
		same, err := paths.SamePath(ctx, way.Shape, y[i].Shape)
		if err != nil || !same {
			return false, err
		}
	}
	return true, nil
}
