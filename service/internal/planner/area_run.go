package planner

import (
	"context"
	"errors"
	"slices"
)

// AreaRunMeasure identifies the outward run's ways in travel order.
// Admitted indexes only observations fully accounted for by that run.
type AreaRunMeasure struct {
	RunMeasure
	Ways     []int64
	Admitted []int
}

// AreaRunChecker measures a restricted prefix of the entire outward leg.
// Exit may be zero at an interior cut. The store must prove a positive
// unrestricted continuation and reconcile every admitted contact.
type AreaRunChecker interface {
	AreaRun(context.Context, []Edge, []Crossing) (AreaRunMeasure, error)
}

// checkAreaRun returns false only where the ordinary way check still
// applies. A later area on the first unmarked road may be pure transit.
func (p *Planner) checkAreaRun(ctx context.Context, a *answer, order []int, k, side int, admitted []bool) (bool, error) {
	checker, ok := p.markings.(AreaRunChecker)
	if !ok || k == len(order) {
		return false, nil
	}
	onRun := slices.ContainsFunc(order[:k], func(i int) bool { return hasKind(a.crossings, i, "area") })
	if !onRun && !hasKind(a.crossings, order[k], "area") {
		return false, nil
	}

	edges := travelled(a.edges, order, side == 1)
	hits := slices.Clone(a.crossings)
	// A reversal is its own inverse, for edge and observation indices alike.
	if side == 1 {
		slices.Reverse(hits)
		for i := range hits {
			hits[i].Edge = order[hits[i].Edge]
		}
	}
	m, err := checker.AreaRun(ctx, edges, hits)
	if errors.Is(err, ErrNoLeastRun) {
		return onRun, nil
	}
	if err != nil {
		return true, err
	}
	if !m.valid(edges, hits, k) {
		return true, nil
	}

	// Two endpoint proofs cannot divide an edge without cut offsets.
	if side == 1 && len(a.runs[0].ways)+len(m.Ways) > len(edges) {
		return true, errUnproven
	}
	original := func(i int) int {
		if side == 1 {
			return len(hits) - 1 - i
		}
		return i
	}
	for _, i := range m.Admitted {
		if admitted[original(i)] {
			return true, errUnproven
		}
	}
	for _, i := range m.Admitted {
		admitted[original(i)] = true
	}
	a.runs[side] = accessRun{entry: m.Entry, segment: m.EntrySegment, ways: slices.Clone(m.Ways)}
	return true, nil
}

func (m AreaRunMeasure) valid(edges []Edge, hits []Crossing, marked int) bool {
	if !measurable(m.Marked) || !measurable(m.Least) || m.Marked <= 0 || m.Marked > m.Least ||
		m.Entry < 0 || m.EntrySegment < 0 || (m.Entry == 0) == (m.EntrySegment == 0) || m.Exit < 0 ||
		len(m.Ways) == 0 || len(m.Ways) > len(edges) {
		return false
	}

	// Each restricted edge needs its own observation. A barrier alone
	// cannot extend the prefix. Clear travel can begin within its last edge.
	n := len(m.Ways)
	// An independently marked way has no clear suffix. If the run
	// finishes on one, the next edge must be able to witness the exit.
	if hasKind(hits, n-1, "way") && (n == len(edges) || hasKind(hits, n, "way")) {
		return false
	}
	if n < marked {
		return false
	}
	for i, w := range m.Ways {
		if w <= 0 || w != edges[i].WayID {
			return false
		}
	}
	seen := make([]bool, len(hits))
	covered := make([]bool, n)
	type feature struct {
		kind, typ string
		id        int64
	}
	boundary := map[feature]bool{}
	for _, i := range m.Admitted {
		if i < 0 || i >= len(hits) || seen[i] {
			return false
		}
		seen[i] = true
		h := hits[i]
		if h.Edge < 0 || h.Edge >= len(edges) {
			return false
		}
		if h.Edge >= n {
			duplicate := h.Kind == "area" || h.Kind == "barrier" && h.OSMID == m.Exit
			if h.Edge != n || m.Exit == 0 || !duplicate {
				return false
			}
			continue
		}
		if h.Edge == n-1 {
			boundary[feature{h.Kind, h.OSMType, h.OSMID}] = true
		}
		switch h.Kind {
		case "way":
			if h.OSMID != m.Ways[h.Edge] {
				return false
			}
			covered[h.Edge] = true
		case "area":
			covered[h.Edge] = true
		case "barrier": // A barrier alone never establishes coverage.
		default:
			return false
		}
	}
	for i, h := range hits {
		// The same boundary feature may be observed on both incident edges.
		if seen[i] && h.Edge == n && !boundary[feature{h.Kind, h.OSMType, h.OSMID}] {
			return false
		}
		if h.Edge < n && h.Kind == "way" && !seen[i] {
			return false
		}
	}
	return !slices.Contains(covered, false)
}
