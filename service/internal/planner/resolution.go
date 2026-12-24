package planner

import (
	"context"
	"errors"
)

// DrivingStopResolver must be implemented by the same routing provider
// that drives the leg. Resolve the identified feature under car costing.
// Return nil when no position on that feature is established.
type DrivingStopResolver interface {
	ResolveDrivingStop(context.Context, StoppingPosition) (*Point, error)
}

type resolveStop func(context.Context, StoppingPosition) (*Point, error)

func (p *Planner) resolveDrivingStop(ctx context.Context, pos StoppingPosition) (*Point, error) {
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
	at := *point
	if !validPoint(at) || endDistance(pos.At, at) > *p.endTolerance {
		return nil, nil
	}
	return &at, nil
}

// FootwayConnection is an identified walkable section from the resolved
// car position to the first point on the pedestrian route. The provider
// covers this section in the same access, way and terrain evidence.
// No distance is inferred across a gap.
type FootwayConnection struct {
	From, To Point
	Profile  []WalkSegment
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
