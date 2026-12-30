package accessstore

import (
	"cmp"
	"context"
	"iter"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// ParkingOutline identifies geometry only. It carries no access evidence.
type ParkingOutline struct {
	OSMType string
	OSMID   int64
}

// ParkingAtom occupies directed ranks [Lo,Lo+1] on a segment ending at
// rank Last. Fractions and gate flags remain in original source coordinates.
type ParkingAtom struct {
	planner.SourceSpan
	Lo, Last int
	within   []ParkingOutline
}

// Within lists outlines containing the open interval, among all queried stops.
func (a ParkingAtom) Within() iter.Seq[ParkingOutline] { return slices.Values(a.within) }

// ParkingPartition retains every occurrence without exposing mutable storage.
type ParkingPartition struct {
	load     planner.AccessLoad
	drives   [][]planner.SourceSpan
	branches []planner.SourceSpan
	segments map[parkingIndex]*parkingSegment
	stops    [][]ParkingOutline
}

func (p ParkingPartition) Load() planner.AccessLoad { return p.load }

// Drive zero is the comparison. Subsequent drives are the proposed legs in order.
// Expand only on demand. A cancelled walk yields the error once, never a
// successful truncated traversal.
func (p ParkingPartition) Drive(ctx context.Context, i int) iter.Seq2[ParkingAtom, error] {
	return p.atoms(ctx, p.drives[i])
}

// Branch expands one independently supplied occurrence in its input direction.
func (p ParkingPartition) Branch(ctx context.Context, i int) iter.Seq2[ParkingAtom, error] {
	return p.atoms(ctx, p.branches[i:i+1])
}

func (p ParkingPartition) atoms(ctx context.Context, spans []planner.SourceSpan) iter.Seq2[ParkingAtom, error] {
	return func(yield func(ParkingAtom, error) bool) {
		for _, s := range spans {
			segment := p.segments[parkingIndex{s.WayID, s.Segment}]
			c := segment.cuts
			start, _ := slices.BinarySearch(c, s.From)
			end, _ := slices.BinarySearch(c, s.To)
			step := 1
			if start > end {
				step = -1
			}
			for j := start; j != end; j += step {
				if err := ctx.Err(); err != nil {
					yield(ParkingAtom{}, err)
					return
				}
				a := ParkingAtom{SourceSpan: s, Lo: j, Last: len(c) - 1}
				if step < 0 {
					a.Lo = a.Last - j
				}
				a.From, a.To = c[j], c[j+step]
				for _, feature := range segment.features {
					if err := ctx.Err(); err != nil {
						yield(ParkingAtom{}, err)
						return
					}
					// Parts are in source order. Never span a gap between components.
					k, _ := slices.BinarySearchFunc(feature.parts, max(a.From, a.To), func(p ParkingPart, x float64) int { return cmp.Compare(p.To, x) })
					if k < len(feature.parts) && feature.parts[k].From <= min(a.From, a.To) {
						a.within = append(a.within, feature.id)
					}
				}
				if !yield(a, nil) {
					return
				}
			}
		}
	}
}

type parkingSegment struct {
	cuts     []float64
	features []parkingCoverage
}

type parkingCoverage struct {
	id    ParkingOutline
	parts []ParkingPart
}

// Query the union of supplied ranges once per stop. Repeated passes share
// geometry, but disjoint ranges must not probe an unsupplied boundary.
func parkingRanges(spans []planner.SourceSpan) []planner.SourceSpan {
	for i, s := range spans {
		if s.From > s.To {
			spans[i].From, spans[i].To = s.To, s.From
		}
	}
	slices.SortFunc(spans, func(a, b planner.SourceSpan) int {
		return cmp.Or(cmp.Compare(a.WayID, b.WayID), cmp.Compare(a.Segment, b.Segment), cmp.Compare(a.From, b.From))
	})
	out := spans[:0]
	for _, s := range spans {
		if n := len(out); n > 0 {
			prev := &out[n-1]
			if prev.WayID == s.WayID && prev.Segment == s.Segment && prev.To >= s.From {
				prev.To = max(prev.To, s.To)
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// AtStop returns containing outlines at the seam between drives i+1 and i+2.
func (p ParkingPartition) AtStop(i int) iter.Seq[ParkingOutline] { return slices.Values(p.stops[i]) }

type parkingIndex struct {
	way   int64
	index int
}

// Interior cuts permit only exact continuation. A node join records incidence
// alone. Nothing here proves that a turn at that node is drivable.
func parkingJoin(a, b planner.SourceSpan) bool {
	return sameParkingPosition(a, a.To, b, b.From) &&
		(a.To == 0 || a.To == 1 || (a.From < a.To) == (b.From < b.To))
}

// Different arms can share a node. Inside a segment, position is exact
// in source order regardless of the direction of travel.
func sameParkingPosition(a planner.SourceSpan, x float64, b planner.SourceSpan, y float64) bool {
	if x == 0 || x == 1 {
		node := a.A
		if x == 1 {
			node = a.B
		}
		return y == 0 && b.A == node || y == 1 && b.B == node
	}
	return a.WayID == b.WayID && a.Segment == b.Segment && a.A == b.A && a.B == b.B && x == y
}

func partitionParking(ctx context.Context, traces [][]planner.SourceSpan, lookup func(int, []planner.SourceSpan) ([]ParkingFootprint, error)) (ParkingPartition, error) {
	return partitionParkingBranches(ctx, traces, nil, warnedSource{}, lookup)
}

func partitionParkingBranches(ctx context.Context, traces [][]planner.SourceSpan, branches []planner.SourceSpan, source warnedSource, lookup func(int, []planner.SourceSpan) ([]ParkingFootprint, error)) (ParkingPartition, error) {
	var zero ParkingPartition
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if len(traces) < 3 {
		return zero, ErrUnchecked
	}
	roads, err := parkingBranchRoads(source.graph, source.gates, branches)
	if err != nil {
		return zero, err
	}
	nodes := make(map[parkingIndex]int64)
	gates := make(map[int64]bool)
	record := func(k parkingIndex, id int64, gate bool) bool {
		if old, ok := nodes[k]; ok && old != id {
			return false
		}
		if old, ok := gates[id]; ok && old != gate {
			return false
		}
		nodes[k], gates[id] = id, gate
		return true
	}
	segments := make(map[parkingIndex]*parkingSegment)
	var prev planner.SourceSpan
	all := traces
	if len(branches) > 0 {
		all = slices.Concat(traces, [][]planner.SourceSpan{branches})
	}
	for i, trace := range all {
		if len(trace) == 0 {
			return zero, ErrUnchecked
		}
		for j, s := range trace {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
			k := parkingIndex{s.WayID, s.Segment}
			if !validParkingSpan(s) || !record(k, s.A, s.GateA) || !record(parkingIndex{s.WayID, s.Segment + 1}, s.B, s.GateB) {
				return zero, ErrUnchecked
			}
			if i < len(traces) {
				if (j > 0 || i > 1) && !parkingJoin(prev, s) {
					return zero, ErrUnchecked
				}
				prev = s
			}
			if segments[k] == nil {
				segments[k] = &parkingSegment{cuts: []float64{0, 1}}
			}
			segments[k].cuts = append(segments[k].cuts, s.From, s.To)
		}
	}

	start, end := traces[0][0], traces[0][len(traces[0])-1]
	first := traces[1][0]
	if !sameParkingPosition(start, start.From, first, first.From) ||
		!sameParkingPosition(end, end.To, prev, prev.To) {
		return zero, ErrUnchecked
	}

	spans := parkingRanges(slices.Concat(all...))
	// Preserve changes inside branch ranges even when no drive visits them.
	// Work on merged ranges so repeated occurrences share the same cuts.
	for _, s := range spans {
		road, ok := roads[s.WayID]
		if !ok {
			continue
		}
		seg := segments[parkingIndex{s.WayID, s.Segment}]
		if s.Segment >= len(road) || road[s.Segment][0].seg != s.Segment+1 {
			return zero, ErrUnchecked
		}
		parts := road[s.Segment]
		k, _ := slices.BinarySearchFunc(parts, s.From, func(p areaPart, x float64) int { return cmp.Compare(p.hi, x) })
		for ; k < len(parts) && parts[k].hi < s.To; k++ {
			seg.cuts = append(seg.cuts, parts[k].hi)
		}
	}
	result := ParkingPartition{branches: slices.Clone(branches), segments: segments, drives: make([][]planner.SourceSpan, len(traces)), stops: make([][]ParkingOutline, len(traces)-2)}
	seen := make(map[ParkingOutline][]ParkingPart)
	for i := range result.stops {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		features, err := lookup(i, spans)
		if err != nil {
			return zero, err
		}
		for _, f := range features {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
			id := ParkingOutline{f.OSMType, f.OSMID}
			if id.OSMID <= 0 || (id.OSMType != "w" && id.OSMType != "r") {
				return zero, ErrUnchecked
			}
			result.stops[i] = append(result.stops[i], id)
			if old, ok := seen[id]; ok {
				if !slices.Equal(old, f.Parts) {
					return zero, ErrUnchecked
				}
				continue
			}
			seen[id] = f.Parts
			for j, p := range f.Parts {
				if err := ctx.Err(); err != nil {
					return zero, err
				}
				if p.Span < 0 || p.Span >= len(spans) {
					return zero, ErrUnchecked
				}
				s := spans[p.Span]
				if !(s.From <= p.From && p.From < p.To && p.To <= s.To) {
					return zero, ErrUnchecked
				}
				if j > 0 {
					prev := f.Parts[j-1]
					if prev.Span > p.Span || prev.Span == p.Span && prev.To > p.From {
						return zero, ErrUnchecked
					}
				}
				seg := segments[parkingIndex{s.WayID, s.Segment}]
				seg.cuts = append(seg.cuts, p.From, p.To)
				n := len(seg.features)
				if n == 0 || seg.features[n-1].id != id {
					seg.features = append(seg.features, parkingCoverage{id: id})
				}
				coverage := &seg.features[len(seg.features)-1]
				coverage.parts = append(coverage.parts, p)
			}
		}
	}
	for _, seg := range segments {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		slices.Sort(seg.cuts)
		seg.cuts = slices.Compact(seg.cuts)
	}
	for i, trace := range traces {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		result.drives[i] = slices.Clone(trace)
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return result, nil
}
