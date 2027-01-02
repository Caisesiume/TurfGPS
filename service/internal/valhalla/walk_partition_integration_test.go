//go:build valhalla

package valhalla

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Count partitions of this short route into literal directed edge walks.
// Each interval is checked even when an earlier split succeeded. Conflicting
// attributions of identical geometry veto the entire result.
func walkPartitions(t *testing.T, route []planner.Point, ids []int64, probe func(int, int) ([]byte, error)) int {
	t.Helper()
	counts := make([]int, len(route))
	counts[0] = 1
	conflict := false
	for i := range len(route) - 1 {
		for j := i + 1; j < len(route); j++ {
			raw, err := probe(i, j)
			if err != nil {
				var refusal *engineFailure
				if !errors.As(err, &refusal) || refusal.code != 443 {
					t.Fatal(err)
				}
				t.Logf("%d..%d edge_walk refused", i, j)
				continue
			}
			part := route[i : j+1]
			edges, err := indexedEdges(raw, part, slices.Equal[[]planner.Point])
			if err != nil {
				var mismatch *traceMismatch
				if !errors.As(err, &mismatch) {
					t.Fatal(err)
				}
				t.Logf("%d..%d %v", i, j, mismatch.describe(part, err))
				continue
			}
			if slices.ContainsFunc(edges, stationaryEdge) {
				t.Logf("%d..%d stationary edge", i, j)
				continue
			}
			ways := movingWays(edges)
			if !slices.Equal(ways, ids[i:j]) {
				t.Logf("%d..%d conflicting ways %v", i, j, ways)
				conflict = true
				continue
			}
			t.Logf("%d..%d exact %v", i, j, ways)
			counts[j] += counts[i]
		}
	}
	if conflict {
		return 0
	}
	return counts[len(route)-1]
}

func TestWalkPartitionControls(t *testing.T) {
	points := []planner.Point{traceA, traceB, traceC}
	for _, tc := range []struct {
		name   string
		middle planner.Point
		extra  []traceEdge
		way    int64
		want   int
	}{
		{"split only", traceD, nil, 7, 1},
		{"whole and split", traceB, nil, 7, 2},
		{"ambiguous", traceB, nil, 8, 0},
		{"stationary split", traceD, []traceEdge{{WayID: 7}}, 7, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := walkPartitions(t, points, []int64{7, 7}, func(i, j int) ([]byte, error) {
				p := slices.Clone(points[i : j+1])
				way := int64(7)
				if len(p) == 3 {
					p[1] = tc.middle
					way = tc.way
				}
				edges := append(slices.Clone(tc.extra), traceEdge{WayID: way, EndShapeIndex: j - i})
				return []byte(traceAnswer(encodeShape(p), edges...)), nil
			})
			if got != tc.want {
				t.Fatalf("got %d partitions, want %d", got, tc.want)
			}
		})
	}
}

// Polyline6 encoded from the observed /route vertices in Actions job
// 164815462139. Keep the route fixed across every experiment.
const junctionRoute = "i}r`mBozkxU_@uEgJhCJvBqF`BVhF"

var displacedJunction = planner.Point{Latitude: 57.698276, Longitude: 11.950521}

var junctionRequest = planner.Point{Latitude: 57.6982765, Longitude: 11.9505199}
var historicalTarget = planner.Point{Latitude: 57.698572, Longitude: 11.950312}

func checkJunctionGaps(t *testing.T, out []planner.Point) {
	t.Helper()
	// Even a perfect trace of the route cannot cover either approach.
	if out[0] == junctionRequest || out[5] == historicalTarget {
		t.Fatal("fixture no longer has both approach gaps")
	}
	t.Logf("unproven approaches (local projection): junction %.4f m, historical target %.4f m",
		metresFrom(junctionRequest, out[:1]), metresFrom(historicalTarget, out[5:]))
}

