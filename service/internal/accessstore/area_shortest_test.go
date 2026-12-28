package accessstore

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func leastRoad(way, a, b int64, m float64) areaPart {
	return areaPart{way: way, seg: 1, part: 1, a: a, b: b, hi: 1, metres: m, highway: true}
}

func leastGraph(parts ...areaPart) areaGraph {
	g := areaGraph{ways: make(map[int64][]areaPart), unknown: make(map[int64]bool)}
	for _, p := range parts {
		g.ways[p.way] = append(g.ways[p.way], p)
	}
	return g
}

func TestAreaLeastCuts(t *testing.T) {
	left := leastRoad(1, 10, 11, 5)
	left.hi = .2
	mid := leastRoad(1, 10, 11, 12)
	mid.part, mid.lo, mid.hi, mid.areas = 2, .2, .8, []string{"w1", "r2"}
	right := leastRoad(1, 10, 11, 5)
	right.part, right.lo = 3, .8
	g := leastGraph(left, mid, right)
	g.unknown[10] = true // beyond a clear portion
	for _, to := range []float64{mid.lo, mid.hi} {
		got, err := g.least(t.Context(), areaStep{mid, .6, to}, 8, 4)
		if err != nil || got != 4 {
			t.Fatalf("toward %v: got %v, %v", to, got, err)
		}
	}
	// Another way with the same cut ordinal and source nodes cannot supply an exit.
	right.way = 2
	left.highway = false
	g = leastGraph(left, mid, right)
	if _, err := g.least(t.Context(), areaStep{mid, .6, .8}, 8, 4); !errors.Is(err, planner.ErrNoLeastRun) {
		t.Fatalf("unproven exit: %v", err)
	}
}

func TestAreaLeastBranches(t *testing.T) {
	start := leastRoad(1, 1, 2, 20)
	start.marked = true
	long := leastRoad(2, 2, 3, 10)
	short := leastRoad(3, 3, 2, 2)
	tail := leastRoad(4, 4, 3, 3)
	long.areas, short.areas, tail.marked = []string{"r1"}, []string{"w2"}, true
	g := leastGraph(start, long, short, tail, leastRoad(5, 1, 5, 1), leastRoad(6, 4, 6, 1))
	step := areaStep{start, .75, 0}
	got, err := g.least(t.Context(), step, 15, 5)
	if err != nil || got != 10 {
		t.Fatalf("shorter branch: %v, %v", got, err)
	}
	g.unknown[1] = true // farther than the settled exit
	if _, err = g.least(t.Context(), step, 15, 5); !errors.Is(err, planner.ErrNoLeastRun) {
		t.Fatalf("unknown branch: %v", err)
	}
}

func TestAreaLeastOrder(t *testing.T) {
	a, b, c := leastRoad(1, 1, 2, 1e16), leastRoad(2, 2, 3, 1), leastRoad(3, 3, 4, 1)
	a.marked, b.marked, c.marked = true, true, true
	g := leastGraph(a, b, c, leastRoad(4, 4, 5, 1))
	got, err := g.least(t.Context(), areaStep{a, 0, 1}, 0, a.metres)
	if err != nil || got != a.metres {
		t.Fatalf("outward sum: %v, %v", got, err)
	}
	got, err = g.least(t.Context(), areaStep{c, 1, 0}, 1, 0)
	if err != nil || got != 0 {
		t.Fatalf("already at exit: %v, %v", got, err)
	}
}

func TestAreaLeastInvalid(t *testing.T) {
	a := leastRoad(1, 1, 2, math.MaxFloat64)
	a.marked = true
	b := leastRoad(2, 2, 3, math.MaxFloat64)
	b.marked = true
	clear := leastRoad(3, 3, 4, 1)
	step := areaStep{a, 0, 1}
	for _, m := range []float64{0, -1, math.Inf(1), math.NaN(), math.MaxFloat64} {
		b.metres = m
		g := leastGraph(a, b, clear)
		if _, err := g.least(t.Context(), step, 0, a.metres); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatalf("branch %v: %v", m, err)
		}
	}
	g := leastGraph(a, leastRoad(4, 2, 5, 1))
	for _, m := range []float64{0, -1, math.Inf(1), math.NaN()} {
		if _, err := g.least(t.Context(), step, 0, m); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatalf("seed %v: %v", m, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := g.least(ctx, step, 0, a.metres); err == nil {
		t.Fatal("cancelled search succeeded")
	}
}

func TestAreaLeastRequiresExitEvidence(t *testing.T) {
	p := leastRoad(1, 1, 2, 10)
	p.areas = []string{"r1"}
	step := areaStep{p, .2, 1}
	next := leastRoad(2, 1, 3, 3)
	next.marked = true
	other := leastRoad(3, 2, 4, 0)
	for _, g := range []areaGraph{
		leastGraph(p, next),
		leastGraph(p, other),
		leastGraph(next, leastRoad(4, 1, 5, 1)),
		leastGraph(p, p, leastRoad(4, 1, 5, 1)),
	} {
		if _, err := g.least(t.Context(), step, 2, 8); !errors.Is(err, planner.ErrNoLeastRun) {
			t.Fatalf("invalid proof: %v", err)
		}
	}
	g := leastGraph(p, next, leastRoad(4, 3, 5, 1))
	got, err := g.least(t.Context(), step, 2, 8)
	if err != nil || got != 5 {
		t.Fatalf("behind the start through a marked way: %v, %v", got, err)
	}
}
