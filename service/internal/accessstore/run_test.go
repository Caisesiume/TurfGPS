package accessstore

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// measure's reading of a run, against networks written out here. The SQL that
// gives it the numbers is `migrations/0004_access_run.sql`, held by its
// verify file and, with the engine, by `exclusion_integration_test.go`.

// A private road w1 (nodes 1, 2, 3) continuing as w2 (3, 4) to an exit at 4,
// and, the other way, w0 (5, 1) to an exit at 5. The run's first point lies
// on w1's first segment, 0.1 m from node 1 and 0.7 m from node 2. The lengths
// are chosen so no sum of them is exact in binary.
func network() map[int64]runWay {
	return map[int64]runWay{
		1: {nodes: []int64{1, 2, 3}, segments: []float64{0.8, 0.3}},
		2: {nodes: []int64{3, 4}, segments: []float64{0.7}, exits: []int64{4}},
		0: {nodes: []int64{5, 1}, segments: []float64{2.9}, exits: []int64{5}},
	}
}

var start = runPoint{segment: 0, back: 0.1, ahead: 0.7, segments: []int32{1}}

// edges is a run along the ways given, two points each; only the way ids and
// the edge count matter to measure, which reads the points' placement.
func edges(ways ...int64) []planner.Edge {
	out := make([]planner.Edge, len(ways))
	for i, w := range ways {
		out[i] = planner.Edge{WayID: w, Shape: []planner.Point{{}, {}}}
	}

	return out
}

func at(v int) runPoint { return runPoint{vertex: v} }

func TestALegAlongTheLeastRunMeasuresExactlyTheLeast(t *testing.T) {
	t.Parallel()

	// Out by w1 and w2 to node 4: 0.7 + 0.3 + 0.7, the least, since the way
	// back by w0 is 0.1 + 2.9.
	got, err := measure(edges(1, 2), []runPoint{start, at(2), at(0), at(1)}, network())
	if err != nil {
		t.Fatalf("measure: %v", err)
	}

	if got.Marked != got.Least {
		t.Fatalf("the run along the least measures %.17g against a least of %.17g, want exactly equal", got.Marked, got.Least)
	}

	// Summed at run time, in path order: a constant expression is exact.
	a, b, c := 0.7, 0.3, 0.7
	if want := a + b + c; got.Least != want {
		t.Errorf("the least is %.17g, want %.17g", got.Least, want)
	}

	if !slices.Equal(got.LeastWays, []int64{1, 2}) {
		t.Errorf("the least runs along %v, want w1 then w2", got.LeastWays)
	}

	if got.Exit != 4 {
		t.Errorf("the run's exit is node %d, want node 4, where it ends", got.Exit)
	}
}

func TestRunEntryRequiresOneSegmentEndpoint(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		first runPoint
		want  int64
	}{
		{start, 0},
		{runPoint{ahead: 0.8, exactVertex: true, segments: []int32{1}, vertices: []int32{1}}, 1},
		{runPoint{vertex: 1, back: 0.8, exactVertex: true, segments: []int32{1, 2}, vertices: []int32{2}}, 2},
	} {
		got, err := measure(edges(1, 2), []runPoint{tc.first, at(2), at(0), at(1)}, network())
		if err != nil || got.Entry != tc.want {
			t.Errorf("start %+v gave entry %d (%v), want node %d", tc.first, got.Entry, err, tc.want)
		}
	}
}

