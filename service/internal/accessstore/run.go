package accessstore

import (
	"container/heap"
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// The run at a location the user entered (#248, `FR-126`, `Architecture.md §
// What the tables hold`): the least marked length that joins the location to
// an unmarked way, and the marked length the leg's run travels, measured the
// same way.
//
// THE LENGTHS ARE POSTGIS'S, THE SUMS ARE HERE, AND BOTH SUMS ARE ONE. The
// migration's `access_run_network` gives every marked way the run could travel
// with the length of each of its segments, as `ST_Length` on `geography`, and
// `access_run_points` says where the run's points lie on its ways
// (`migrations/0004_access_run.sql`). The least run is the shortest path over
// those segments from the run's first point to an exit node; the leg's run is
// the same segments, in the order the leg travels them, summed in that order.
// A leg along a least run therefore adds the same numbers in the same order as
// the shortest path did, and measures exactly the least, so no tolerance
// stands between the two: a run is admitted where its length is no more than
// the least, and a run longer by any amount is not.
//
// IT REFUSES WHAT IT CANNOT PLACE, with planner.ErrNoLeastRun. The leg's run is
// placed on the tables' geometry by its edges' ends, which the engine puts at
// the nodes of its graph — OpenStreetMap nodes — and each is held to the one
// beside it: an edge starts at the node the edge before it ended at, on its own
// way's nodes, and the run's last node is an exit of its way. A run whose
// ends disagree, that turns back along a way, or that runs along a way passing
// one node twice (a closed way, whose direction its nodes cannot tell) is not
// placed, and so not admitted.

// access_run_points breaks ties by position in the way. At the first
// point check every source segment and vertex against the trace rounding
// bound on both axes. Along a segment, interpolating its rounded ends
// preserves the per-axis bound, including the final trim encoding.
// A segment can enter this box even when neither endpoint does.
// For every trace point keep all matching source vertices. Nearest alone
// cannot tell two graph nodes that decode to the same point apart.
const (
	runNetworkQuery = `
SELECT network_way, network_nodes, segment_metres, exit_nodes
  FROM public.access_run_network($1::bigint)`

	runPointsQuery = `
WITH snap AS MATERIALIZED (
    SELECT * FROM public.access_run_points(
        ($1::bigint[])[1:1], ($2::double precision[])[1:1], ($3::double precision[])[1:1])
), trace AS (
    SELECT q.i::integer AS i, w.geom::geometry AS line,
           ST_SetSRID(ST_MakePoint(q.lon, q.lat), 4326) AS pt
      FROM unnest($1::bigint[], $2::double precision[], $3::double precision[])
           WITH ORDINALITY AS q(way, lon, lat, i)
      JOIN public.access_way w ON w.way_id = q.way
)
SELECT t.i, p.vertex, p.segment, p.metres_back, p.metres_ahead,
       t.i = 1 AND ST_Equals(ST_PointN(t.line, p.vertex), t.pt),
       CASE WHEN t.i = 1 THEN ARRAY(
            SELECT d.path[1] FROM ST_DumpSegments(t.line) d WHERE ST_Intersects(d.geom, b.bounds)) END,
       ARRAY(SELECT d.path[1] FROM ST_DumpPoints(t.line) d WHERE ST_Intersects(d.geom, b.bounds))
  FROM trace t CROSS JOIN snap p
 CROSS JOIN LATERAL (SELECT ST_Expand(t.pt, $4::double precision) AS bounds) b`
)

// runWay is one marked way of the network a run may travel.
type runWay struct {
	nodes    []int64
	segments []float64 // segments[i] joins nodes[i] to nodes[i+1], in metres
	exits    []int64
}

// vertices lists the one-based source matches for a trace point.
// Only the first point uses the nearest vertex and segment (zero-based),
// lengths and segment candidates. Later endpoints are resolved in order.
type runPoint struct {
	vertex      int
	segment     int
	back, ahead float64
	exactVertex bool
	segments    []int32
	vertices    []int32
	repeats     int // additional consecutive copies of this point on this edge
}

// Run measures a leg's run at a location the user entered.
func (s *Store) Run(ctx context.Context, run []planner.Edge) (planner.RunMeasure, error) {
	if len(run) == 0 {
		return planner.RunMeasure{}, fmt.Errorf("%w: a run of no edges", planner.ErrNoLeastRun)
	}

	ways := make([]int64, 0, 2*len(run))
	lons := make([]float64, 0, 2*len(run))
	lats := make([]float64, 0, 2*len(run))
	ends := make([]int, len(run))
	var repeats []int

	for i, e := range run {
		if len(e.Shape) < 2 {
			return planner.RunMeasure{}, fmt.Errorf("%w: edge %d of the run has %d points", planner.ErrNoLeastRun, i, len(e.Shape))
		}

		for j, p := range e.Shape {
			if j > 0 && p == e.Shape[j-1] {
				repeats[len(repeats)-1]++
				continue
			}
			repeats = append(repeats, 0)
			ways = append(ways, e.WayID)
			lons = append(lons, p.Longitude)
			lats = append(lats, p.Latitude)
		}
		ends[i] = len(ways)
	}

	trace, err := s.runPoints(ctx, ways, lons, lats)
	if err != nil {
		return planner.RunMeasure{}, err
	}
	for i := range trace {
		trace[i].repeats = repeats[i]
	}
	network, err := s.runNetwork(ctx, run[0].WayID)
	if err != nil {
		return planner.RunMeasure{}, err
	}
	return measureTrace(run, trace, ends, network)
}

// measureTrace anchors each edge after the first at the preceding
// edge's proven node. A later exit may round onto an earlier one on
// the same way. Only the ordered vertices can distinguish them.
func measureTrace(run []planner.Edge, trace []runPoint, ends []int, network map[int64]runWay) (planner.RunMeasure, error) {
	points := make([]runPoint, 0, 2*len(run))
	var node int64
	begin := 0
	for i, e := range run {
		edge := trace[begin:ends[i]]
		begin = ends[i]
		nodes := network[e.WayID].nodes
		start := edge[0]
		if i > 0 {
			start.vertex = slices.Index(nodes, node)
			if start.vertex < 0 || !start.hasVertex(start.vertex) || start.hasAdjacentVertex(start.vertex) {
				return planner.RunMeasure{}, fmt.Errorf("%w: edge %d misses the preceding node", planner.ErrNoLeastRun, i)
			}
			start.exactVertex = true
		}
		end, ok := start.traceEnd(edge[1:])
		if !ok || end < 0 || end >= len(nodes) {
			return planner.RunMeasure{}, fmt.Errorf("%w: edge %d has no unique ordered traversal", planner.ErrNoLeastRun, i)
		}
		points = append(points, start, runPoint{vertex: end})
		node = nodes[end]
	}
	return measure(run, points, network)
}

func (p runPoint) hasVertex(v int) bool {
	return slices.Contains(p.vertices, int32(v+1))
}

// A repeated trace point can mean a stationary end snap. If the
// adjacent source vertex could decode there too, the trace cannot
// distinguish staying put from crossing that segment.
func (p runPoint) hasAdjacentVertex(v int) bool {
	return p.hasVertex(v-1) || p.hasVertex(v+1)
}

// A position is reachable after the entire prefix. Its value is true
// if any way of reaching it still leaves a step unresolved. All paths
// at the same vertex in the same direction have the same possible suffixes.
type tracePositions map[int]bool

// Each distinct point advances one vertex, except for the initial snap.
// Each additional copy can stay put or advance one more matching vertex.
// Expand from all positions together, visiting each candidate at most once
// per direction and point, independent of the number of duplicate choices.
func (p runPoint) follow(from tracePositions, dir int, initial bool) tracePositions {
	if initial && p.repeats == 0 {
		return from
	}
	matches := make(map[int]bool, len(p.vertices))
	for _, index := range p.vertices {
		matches[int(index)-1] = true
	}

	next := from
	if !initial {
		next = make(tracePositions)
		for v, unresolved := range from {
			to := v + dir
			if matches[to] {
				next[to] = unresolved || matches[to-1] || matches[to+1]
			}
		}
	}
	if p.repeats == 0 {
		return next
	}

	// Staying retains the existing proof. Advancing on a duplicate is
	// plausible but cannot prove a placement, including at a trimmed snap.
	front := make([]int, 0, len(next))
	for v := range next {
		front = append(front, v)
	}
	for i := 0; i < p.repeats && len(front) > 0; i++ {
		n := len(front)
		for _, v := range front[:n] {
			to := v + dir
			if _, seen := next[to]; !seen && matches[to] {
				next[to] = true
				front = append(front, to)
			}
		}
		front = front[n:]
	}
	return next
}

func (p runPoint) traceEnd(tail []runPoint) (int, bool) {
	if len(tail) == 0 {
		return p.vertex, p.exactVertex && !p.hasAdjacentVertex(p.vertex)
	}
	end := -1
	for _, dir := range []int{-1, 1} {
		v := p.vertex
		if !p.exactVertex {
			// From a trim the first advance reaches a segment endpoint.
			v = p.segment
			if dir < 0 {
				v++
			}
		}
		positions := p.follow(tracePositions{v: false}, dir, true)
		for _, step := range tail {
			positions = step.follow(positions, dir, false)
			if len(positions) == 0 {
				break
			}
		}
		for v, unresolved := range positions {
			if unresolved || end >= 0 {
				return 0, false
			}
			end = v
		}
	}
	return end, end >= 0
}

func (s *Store) runPoints(ctx context.Context, ways []int64, lons, lats []float64) ([]runPoint, error) {
	rows, err := s.pool.Query(ctx, runPointsQuery, ways, lons, lats, config.NodeDisplacementDegrees)
	if err != nil {
		return nil, fmt.Errorf("placing the run on the access-marking tables: %w", err)
	}
	defer rows.Close()

	points := make([]runPoint, len(ways))
	seen := make([]bool, len(ways))

	for rows.Next() {
		var index, vertex, segment int32
		var point runPoint
		if err := rows.Scan(&index, &vertex, &segment, &point.back, &point.ahead, &point.exactVertex, &point.segments, &point.vertices); err != nil {
			return nil, fmt.Errorf("reading where the run lies: %w", err)
		}

		if index < 1 || int(index) > len(ways) || seen[index-1] || vertex < 1 || segment < 1 {
			return nil, fmt.Errorf("%w: the tables placed point %d at vertex %d, segment %d", ErrUnchecked, index, vertex, segment)
		}

		seen[index-1] = true
		point.vertex, point.segment = int(vertex)-1, int(segment)-1
		points[index-1] = point
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("placing the run on the access-marking tables: %w", err)
	}

	if i := slices.Index(seen, false); i >= 0 {
		return nil, fmt.Errorf("%w: point %d of the run lies on way %d, which the tables do not hold", planner.ErrNoLeastRun, i, ways[i])
	}

	return points, nil
}

func (s *Store) runNetwork(ctx context.Context, start int64) (map[int64]runWay, error) {
	rows, err := s.pool.Query(ctx, runNetworkQuery, start)
	if err != nil {
		return nil, fmt.Errorf("reading the marked network at the location: %w", err)
	}
	defer rows.Close()

	network := map[int64]runWay{}

	for rows.Next() {
		var (
			id int64
			w  runWay
		)

		if err := rows.Scan(&id, &w.nodes, &w.segments, &w.exits); err != nil {
			return nil, fmt.Errorf("reading a way of the marked network: %w", err)
		}

		network[id] = w
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the marked network at the location: %w", err)
	}

	if _, ok := network[start]; !ok {
		return nil, fmt.Errorf("%w: the location's way %d is not a marked way the tables hold", planner.ErrNoLeastRun, start)
	}

	return network, nil
}

// source is the run's first point in the shortest-path search. OpenStreetMap
// node ids are positive, so no node is it.
const source int64 = -1

type arc struct {
	to  int64
	way int64
	m   float64
}

// measure takes the least run over the network from the run's first point,
// and the run's own length over the same segments. points holds two per edge
// of the run, its first point and its last.
func measure(run []planner.Edge, points []runPoint, network map[int64]runWay) (planner.RunMeasure, error) {
	if len(points) != 2*len(run) {
		return planner.RunMeasure{}, fmt.Errorf("%w: %d points placed for a run of %d edges", ErrUnchecked, len(points), len(run))
	}

	arcs := map[int64][]arc{}
	exits := map[int64]bool{}

	// In the ways' order, so the search breaks a tie the same way every time.
	ids := make([]int64, 0, len(network))
	for id := range network {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	for _, id := range ids {
		w := network[id]
		if len(w.nodes) < 2 || len(w.segments) != len(w.nodes)-1 {
			return planner.RunMeasure{}, fmt.Errorf("%w: way %d holds %d nodes and %d segments", ErrUnchecked, id, len(w.nodes), len(w.segments))
		}

		for i, m := range w.segments {
			if math.IsNaN(m) || math.IsInf(m, 0) || m < 0 {
				return planner.RunMeasure{}, fmt.Errorf("%w: segment %d of way %d measures %v m", ErrUnchecked, i, id, m)
			}

			a, b := w.nodes[i], w.nodes[i+1]
			arcs[a] = append(arcs[a], arc{to: b, way: id, m: m})
			arcs[b] = append(arcs[b], arc{to: a, way: id, m: m})
		}

		for _, n := range w.exits {
			exits[n] = true
		}
	}

	start := network[run[0].WayID]
	first := points[0]

	if first.segment < 0 || first.segment >= len(start.segments) {
		return planner.RunMeasure{}, fmt.Errorf("%w: the run starts on segment %d of a way of %d", ErrUnchecked, first.segment, len(start.segments))
	}

	for _, m := range []float64{first.back, first.ahead} {
		if math.IsNaN(m) || math.IsInf(m, 0) || m < 0 {
			return planner.RunMeasure{}, fmt.Errorf("%w: the run's first point measures %v m from a vertex", ErrUnchecked, m)
		}
	}

	entry, segment := first.placement(start.nodes)
	if entry == 0 && segment == 0 {
		return planner.RunMeasure{}, fmt.Errorf("%w: no unique placement at the start of way %d", planner.ErrNoLeastRun, run[0].WayID)
	}

	arcs[source] = []arc{
		{to: start.nodes[first.segment], way: run[0].WayID, m: first.back},
		{to: start.nodes[first.segment+1], way: run[0].WayID, m: first.ahead},
	}

	least, leastWays, ok := shortestToExit(arcs, exits)
	if !ok {
		return planner.RunMeasure{}, fmt.Errorf("%w: no unmarked way is reachable over marked ways from way %d", planner.ErrNoLeastRun, run[0].WayID)
	}

	marked, exit, err := travelled(run, points, network, exits)
	if err != nil {
		return planner.RunMeasure{}, err
	}

	return planner.RunMeasure{Marked: marked, Least: least, LeastWays: leastWays, Entry: entry, EntrySegment: segment, Exit: exit}, nil
}

// placement distinguishes a unique interior from an unverified snap.
// At a junction both adjacent segments may match, but no other segment
// or vertex can be a candidate. The selected segment must agree too.
func (p runPoint) placement(nodes []int64) (int64, int) {
	if len(p.vertices) > 1 || !slices.Contains(p.segments, int32(p.segment+1)) {
		return 0, 0
	}
	if !p.exactVertex {
		if len(p.segments) == 1 && p.back > 0 && p.ahead > 0 {
			return 0, p.segment + 1
		}
		return 0, 0
	}
	if len(p.vertices) != 1 || int(p.vertices[0]) != p.vertex+1 {
		return 0, 0
	}
	for _, s := range p.segments {
		if int(s) != p.vertex && int(s) != p.vertex+1 {
			return 0, 0
		}
	}
	switch {
	case p.vertex == p.segment && p.back == 0 && p.ahead > 0:
		return nodes[p.segment], 0
	case p.vertex == p.segment+1 && p.ahead == 0 && p.back > 0:
		return nodes[p.segment+1], 0
	}
	return 0, 0
}

// travelled is the run's own marked length: the segments it travels, in its
// order, summed in that order from the length its first point lies from the
// vertex it travels to; and the exit node it ends at.
func travelled(run []planner.Edge, points []runPoint, network map[int64]runWay, exits map[int64]bool) (float64, int64, error) {
	var (
		metres  float64
		node    int64 // the node the edge before ended at
		prevWay int64
		prevDir int
	)

	for i, e := range run {
		w, ok := network[e.WayID]
		if !ok {
			return 0, 0, fmt.Errorf("%w: edge %d of the run is along way %d, which the marked network at the location does not hold", planner.ErrNoLeastRun, i, e.WayID)
		}

		if repeats(w.nodes) {
			return 0, 0, fmt.Errorf("%w: edge %d of the run is along way %d, which passes a node twice", planner.ErrNoLeastRun, i, e.WayID)
		}

		end := points[2*i+1].vertex
		if end < 0 || end >= len(w.nodes) {
			return 0, 0, fmt.Errorf("%w: edge %d ends at vertex %d of %d", ErrUnchecked, i, end, len(w.nodes))
		}

		var from, dir int

		if i == 0 {
			// From the first point, along its segment to the vertex the edge
			// travels towards: the shortest path's first step, by the same
			// number.
			seg := points[0].segment

			switch {
			case end > seg:
				metres, from, dir = points[0].ahead, seg+1, 1
			default:
				metres, from, dir = points[0].back, seg, -1
			}
		} else {
			from = points[2*i].vertex
			if from < 0 || from >= len(w.nodes) || w.nodes[from] != node {
				return 0, 0, fmt.Errorf("%w: edge %d does not start at the node edge %d ended at", planner.ErrNoLeastRun, i, i-1)
			}

			switch {
			case end > from:
				dir = 1
			case end < from:
				dir = -1
			}
		}

		if e.WayID == prevWay && dir != 0 && prevDir != 0 && dir != prevDir {
			return 0, 0, fmt.Errorf("%w: the run turns back along way %d at edge %d", planner.ErrNoLeastRun, e.WayID, i)
		}

		for v := from; v != end; v += dir {
			if dir > 0 {
				metres += w.segments[v]
			} else {
				metres += w.segments[v-1]
			}
		}

		if e.WayID != prevWay {
			prevDir = 0
		}

		if dir != 0 {
			prevDir = dir
		}

		node, prevWay = w.nodes[end], e.WayID
	}

	if !exits[node] || !slices.Contains(network[prevWay].exits, node) {
		return 0, 0, fmt.Errorf("%w: the run ends at node %d, which is no exit of way %d to an unmarked way", planner.ErrNoLeastRun, node, prevWay)
	}

	return metres, node, nil
}

func repeats(nodes []int64) bool {
	seen := make(map[int64]bool, len(nodes))
	for _, n := range nodes {
		if seen[n] {
			return true
		}

		seen[n] = true
	}

	return false
}

// shortestToExit is Dijkstra's search from source over arcs, stopping at the
// first exit settled, which is the nearest. It returns that exit's distance
// and the ways of the path to it.
func shortestToExit(arcs map[int64][]arc, exits map[int64]bool) (float64, []int64, bool) {
	type step struct {
		from int64
		way  int64
	}

	dist := map[int64]float64{source: 0}
	prev := map[int64]step{}
	done := map[int64]bool{}
	q := &frontier{{node: source, m: 0}}

	for q.Len() > 0 {
		cur := heap.Pop(q).(reached)
		if done[cur.node] {
			continue
		}

		done[cur.node] = true

		if exits[cur.node] {
			var ways []int64

			for n := cur.node; n != source; n = prev[n].from {
				if w := prev[n].way; !slices.Contains(ways, w) {
					ways = append(ways, w)
				}
			}

			slices.Reverse(ways)

			return cur.m, ways, true
		}

		for _, a := range arcs[cur.node] {
			m := dist[cur.node] + a.m
			if d, seen := dist[a.to]; !seen || m < d {
				dist[a.to] = m
				prev[a.to] = step{from: cur.node, way: a.way}
				heap.Push(q, reached{node: a.to, m: m})
			}
		}
	}

	return 0, nil, false
}

type reached struct {
	node int64
	m    float64
}

// frontier is the search's queue, nearest first; nodes tie on their id, so
// the search is the same on every run.
type frontier []reached

func (f frontier) Len() int { return len(f) }
func (f frontier) Less(i, j int) bool {
	if f[i].m != f[j].m {
		return f[i].m < f[j].m
	}

	return f[i].node < f[j].node
}
func (f frontier) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *frontier) Push(x any)   { *f = append(*f, x.(reached)) }
func (f *frontier) Pop() any {
	old := *f
	x := old[len(old)-1]
	*f = old[:len(old)-1]

	return x
}
