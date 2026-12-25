package planner

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
)

// The run at a location the user entered, and transit everywhere else on a leg
// (#248, `FR-125`, `FR-126`, `Architecture.md § The route check`, step 4).
//
// THE READING. At an end of the leg that is a location the user entered, the
// run is the leg's edges from that end along marked ways, up to the first edge
// along a way not marked. It is admitted only where all of this holds:
//
//   - the leg meets an unmarked way after it: a leg that never leaves marked
//     ways has no run, since the run joins the location to the first unmarked
//     way (`FR-126`, `RD-057`);
//   - no edge of it crosses a marked area, which is #253's to read (`FR-128`)
//     and so refuses until it does;
//   - its marked length, measured along the geometry the tables hold, is no
//     more than the least that joins the location to an unmarked way, measured
//     the same way (AccessMarkings.Run). A least that is undefined admits
//     nothing.
//
// An admitted run admits the marked ways it runs along and the marked barriers
// on them, and one barrier more: the one at the node the run ends at, where it
// meets the unmarked way (RunMeasure.Exit) — a gate at the end of a private
// road — which the run's last edge and the first edge after it are both found
// passing. It is the same barrier, passed once, on the run's own way. A barrier
// the first edge after the run passes anywhere else is in transit, though it
// lie on the run's way and within the tolerance of its stretch: a way that
// meets the road twice puts its second meeting there. Every other crossing is
// in transit and refuses the leg, and so does every crossing of a run not
// admitted.

// legEnds says which ends of a leg are locations the user entered. A stopping
// position the system chose is not one (`RD-052`, `RD-061`), and #256 passes
// false for it.
type legEnds struct {
	fromEntered  bool
	toEntered    bool
	fromUserStop bool
	toUserStop   bool
}

// accessRun holds the ways that must stay open and the node, if
// established, where the driver can take another way out. The first
// way is always the one the provider placed the entered end on.
type accessRun struct {
	entry   int64
	segment int
	ways    []int64
}

