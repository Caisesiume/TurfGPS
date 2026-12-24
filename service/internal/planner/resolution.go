package planner

import (
	"context"
	"errors"
	"slices"
)

// DrivingStop is the driving engine's correlation on the admitted way.
// Other ways qualify only when the provider identifies a unique shared
// OSM node at At and lists every participating way, including WayID.
type DrivingStop struct {
	At         Point
	WayID      int64
	NodeID     int64
	JoinedWays []int64
}

func (s *DrivingStop) reaches(at Point, way int64) bool {
	if s == nil || s.At != at || s.WayID <= 0 || way <= 0 {
		return false
	}
	return way == s.WayID || s.NodeID > 0 && slices.Contains(s.JoinedWays, s.WayID) && slices.Contains(s.JoinedWays, way)
}

// DrivingStopResolver must be implemented by the same routing provider
// that drives the leg. Resolve the identified feature under car costing.
// Return nil when no position on that feature is established.
type DrivingStopResolver interface {
	ResolveDrivingStop(context.Context, StoppingPosition) (*DrivingStop, error)
}

type resolveStop func(context.Context, StoppingPosition) (*DrivingStop, error)

func (p *Planner) resolveDrivingStop(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
	if p.resolveStop == nil {
		return nil, errors.New("routing provider cannot resolve driving stops")
	}
	if p.endTolerance == nil {
		return nil, ErrNoEndTolerance
	}
	point, err := p.resolveStop(ctx, pos)
	if err != nil || point == nil {
		return nil, err
	}
	resolved := *point
	at := resolved.At
	if !validPoint(at) || endDistance(pos.At, at) > *p.endTolerance {
		return nil, nil
	}
	resolved.JoinedWays = slices.Clone(resolved.JoinedWays)
	return &resolved, nil
}

// FootwayConnection is an identified walkable section from the resolved
// car position to the first point on the pedestrian route. The provider
// covers this section in the same access, way and terrain evidence.
// No distance is inferred across a gap.
type FootwayConnection struct {
	From, To           Point
	FromWayID, ToWayID int64
	Profile            []WalkSegment
}

func (l *AccessConnection) startsAtCar() bool {
	if l.WalkStart == nil || !validPoint(*l.WalkStart) {
		return false
	}
	return l.joinsCar() && (!l.ProfileUnavailable || l.ToFootway == nil || len(l.ToFootway.Profile) == 0)
}

func (l *AccessConnection) joinsCar() bool {
	if *l.WalkStart == l.From.At {
		return l.ToFootway == nil
	}
	a := l.ToFootway
	return a != nil && a.From == l.From.At && a.To == *l.WalkStart
}

// A route vertex can belong to two edges. Verify both, including the
// opposite leg at an intermediate destination.
func (s *DrivingStop) onRoute(base Journey, leg, vertex int) bool {
	l := base.Legs[leg]
	if vertex == 0 && leg > 0 && !s.arrival(base.Legs[leg-1]) {
		return false
	}
	if vertex == len(l.Shape)-1 && leg+1 < len(base.Legs) && !s.departure(base.Legs[leg+1]) {
		return false
	}
	matched := false
	for _, e := range l.Edges {
		if vertex < 0 {
			break
		}
		if vertex < len(e.Shape) {
			if !s.reaches(e.Shape[vertex], e.WayID) {
				return false
			}
			matched = true
		}
		vertex -= len(e.Shape) - 1
	}
	return matched
}

func (s *DrivingStop) arrival(in Leg) bool {
	return len(in.Shape) > 0 && len(in.Edges) > 0 && s.reaches(in.Shape[len(in.Shape)-1], in.Edges[len(in.Edges)-1].WayID)
}
func (s *DrivingStop) departure(out Leg) bool {
	return len(out.Shape) > 0 && len(out.Edges) > 0 && s.reaches(out.Shape[0], out.Edges[0].WayID)
}

func (l *AccessConnection) linkedTo(car *DrivingStop) bool {
	if l.WalkStart == nil || len(l.Ways) == 0 || car == nil {
		return false
	}
	first := l.Ways[0].WayID
	if a := l.ToFootway; a != nil {
		return a.FromWayID == car.WayID && a.ToWayID == first
	}
	return car.reaches(*l.WalkStart, first)
}