func TestRunEntryOrderedTrace(t *testing.T) {
	t.Parallel()
	n := map[int64]runWay{6: {nodes: []int64{100, 20, 30, 101}, segments: []float64{61, 111, 127}, exits: []int64{20}}}
	direct := runPoint{ahead: 61, exactVertex: true, segments: []int32{1}, vertices: []int32{1}}
	bent := runPoint{segment: 2, vertex: 3, back: 127, exactVertex: true, segments: []int32{3}, vertices: []int32{4}}
	for _, tc := range []struct {
		start  runPoint
		steps  int
		node   int64
		length float64
	}{
		{direct, 1, 100, 61},
		{bent, 2, 101, 238},
	} {
		got, err := measure(edges(6), []runPoint{tc.start, at(1)}, n)
		if err != nil || got.Entry != tc.node || got.Marked != tc.length || got.Least != tc.length {
			t.Errorf("measured %+v (%v), want node %d and %v m", got, err, tc.node, tc.length)
		}
		tail := []runPoint{vertexMatches(2)}
		if tc.steps == 2 {
			tail = []runPoint{vertexMatches(3), vertexMatches(2)}
		}
		wrong := []runPoint{vertexMatches(3), vertexMatches(2)}
		if tc.steps == 2 {
			wrong = wrong[1:]
		}
		if end, ok := tc.start.traceEnd(wrong); ok && end == 1 {
			t.Errorf("node %d reached exit 20 with %d steps, want %d", tc.node, len(wrong), tc.steps)
		}
		if end, ok := tc.start.traceEnd(tail); !ok || end != 1 {
			t.Errorf("node %d must be exactly %d trace steps from exit 20", tc.node, tc.steps)
		}
	}
	trim := runPoint{segment: 1}
	forward, f := trim.traceEnd([]runPoint{vertexMatches(3), vertexMatches(4)})
	back, b := trim.traceEnd([]runPoint{vertexMatches(2), vertexMatches(1)})
	_, skipped := trim.traceEnd([]runPoint{vertexMatches(1)})
	_, ambiguous := trim.traceEnd([]runPoint{vertexMatches(2, 3)})
	if !f || forward != 3 || !b || back != 0 || skipped || ambiguous {
		t.Error("trimmed trace must include both vertices in one direction")
	}
}

func vertexMatches(indices ...int32) runPoint { return runPoint{vertices: indices} }

func TestRunCompetingExits(t *testing.T) {
	t.Parallel()
	// Z,A,H,B,C in source order. The traces from H to Z and C can
	// decode identically, even though C costs more than Z (#336).
	for _, reverse := range []bool{false, true} {
		nodes := []int64{1, 2, 3, 4, 5}
		lengths := []float64{0.097235, 60.747893, 60.772201, 0.102691}
		short, long := lengths[1]+lengths[0], lengths[2]+lengths[3]
		a, z, b, c := int32(2), int32(1), int32(4), int32(5)
		if reverse {
			slices.Reverse(nodes)
			slices.Reverse(lengths)
			a, z, b, c = b, c, a, z
		}
		n := map[int64]runWay{6: {nodes: nodes, segments: lengths, exits: []int64{1, 5}}}
		h := runPoint{vertex: 2, segment: 1, back: lengths[1], exactVertex: true, segments: []int32{2, 3}, vertices: []int32{3}}
		for _, tc := range []struct {
			name       string
			bend, exit runPoint
			want       int64
			length     float64
		}{
			{"both ordered", vertexMatches(a, b), vertexMatches(z, c), 0, 0},
			{"adjacent at both steps", vertexMatches(a, b, c), vertexMatches(z, b, c), 0, 0},
			{"adjacent at bend", vertexMatches(a, b, c), vertexMatches(z, c), 0, 0},
			{"adjacent at exit", vertexMatches(a, b), vertexMatches(z, b, c), 0, 0},
			{"only unresolved", vertexMatches(b, c), vertexMatches(c), 0, 0},
			{"ruled out at exit", vertexMatches(a, b, c), vertexMatches(z), 1, short},
			{"unique Z", vertexMatches(a), vertexMatches(z), 1, short},
			{"unique C", vertexMatches(b), vertexMatches(c), 5, long},
		} {
			got, err := measureTrace(edges(6), []runPoint{h, tc.bend, tc.exit}, []int{3}, n)
			if tc.want == 0 {
				if !errors.Is(err, planner.ErrNoLeastRun) {
					t.Errorf("%s reverse=%t measured %+v (%v), want ErrNoLeastRun", tc.name, reverse, got, err)
				}
			} else if err != nil || got.Entry != 3 || got.Exit != tc.want || got.Marked != tc.length || got.Least != short {
				t.Errorf("%s reverse=%t measured %+v (%v), want exit %d at %v m against %v m", tc.name, reverse, got, err, tc.want, tc.length, short)
			}
		}
	}
}