// checkRuns records which crossings refuse the answer, what to avoid
// and which ways a retry must leave open at each entered end (#336).
func (p *Planner) checkRuns(ctx context.Context, a *answer, ends legEnds) error {
	edges, crossings := a.edges, a.crossings
	if len(crossings) == 0 {
		return nil
	}

	admitted := make([]bool, len(crossings))

	// An end's run is the edges from it; at the leg's far end that is its
	// edges reversed, so one reading serves both.
	var (
		places []place
		run    = [2][]int{}
	)

	for side, entered := range []bool{ends.fromEntered, ends.toEntered} {
		if !entered {
			continue
		}

		order := edgeOrder(len(edges), side == 1)

		k := 0
		for k < len(order) && hasKind(crossings, order[k], "way") {
			k++
		}

		if k == 0 {
			continue
		}

		run[side] = order[:k]

		if k == len(order) || slices.ContainsFunc(order[:k], func(e int) bool { return hasKind(crossings, e, "area") }) {
			continue
		}

		access := &a.runs[side]
		measure, err := p.markings.Run(ctx, travelled(edges, order[:k], side == 1))
		switch {
		case errors.Is(err, ErrNoLeastRun):
			continue
		case err != nil:
			return err
		case !measurable(measure.Marked) || !measurable(measure.Least):
			// A length that is not one is no bound.
			continue
		}

		// Require exactly one positive placement, even on the same way.
		if measure.Entry < 0 || measure.EntrySegment < 0 || (measure.Entry == 0) == (measure.EntrySegment == 0) {
			continue
		}
		access.entry, access.segment = measure.Entry, measure.EntrySegment
		if measure.Marked > measure.Least {
			// Ask again keeping off the ways of the run the least does not
			// use; never the location's own way, where every run starts.
			if len(measure.LeastWays) == 0 || slices.ContainsFunc(measure.LeastWays, func(w int64) bool { return w <= 0 }) {
				continue
			}
			access.ways = append([]int64{edges[order[0]].WayID}, measure.LeastWays...)
			for _, e := range order[1:k] {
				if w := edges[e].WayID; w != edges[order[0]].WayID && !slices.Contains(measure.LeastWays, w) {
					places = append(places, place{at: onEdge(edges[e]), ways: []int64{w}})
				}
			}

			continue
		}

		for _, e := range order[:k] {
			access.ways = append(access.ways, edges[e].WayID)
		}

		last, after := order[k-1], order[k]

		for j, c := range crossings {
			switch {
			case slices.Contains(order[:k], c.Edge) && (c.Kind == "way" || c.Kind == "barrier"):
				admitted[j] = true
			case c.Edge == after && c.Kind == "barrier" && measure.Exit != 0 && c.OSMID == measure.Exit && passes(crossings, last, c.OSMID):
				admitted[j] = true
			}
		}
	}

	var (
		refused    []Crossing
		runRefused bool
	)

	for j, c := range crossings {
		if admitted[j] {
			continue
		}

		refused = append(refused, c)

		// The stretch a run was not admitted along is never avoided whole: its
		// own ways are the location's way out, and the longer-than-least case
		// above names what to avoid on it.
		if slices.Contains(run[0], c.Edge) || slices.Contains(run[1], c.Edge) {
			runRefused = true

			continue
		}

		switch c.Kind {
		case "way", "area":
			// A point on a crossing edge can lead to a detour around
			// an area. It need not lie inside the polygon itself.
			places = append(places, place{transit: featureOf(c), at: onEdge(edges[c.Edge]), ways: []int64{edges[c.Edge].WayID}})
		case "barrier":
			places = append(places, place{transit: featureOf(c), at: c.At, ways: barrierWays(edges, crossings, c.OSMID)})
		}
	}

	// If we cannot establish the required run, even avoiding a separate
	// transit marking could close it. Leave no retry to send.
	for side, indices := range run {
		if len(indices) != 0 && len(a.runs[side].ways) == 0 {
			places = nil
		}
	}
	a.refused, a.places, a.runRefused = refused, places, runRefused
	return nil
}

// One journey's evidence, indexed by requested location. The same
// intermediate must be reachable on arrival and departure. Keep even
// an unmarked end: a later private run contradicts a previously clear
// entrance and would invalidate earlier warning candidates too.
type entrances map[Point]entrance

func (e entrances) hold(leg *Leg, from, to LegEnd) error {
	start, end := e[from.At], e[to.At]
	if (start.areaCheck && leg.Shape[0] != start.point) ||
		(end.areaCheck && leg.Shape[len(leg.Shape)-1] != end.point) {
		return fmt.Errorf("%w: inconsistent entrance during area avoidance", ErrCrossesMarking)
	}
	// FR-127 only admits a warned leg at the exact chosen stop.
	if leg.warnedShort(from, to) {
		return fmt.Errorf("%w: warned leg falls short of a chosen stop", ErrCrossesMarking)
	}
	leg.areaFrom, leg.areaTo = start.areaCheck, end.areaCheck
	return nil
}

type entrance struct {
	point     Point
	areaCheck bool
	way, node int64
	segment   int
	ways      map[int64]bool
}