// Bound what splitting alone can do. Give the probe perfect interior
// answers and vary only the junction. This models a persistent displacement,
// it does not predict which subpaths the real engine will reproduce.
func TestWalkPartitionEndpointControl(t *testing.T) {
	route, err := decodeShape(junctionRoute)
	if err != nil {
		t.Fatal(err)
	}
	checkJunctionGaps(t, route)
	t.Logf("observed endpoint difference %.4f m", metresFrom(displacedJunction, route[:1]))
	const way = 1204688092
	for _, endpoint := range []int{0, 5} {
		for _, move := range []bool{false, true} {
			calls := 0
			n := walkPartitions(t, route, []int64{way, way, way, way, way}, func(i, j int) ([]byte, error) {
				calls++
				p := slices.Clone(route[i : j+1])
				if move && i <= endpoint && endpoint <= j {
					p[endpoint-i] = displacedJunction
				}
				return []byte(traceAnswer(encodeShape(p), traceEdge{WayID: way, EndShapeIndex: j - i})), nil
			})
			want := 16 // four possible cuts
			if move {
				want = 0
			}
			if n != want || calls != 15 {
				t.Fatalf("endpoint %d moved %t: %d partitions in %d calls", endpoint, move, n, calls)
			}
		}
		slices.Reverse(route)
	}
}

// #276. The location pair is a request from service junction 11165165724
// to historical WadlingsAnde zone 176645. Neither location establishes a usable stop.
// Run on the gates.yml 3.9.1 engine and the committed Göteborg extract.
func TestWalkPartitionsAtServiceJunction(t *testing.T) {
	c, err := New(engineUnderTest(t), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	out, oe := bridgeRoute(t, c, junctionRequest, historicalTarget)
	back, be := bridgeRoute(t, c, historicalTarget, junctionRequest)
	reversedBack := slices.Clone(back)
	slices.Reverse(reversedBack)
	if oe != junctionRoute || len(out) != 6 || !slices.Equal(out, reversedBack) {
		t.Fatal("expected six independently reversed vertices")
	}
	for i := 1; i < len(out); i++ {
		if out[i] == out[i-1] {
			t.Fatal("stationary route segment")
		}
	}
	checkJunctionGaps(t, out)
	var forward []int64
	paired := true
	for _, d := range []struct {
		name      string
		points    []planner.Point
		encoded   string
		displaced int
	}{
		{"out", out, oe, 0}, {"back", back, be, 5},
	} {
		t.Log(d.name)
		raw, err := c.post(t.Context(), c.traceURL, traceRequest{
			EncodedPolyline: d.encoded, Costing: costingPedestrian, ShapeMatch: shapeMatchEdgeWalk,
			Filters: traceFilters{Attributes: traceAttributes, Action: "include"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = indexedEdges(raw, d.points, slices.Equal[[]planner.Point])
		var m *traceMismatch
		if !errors.As(err, &m) {
			t.Fatalf("expected encoded displacement, got %v", err)
		}
		want := slices.Clone(d.points)
		want[d.displaced] = displacedJunction
		if !slices.Equal(m.shape, want) || slices.ContainsFunc(m.edges, stationaryEdge) {
			t.Fatal("encoded control changed")
		}
		ids := movingWays(m.edges)
		if len(ids) != 5 || slices.ContainsFunc(ids, func(id int64) bool { return id != 1204688092 }) {
			t.Fatalf("unexpected footway spans %v", ids)
		}
		if forward == nil {
			forward = slices.Clone(ids)
			slices.Reverse(forward)
		} else if !slices.Equal(ids, forward) {
			t.Fatal("inconsistent reverse ways")
		}
		t.Logf("encoded displacement at %d: %.4f m", d.displaced, metresFrom(d.points[d.displaced], want[d.displaced:d.displaced+1]))
		n := walkPartitions(t, d.points, ids, func(i, j int) ([]byte, error) {
			return c.post(t.Context(), c.traceURL, walkTraceRequest(d.points[i:j+1]))
		})
		t.Logf("%s exact partitions %d", d.name, n)
		paired = paired && n > 0
	}
	t.Logf("paired exact core: %t; neither approach established", paired)
}
