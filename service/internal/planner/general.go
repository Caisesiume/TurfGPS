package planner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Preserve provider order and one-leg variations. Also retain the quickest
// combination of checked legs without enumerating every possible journey.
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
	fastest := base
	fastest.Legs = slices.Clone(base.Legs)
	changes := 0
	for i, legs := range choices {
		for _, leg := range legs[1:] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if leg.Duration < fastest.Legs[i].Duration {
				if fastest.Legs[i].Duration == base.Legs[i].Duration {
					changes++
				}
				fastest.Legs[i] = leg
			}
			other := base
			other.Legs = slices.Clone(base.Legs)
			other.Legs[i] = leg
			routes = append(routes, other)
		}
	}
	// With zero or one changed leg, that exact combination is already
	// present. Retain the first checked leg on equal driving times.
	if changes > 1 {
		routes = append(routes, fastest)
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

func routeMarks(leg Leg) map[feature]bool {
	held := make(map[feature]bool)
	for _, m := range leg.Marked {
		held[feature{m.Kind, m.OSMType, m.OSMID}] = true
	}
	return held
}

// FR-130 compares whole sets, including admitted runs. A connection
// with a strict subset rules out the warning even when the two exits
// use the same road. Keep equal and incomparable sets.
func (e *legEvidence) avoidable(leg Leg) bool {
	if !leg.Warned {
		return false
	}
	held := routeMarks(leg)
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

// Ordinary warning proof covers transit, not markings admitted on
// private approaches. A snap inside a segment fixes its entrance way.
// At a shared node a substitute must itself be marked, so a subset
// cannot replace the only marked way with a different one. No such
// argument covers extra driveway ways or gates. Keep those answers
// for discovery only, even when every probe returns no route.
func (a answer) uncertainRun() bool {
	if len(a.refused) == 0 || len(a.refused) == len(a.crossings) {
		return false
	}
	ways := make(map[int64]bool)
	for _, c := range a.crossings {
		if c.Kind == "way" {
			ways[c.OSMID] = true
		}
	}
	fixed := make(map[int64]bool)
	for _, run := range a.runs {
		if len(run.ways) > 0 && (run.segment != 0 || len(ways) == 1) {
			fixed[run.ways[0]] = true
		}
	}
	// checkRuns retains the order of the refused crossings.
	refused := a.refused
	for _, c := range a.crossings {
		if len(refused) != 0 && c == refused[0] {
			refused = refused[1:]
			continue
		}
		if c.Kind != "way" || !fixed[c.OSMID] {
			return true
		}
	}
	return false
}

// Compare paths only after avoidance. Two answers can converge on the same
// road, and a checked clean connection rules out a warning between these ends.
func (p *Planner) generalLegs(ctx context.Context, i int, ends legEnds, via provider, known *legEvidence, first []answer) ([]Leg, error) {
	legs := known.choices
	pending := slices.Clone(legs)
	var refusal *CrossingError
	var unresolved bool
	// New detours must not restart an unbounded series of searches.
	// Limit additional warning seeds as well as retries within a probe.
	extra := p.avoidUpTo
	initial := true
	enqueue := func(leg Leg) {
		if !initial && leg.Warned {
			if extra == 0 {
				return
			}
			extra--
		}
		pending = append(pending, leg)
	}
	consider := func(a answer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		resolved, err := p.resolveLeg(ctx, i, ends, via, &a)
		legs = slices.DeleteFunc(legs, known.avoidable)
		if errors.As(err, &refusal) {
			return nil
		}
		if err != nil {
			return err
		}
		leg := resolved.leg()
		if known.avoidable(leg) {
			return nil
		}
		if resolved.uncertainRun() {
			unresolved = true
			enqueue(leg)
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
		enqueue(leg)
		return nil
	}

	for _, a := range first {
		if err := consider(a); err != nil {
			return nil, err
		}
	}

	initial = false

	// Every new path can expose an exit that avoids a marking on
	// an admitted run. Keep searching while warnings remain. The
	// queue is independent of legs, where consider removes dominated
	// warnings in place. The two searches share identical probe requests.
	enough := func() bool { return len(legs) > 1 && !legs[0].Warned }
	probed := make(map[Point][]probeStep)
	for next := 0; next < len(pending) && !enough(); next++ {
		original := pending[next]
		if original.Warned && len(legs) > 0 && !legs[0].Warned {
			continue
		}
		targets := []map[feature]bool{nil}
		if original.Warned {
			targets = append(targets, routeMarks(original))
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
			for _, held := range targets {
				if enough() {
					break
				}
				err := p.probeExit(ctx, via, point, held, probed, consider, enough)
				if err != nil {
					return nil, fmt.Errorf("routing leg %d: %w", i, err)
				}
			}
			if enough() {
				break
			}
		}
	}
	if len(legs) == 0 && unresolved {
		// A repeated pair can still find a proven choice on a later
		// visit. plan rejects any pair still empty before assembly.
		return nil, nil
	}
	if len(legs) == 0 {
		if refusal != nil {
			return nil, refusal
		}
		return nil, fmt.Errorf("leg %d: %w", i, ErrCrossesMarking)
	}
	return legs, nil
}

// Cache only the next exclusions for a discovery request. Different
// warnings can share a midpoint and the first few detours but need
// different exclusions later. Never cache route geometry or use a
// discovery failure as evidence that a warning is justified.
type probeStep struct {
	points []Point
	all    []place
	branch []place
}

func (s probeStep) exclusions(held map[feature]bool) []place {
	if held == nil {
		return s.all
	}
	var out []place
	for _, pl := range s.all {
		if !held[pl.transit] {
			out = append(out, pl)
		}
	}
	if len(out) == 0 {
		return s.branch
	}
	return out
}

// An alternative which still takes an unproven private approach
// may simply have changed public exits. Keep the previous exclusions
// and try the next public branch without closing the approach or a
// common gate. This is discovery only, never proof of unavoidability.
func (a answer) publicBranches() []place {
	if !warnable(a) || !a.uncertainRun() {
		return nil
	}
	var branches []place
	for side, run := range a.runs {
		if len(run.ways) == 0 || len(run.ways) >= len(a.edges) {
			continue
		}
		idx := len(run.ways)
		if side == 1 {
			idx = len(a.edges) - 1 - idx
		}
		edge := a.edges[idx]
		branches = append(branches, place{at: onEdge(edge), ways: []int64{edge.WayID}})
	}
	return branches
}

// Search once for a clean detour and once keeping the original
// warning's markings available. Excluding a shared gate would hide a
// route that avoids a different gate on the admitted driveway.
func (p *Planner) probeExit(ctx context.Context, via provider, point Point, held map[feature]bool,
	probed map[Point][]probeStep, consider func(answer) error, enough func() bool,
) error {
	avoid := avoidance{points: []Point{point}}
	for attempt := 0; attempt <= p.avoidUpTo && !enough(); attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		steps := probed[point]
		idx := slices.IndexFunc(steps, func(s probeStep) bool { return slices.Equal(s.points, avoid.points) })
		if idx < 0 {
			a, err := via.probe(avoid.points)
			var failure *routeFailure
			step := probeStep{points: slices.Clone(avoid.points)}
			switch {
			case errors.Is(err, errUnproven), errors.As(err, &failure) && errors.Is(err, ErrNoRoute):
				// Neither gives evidence about whether access is possible.
			case err != nil:
				return err
			default:
				if err := consider(a); err != nil {
					return err
				}
				step.all = a.places
				step.branch = a.publicBranches()
			}
			idx = len(steps)
			steps = append(steps, step)
			probed[point] = steps
		}
		if avoid.add(steps[idx].exclusions(held)) == 0 {
			break
		}
	}
	return nil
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
