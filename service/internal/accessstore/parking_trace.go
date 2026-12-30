package accessstore

import (
	"context"
	"maps"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// ParkingTrace takes the checked ordinary warned leg and checked proposed
// legs between the same endpoints. The caller retains responsibility for
// their provenance. Only resolved seams are queried, never requested points.
// This proves neither turn legality nor eligibility for a parking exception.
func (s *Store) ParkingTrace(ctx context.Context, load planner.AccessLoad, comparison planner.Leg, proposed []planner.Leg) (ParkingPartition, error) {
	var zero ParkingPartition
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !comparison.Warned || len(proposed) < 2 {
		return zero, ErrUnchecked
	}
	legs := slices.Concat([]planner.Leg{comparison}, proposed)
	drives := make([][]planner.Edge, len(legs))
	for i, leg := range legs {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if !parkingShape(leg) {
			return zero, ErrUnchecked
		}
		drives[i] = leg.Edges
		if i > 1 && legs[i-1].Shape[len(legs[i-1].Shape)-1] != leg.Shape[0] {
			return zero, ErrUnchecked
		}
	}
	end := legs[len(legs)-1].Shape
	if comparison.Shape[0] != proposed[0].Shape[0] || comparison.Shape[len(comparison.Shape)-1] != end[len(end)-1] {
		return zero, ErrUnchecked
	}
	traces, err := s.WarnedTrace(ctx, load, drives)
	if err != nil {
		return zero, err
	}
	for i, leg := range legs {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if leg.Warned && !parkingGates(leg.Marked, traces[i]) {
			return zero, ErrUnchecked
		}
	}
	p, err := partitionParking(ctx, traces, func(i int, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
		at := proposed[i+1].Shape[0]
		arrival := traces[i+1][len(traces[i+1])-1]
		departure := traces[i+2][0]
		if err := s.checkParkingCut(ctx, load, arrival, arrival.To, at); err != nil {
			return nil, err
		}
		if err := s.checkParkingCut(ctx, load, departure, departure.From, at); err != nil {
			return nil, err
		}
		return s.ParkingFootprints(ctx, load, at, spans)
	})
	if err != nil {
		return zero, err
	}
	p.load = load
	return p, nil
}

func parkingShape(leg planner.Leg) bool {
	offset := 0
	for _, e := range leg.Edges {
		if len(e.Shape) < 2 || len(e.Shape) > len(leg.Shape)-offset || !slices.Equal(e.Shape, leg.Shape[offset:offset+len(e.Shape)]) {
			return false
		}
		offset += len(e.Shape) - 1
	}
	return offset > 0 && offset+1 == len(leg.Shape)
}

// As in planner.matchesWarnedGates, markings identify a set. Passage
// multiplicity remains in the ordered atoms, including repeat visits.
func parkingGates(marked []planner.Marked, trace []planner.SourceSpan) bool {
	checked, reached := map[int64]bool{}, map[int64]bool{}
	for _, m := range marked {
		if m.Kind == "barrier" {
			checked[m.OSMID] = true
		}
	}
	for _, s := range trace {
		if s.GateA && (s.From == 0 || s.To == 0) {
			reached[s.A] = true
		}
		if s.GateB && (s.From == 1 || s.To == 1) {
			reached[s.B] = true
		}
	}
	return maps.Equal(checked, reached)
}

// WarnedTrace allows an interior projection inside the engine rounding box.
// A stop could be across an outline from that projection. Require the exact
// loaded position on both sides before asking which outlines contain it.
func (s *Store) checkParkingCut(ctx context.Context, load planner.AccessLoad, span planner.SourceSpan, f float64, at planner.Point) error {
	var a, b planner.Point
	err := s.pool.QueryRow(ctx, `SELECT ax,ay,bx,by FROM public.area_run_part
 WHERE load_id=$1 AND way_id=$2 AND seg=$3 AND part=1 AND a=$4 AND b=$5
 AND load_id IN (`+areaPublication+` AND l.id=$1 AND l.extract_sha256=$6)`,
		load.ID, span.WayID, span.Segment+1, span.A, span.B, load.SHA256).Scan(&a.Longitude, &a.Latitude, &b.Longitude, &b.Latitude)
	if err != nil {
		return err
	}
	if parkingPosition(a, b, f) != at {
		return ErrUnchecked
	}
	return nil
}

func parkingPosition(a, b planner.Point, f float64) planner.Point {
	if f == 1 {
		return b
	}
	return planner.Point{Longitude: a.Longitude + f*(b.Longitude-a.Longitude), Latitude: a.Latitude + f*(b.Latitude-a.Latitude)}
}
