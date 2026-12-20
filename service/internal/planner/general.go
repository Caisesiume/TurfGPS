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
	runWays  map[int64]bool
	entered  [2]map[int64]bool
	choices  []Leg
	markings []map[feature]bool
}

func (e *legEvidence) observe(a answer) {
	for _, c := range a.crossings {
		if c.Kind == "way" && !slices.Contains(a.refused, c) {
			way := a.edges[c.Edge].WayID
			e.runWays[way] = true
			for side, end := range [2]int{0, len(a.edges) - 1} {
				if c.Edge == end {
					if e.entered[side] == nil {
						e.entered[side] = make(map[int64]bool)
					}
					e.entered[side][way] = true
				}
			}
		}
	}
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

// Even when the exclusions miss the run, the provider can move an
// end onto another road. An exclusion answer must still use an
// established entrance at each end with a known admitted run.
func (e *legEvidence) preservesEntrances(a answer) bool {
	for side, end := range [2]int{0, len(a.edges) - 1} {
		if ways := e.entered[side]; len(ways) != 0 && !ways[a.edges[end].WayID] {
			return false
		}
	}
	return true
}

// Any exclusion can snap to an entered location's private run.
// Check with the provider that will actually route this request.
// Ordinary retries and warning searches use different snapping
// from discovery, even when excluding the same point.
func (e *legEvidence) keepsRuns(ways [][]int64) bool {
	for _, ids := range ways {
		if len(ids) == 0 || slices.ContainsFunc(ids, func(id int64) bool { return id <= 0 || e.runWays[id] }) {
			return false
		}
	}
	return true
}

// Compare paths only after avoidance. Two answers can converge on the same
// road, and a checked clean connection rules out a warning between these ends.
func (p *Planner) generalLegs(ctx context.Context, i int, ends legEnds, via provider, known *legEvidence, first []answer) ([]Leg, error) {
	legs := known.choices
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
		return nil
	}

	for _, a := range first {
		if err := consider(a); err != nil {
			return nil, err
		}
	}

	// Providers can omit a viable alternative. Try leaving out one edge
	// at a time until a different checked path survives. Each probe is
	// independent. No path here says nothing about access or warnings.
	if len(legs) == 1 {
		for _, edge := range legs[0].Edges {
			if known.runWays[edge.WayID] || !slices.ContainsFunc(edge.Shape, func(pt Point) bool { return pt != edge.Shape[0] }) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			// Retain the discovery exclusion while routing around markings
			// encountered on the detour. Only consider's separate, ordinary
			// access search can establish that a warning is justified.
			avoid := avoidance{points: []Point{onEdge(edge)}}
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
				if len(legs) > 1 || avoid.add(a.places) == 0 {
					break
				}
			}
			if len(legs) > 1 {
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