func (e entrances) observe(locations [2]Point, a *answer, retry bool) error {
	// The check identifies an intersecting edge but cannot yet establish
	// a run inside an area (#293). Preserve both exact placements through
	// every retry and later visit. Otherwise excluding the crossing road
	// can move an unmarked end across a wall inside the drift tolerance.
	area := slices.ContainsFunc(a.crossings, func(c Crossing) bool { return c.Kind == "area" })
	for side, point := range [2]Point{a.shape[0], a.shape[len(a.shape)-1]} {
		run, loc := a.runs[side], locations[side]
		var way int64
		if len(run.ways) != 0 {
			way = run.ways[0]
		}

		known, seen := e[loc]
		if seen && (area || known.areaCheck) && point != known.point {
			return errUnproven
		}
		switch {
		case !seen:
			known = entrance{point: point, way: way, node: run.entry, segment: run.segment}
		case known.way == 0 && way == 0:
			// No run to compare. Still retain any area constraint below.
		case known.way != 0 && way == 0 && !retry && len(a.refused) != 0:
			// A refused first answer may miss the previous leg's entrance.
			// Keep its transit exclusions for a retry, but never warn it
			// or replace the driveway that retry must protect.
			a.runRefused = true
			continue
		case point != known.point || run.entry != known.node || run.segment != known.segment:
			return errUnproven
		case known.way != way && run.entry == 0:
			// Segment numbers are local to a way. Only nodes can be shared.
			return errUnproven
		}

		known.areaCheck = known.areaCheck || area
		if way != 0 && known.ways == nil {
			known.ways = make(map[int64]bool)
		}
		for _, w := range run.ways {
			known.ways[w] = true
		}
		e[loc] = known
	}
	return nil
}

// edgeOrder is the leg's edge indices from one end: from its start, or from
// its far end backwards.
func edgeOrder(n int, fromFarEnd bool) []int {
	order := make([]int, n)
	for i := range order {
		if fromFarEnd {
			order[i] = n - 1 - i
		} else {
			order[i] = i
		}
	}

	return order
}

// travelled is the run's edges in the order travelled away from the location:
// at the far end, each stretch reversed.
func travelled(edges []Edge, order []int, fromFarEnd bool) []Edge {
	out := make([]Edge, len(order))

	for i, e := range order {
		shape := slices.Clone(edges[e].Shape)
		if fromFarEnd {
			slices.Reverse(shape)
		}

		out[i] = Edge{WayID: edges[e].WayID, Shape: shape}
	}

	return out
}

// measurable reports whether m is a length: finite and not negative.
func measurable(m float64) bool { return !math.IsNaN(m) && !math.IsInf(m, 0) && m >= 0 }

func hasKind(crossings []Crossing, edge int, kind string) bool {
	return slices.ContainsFunc(crossings, func(c Crossing) bool { return c.Edge == edge && c.Kind == kind })
}

// passes reports whether edge is found passing the barrier node.
func passes(crossings []Crossing, edge int, node int64) bool {
	return slices.ContainsFunc(crossings, func(c Crossing) bool {
		return c.Edge == edge && c.Kind == "barrier" && c.OSMID == node
	})
}

// onEdge is the point the provider is asked to avoid for an edge: the middle
// of its longest segment, which lies on the edge's own way and as far from the
// segment's ends as any point of it. It is not thereby at no junction. A
// provider may map a point near a junction to the junction and keep a route
// off every road there — Valhalla does within its node snap tolerance, so on
// an edge whose longest segment is shorter than twice that, the point is
// mapped to an end of the edge and the roads at that end are kept off with it
// (`internal/valhalla`'s Excluded cites where). What a provider keeps off for
// the point is therefore never assumed: a no-route answer is believed only
// where the provider names the edge's way alone (noRouteShown). The middle is
// the mean of the segment's ends, which lies on the segment to within far less
// than any road's width at a segment's length.
func onEdge(e Edge) Point {
	best, at := -1.0, 0

	for i := range len(e.Shape) - 1 {
		a, b := e.Shape[i], e.Shape[i+1]
		if d := (a.Latitude-b.Latitude)*(a.Latitude-b.Latitude) + (a.Longitude-b.Longitude)*(a.Longitude-b.Longitude); d > best {
			best, at = d, i
		}
	}

	a, b := e.Shape[at], e.Shape[at+1]

	return Point{Latitude: (a.Latitude + b.Latitude) / 2, Longitude: (a.Longitude + b.Longitude) / 2}
}