func TestRunRepeatedVertices(t *testing.T) {
	t.Parallel()
	// Z,A,H,B,D,C (#336). B and D decode to A, C decodes to Z.
	// One copy of A rules out the longer walk. Two allow both.
	for _, reverse := range []bool{false, true} {
		nodes := []int64{1, 2, 3, 4, 5, 6}
		lengths := []float64{60.748, 60.772, 60.772, 0.045, 60.791}
		z, a, h, b, d, c := int32(1), int32(2), int32(3), int32(4), int32(5), int32(6)
		if reverse {
			slices.Reverse(nodes)
			slices.Reverse(lengths)
			z, a, h, b, d, c = c, d, b, h, a, z
		}
		n := map[int64]runWay{
			6: {nodes: nodes, segments: lengths, exits: []int64{1, 6}},
			7: {nodes: []int64{7, 3}, segments: []float64{1}},
		}
		home := runPoint{vertex: int(h) - 1, segment: int(h) - 2, back: lengths[h-2], exactVertex: true, segments: []int32{h - 1, h}, vertices: []int32{h}}
		for _, later := range []bool{false, true} {
			for _, tc := range []struct {
				name       string
				bend, exit runPoint
				copies     int
				refuse     bool
			}{
				{"short alone", vertexMatches(a, b, d), vertexMatches(z, c), 1, false},
				{"hidden step", vertexMatches(a, b, d), vertexMatches(z, c), 2, true},
				{"partial collapse", vertexMatches(a, b, d), vertexMatches(z, c), 3, true},
				{"dead prefix", vertexMatches(a, b, d), vertexMatches(z), 3, false},
				{"stationary copies", vertexMatches(a), vertexMatches(z), 3, false},
			} {
				bend := tc.bend
				bend.repeats = tc.copies - 1
				trace := []runPoint{home, bend, tc.exit}
				run, ends := edges(6), []int{3}
				if later {
					first := runPoint{exactVertex: true, ahead: 1, segments: []int32{1}, vertices: []int32{1}}
					trace = append([]runPoint{first, vertexMatches(2)}, trace...)
					run, ends = edges(7, 6), []int{2, 5}
				}
				m, err := measureTrace(run, trace, ends, n)
				if tc.refuse {
					if !errors.Is(err, planner.ErrNoLeastRun) {
						t.Errorf("%s reverse=%t later=%t measured %+v (%v), want ErrNoLeastRun", tc.name, reverse, later, m, err)
					}
				} else if err != nil || m.Exit != 1 || m.Marked != m.Least {
					t.Errorf("%s reverse=%t later=%t measured %+v (%v), want Z at the least", tc.name, reverse, later, m, err)
				}
			}
		}
	}
}

func TestRunRepeatedTrim(t *testing.T) {
	t.Parallel()
	// The trim lies just inside segment 3. A repeated first point can
	// consume vertex 4 before the next distinct point reaches 5.
	trim := runPoint{segment: 2, vertices: []int32{4}}
	tail := []runPoint{vertexMatches(3, 5), vertexMatches(2, 6)}
	if end, ok := trim.traceEnd(tail); !ok || end != 1 {
		t.Errorf("single trim reached %d (%t), want vertex 2", end, ok)
	}
	trim.repeats = 1
	if end, ok := trim.traceEnd(tail); ok {
		t.Errorf("repeated trim certified vertex %d despite competing walk", end+1)
	}
	if _, ok := trim.traceEnd(nil); ok {
		t.Error("stationary trim cannot prove an exit")
	}
}

// Check all prefix states on five vertices against literal stay/advance
// choices, including paths that converge with different ambiguity evidence.
func TestRunRepeatedPrefixInvariant(t *testing.T) {
	t.Parallel()
	for code := 0; code < 3*3*3*3*3; code++ {
		from := tracePositions{}
		for v, n := 0, code; v < 5; v, n = v+1, n/3 {
			if n%3 != 0 {
				from[v] = n%3 == 2
			}
		}
		for mask := 0; mask < 1<<5; mask++ {
			var step runPoint
			for i := range 5 {
				if mask&(1<<i) != 0 {
					step.vertices = append(step.vertices, int32(i+1))
				}
			}
			for _, dir := range []int{-1, 1} {
				want := tracePositions{}
				for v, unresolved := range from {
					to := v + dir
					if step.hasVertex(to) {
						want[to] = unresolved || step.hasAdjacentVertex(to)
					}
				}
				for copies := 1; copies <= 5; copies++ {
					step.repeats = copies - 1
					if got := step.follow(from, dir, false); !maps.Equal(got, want) {
						t.Fatalf("from %v, matches %v, dir %d, copies %d: got %v, want %v", from, step.vertices, dir, copies, got, want)
					}
					// Extend the reference by exactly one duplicate.
					more := maps.Clone(want)
					for v := range want {
						if step.hasVertex(v + dir) {
							more[v+dir] = true
						}
					}
					want = more
				}
			}
		}
	}
}

func TestRunRepeatedStopsAtGap(t *testing.T) {
	t.Parallel()
	step := vertexMatches(2, 3, 4, 6)
	step.repeats = 1 << 30
	got := step.follow(tracePositions{0: false}, 1, false)
	if !maps.Equal(got, tracePositions{1: true, 2: true, 3: true}) {
		t.Errorf("repeated step reached %v, want vertices 2 through 4", got)
	}
}

func TestRunLaterEdgeEndsAtItsOwnExit(t *testing.T) {
	t.Parallel()
	n := map[int64]runWay{6: {nodes: []int64{100, 20, 30, 40, 101}, segments: []float64{61, 61, 111, 127}, exits: []int64{20, 101}}}
	h := runPoint{ahead: 61, exactVertex: true, segments: []int32{1}, vertices: []int32{1}}
	// J and D both decode to J. The nearest vertex at both ends of
	// the second edge would charge zero and report J as its exit.
	j := vertexMatches(2, 5)
	b, c := vertexMatches(3), vertexMatches(4)
	trace := []runPoint{h, j, j, b, c, j}
	got, err := measureTrace(edges(6, 6), trace, []int{2, 6}, n)
	if err != nil || got.Exit != 101 || got.Marked != 360 || got.Least != 61 {
		t.Errorf("later bend measured %+v (%v), want 360 m to D against 61 m to J", got, err)
	}
	direct, err := measureTrace(edges(6), trace[:2], []int{2}, n)
	if err != nil || direct.Exit != 20 || direct.Marked != direct.Least {
		t.Errorf("direct exit measured %+v (%v), want J at the least", direct, err)
	}
	stationary, err := measureTrace(edges(6, 6), trace[:3], []int{2, 3}, n)
	if err != nil || stationary.Exit != 20 || stationary.Marked != direct.Marked {
		t.Errorf("stationary end at J gave %+v (%v)", stationary, err)
	}
	for _, tail := range [][]runPoint{{vertexMatches(2, 3)}, {j, c, b, j}, {j, b, j}, {c, b, c, j}, {j, b, c, vertexMatches(2)}} {
		got, err := measureTrace(edges(6, 6), append([]runPoint{h, j}, tail...), []int{2, 2 + len(tail)}, n)
		if !errors.Is(err, planner.ErrNoLeastRun) {
			t.Errorf("invalid second edge measured %+v (%v)", got, err)
		}
	}
}

func TestRunLaterEdgeBackwardsOnAnotherWay(t *testing.T) {
	t.Parallel()
	n := network()
	n[2] = runWay{nodes: []int64{4, 6, 3}, segments: []float64{0.4, 0.3}, exits: []int64{4}}
	trace := []runPoint{start, vertexMatches(2), vertexMatches(3), vertexMatches(3), vertexMatches(2), vertexMatches(1)}
	got, err := measureTrace(edges(1, 2), trace, []int{3, 6}, n)
	if err != nil || got.Exit != 4 || got.Marked != got.Least {
		t.Errorf("reverse traversal of second way gave %+v (%v), want least exit 4", got, err)
	}
}

// Candidate indices are one-based as returned by PostGIS. A segment
// may enter the rounding envelope even if both vertices are outside.
func TestRunEntryCollision(t *testing.T) {
	t.Parallel()
	n := map[int64]runWay{6: {nodes: []int64{100, 20, 30, 101}, segments: []float64{10, 6, 8}, exits: []int64{20}}}
	for _, tc := range []struct {
		name    string
		first   runPoint
		node    int64
		segment int
	}{
		{"near vertex", runPoint{ahead: 10, exactVertex: true, segments: []int32{1, 3}, vertices: []int32{1, 4}}, 0, 0},
		{"near segment", runPoint{ahead: 10, exactVertex: true, segments: []int32{1, 3}, vertices: []int32{1}}, 0, 0},
		{"interior collision", runPoint{back: 5, ahead: 5, segments: []int32{1, 3}}, 0, 0},
		{"collapsed neighbour", runPoint{ahead: 10, exactVertex: true, segments: []int32{1}, vertices: []int32{1, 2}}, 0, 0},
		{"missing placement", runPoint{}, 0, 0},
		{"inconsistent endpoint", runPoint{vertex: 1, ahead: 10, exactVertex: true, segments: []int32{1, 2}, vertices: []int32{2}}, 0, 0},
		{"wrong nearest", runPoint{back: 5, ahead: 5, segments: []int32{3}}, 0, 0},
		{"isolated interior", runPoint{back: 5, ahead: 5, segments: []int32{1}}, 0, 1},
		{"isolated vertex", runPoint{ahead: 10, exactVertex: true, segments: []int32{1}, vertices: []int32{1}}, 100, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := measure(edges(6), []runPoint{tc.first, at(1)}, n)
			if tc.node == 0 && tc.segment == 0 {
				if !errors.Is(err, planner.ErrNoLeastRun) {
					t.Errorf("ambiguous snap gave entry %d, segment %d (%v), want ErrNoLeastRun", got.Entry, got.EntrySegment, err)
				}
			} else if err != nil || got.Entry != tc.node || got.EntrySegment != tc.segment {
				t.Errorf("valid placement got node %d segment %d (%v), want %d/%d", got.Entry, got.EntrySegment, err, tc.node, tc.segment)
			}
		})
	}
}

// The lowest segment wins ties in access_run_points. A zero distance
// on that segment alone cannot identify node 100 rather than 101.
func TestRunEntryNeedsMoreThanTheNearestSegment(t *testing.T) {
	t.Parallel()
	n := map[int64]runWay{
		6: {nodes: []int64{100, 20, 30, 101}, segments: []float64{10, 6, 8}, exits: []int64{20}},
		7: {nodes: []int64{100, 40}, segments: []float64{10}, exits: []int64{40}},
	}
	for _, s := range []runPoint{{ahead: 10}, {segment: 2, back: 8}} {
		got, err := measure(edges(6), []runPoint{s, at(1)}, n)
		if !errors.Is(err, planner.ErrNoLeastRun) || got.Entry != 0 {
			t.Fatalf("nearest segment alone identified entry %d (%v), want no junction proof", got.Entry, err)
		}
	}
}

// TestTheRunsExitIsTheNodeItEndsAt: a way that meets unmarked ways at both its
// ends, nodes 1 and 3, gives as the run's exit the one the run ends at, never
// the other (#270's S1).
func TestTheRunsExitIsTheNodeItEndsAt(t *testing.T) {
	t.Parallel()

	loop := map[int64]runWay{1: {nodes: []int64{1, 2, 3}, segments: []float64{0.8, 0.3}, exits: []int64{1, 3}}}

	for _, tc := range []struct {
		end  int
		want int64
	}{{0, 1}, {2, 3}} {
		got, err := measure(edges(1), []runPoint{start, at(tc.end)}, loop)
		if err != nil {
			t.Fatalf("measure: %v", err)
		}

		if got.Exit != tc.want {
			t.Errorf("the run ending at vertex %d gave exit node %d, want %d", tc.end, got.Exit, tc.want)
		}
	}
}

func TestARunPastTheNearestExitMeasuresMore(t *testing.T) {
	t.Parallel()

	n := network()
	n[0] = runWay{nodes: []int64{5, 1}, segments: []float64{0.2}, exits: []int64{5}}

	got, err := measure(edges(1, 2), []runPoint{start, at(2), at(0), at(1)}, n)
	if err != nil {
		t.Fatalf("measure: %v", err)
	}

	back1, w0 := 0.1, 0.2
	if !(got.Marked > got.Least) || got.Least != back1+w0 || !slices.Equal(got.LeastWays, []int64{1, 0}) {
		t.Errorf("measured %v, want the far exit longer than the least of 0.3 m by w1 and w0", got)
	}

	// Backward from the first point, the near way out measures the least.
	back, err := measure(edges(1, 0), []runPoint{start, at(0), at(1), at(0)}, n)
	if err != nil || back.Marked != back.Least {
		t.Errorf("the run by the near exit measured %v, %v; want it equal to the least", back, err)
	}
}

func TestARunThatCannotBePlacedIsNotMeasured(t *testing.T) {
	t.Parallel()

	closed := network()
	closed[1] = runWay{nodes: []int64{1, 2, 3, 1}, segments: []float64{0.8, 0.3, 0.9}}

	for _, tc := range []struct {
		name    string
		run     []planner.Edge
		points  []runPoint
		network map[int64]runWay
	}{
		{"turning back along a way", edges(1, 1, 2), []runPoint{start, at(2), at(2), at(1), at(1), at(1)}, network()},
		{"starting where the edge before did not end", edges(1, 2), []runPoint{start, at(2), at(1), at(0)}, network()},
		{"ending at no exit", edges(1), []runPoint{start, at(2)}, network()},
		{"along a closed way", edges(1, 2), []runPoint{start, at(2), at(0), at(1)}, closed},
		{"along a way outside the network", edges(1, 9), []runPoint{start, at(2), at(0), at(1)}, network()},
		{"with no exit reachable", edges(1), []runPoint{start, at(2)}, map[int64]runWay{1: network()[1]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := measure(tc.run, tc.points, tc.network)
			if !errors.Is(err, planner.ErrNoLeastRun) {
				t.Fatalf("measure gave %v, %v; want ErrNoLeastRun", got, err)
			}
		})
	}
}

func TestANetworkThatIsNotOneIsUnchecked(t *testing.T) {
	t.Parallel()

	bad := network()
	bad[2] = runWay{nodes: []int64{3, 4}, segments: []float64{-1}, exits: []int64{4}}

	if _, err := measure(edges(1, 2), []runPoint{start, at(2), at(0), at(1)}, bad); !errors.Is(err, ErrUnchecked) {
		t.Errorf("a negative segment gave %v, want ErrUnchecked", err)
	}

	if _, err := measure(edges(1, 2), []runPoint{start, at(2)}, network()); !errors.Is(err, ErrUnchecked) {
		t.Errorf("too few points gave %v, want ErrUnchecked", err)
	}
}
