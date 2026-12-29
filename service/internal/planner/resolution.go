package planner

import (
	"context"
	"errors"
	"slices"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// DrivingStop is the driving engine's correlation on the admitted way.
// Other ways qualify only when the provider identifies a unique shared
// OSM node at At and lists every participating way, including WayID.
type DrivingStop struct {
	At         Point
	WayID      int64
	NodeID     int64
	JoinedWays []int64
	admitted   []int64
}

// A provider may only report a point and way. If it also identifies
// the shared node, that identity must agree with the parking evidence.
func (s *DrivingStop) matchesPosition(pos StoppingPosition) bool {
	if s == nil || s.WayID <= 0 || s.WayID != pos.DrivingWayID || s.At != pos.At || !validPoint(s.At) {
		return false
	}
	f := pos.Feature
	return f.Kind != MappedParking || f.OSMType != "n" || s.NodeID == 0 || s.NodeID == f.OSMID
}

func (s *DrivingStop) reaches(at Point, way int64) bool {
	if s == nil || s.At != at || s.WayID <= 0 || way <= 0 {
		return false
	}
	return way == s.WayID || s.NodeID > 0 && slices.Contains(s.JoinedWays, s.WayID) && slices.Contains(s.JoinedWays, way)
}

// Connectivity alone never admits a second stopping road (FR-089).
func (s *DrivingStop) permitsStop(at Point, way int64) bool {
	return s.reaches(at, way) && (way == s.WayID || slices.Contains(s.admitted, way))
}

func (s *DrivingStop) checkJunction(ctx context.Context, z corridor.Zone, pos StoppingPosition, checks AccessChecks, walking bool) error {
	if s == nil || s.WayID <= 0 || s.WayID != pos.DrivingWayID || s.At != pos.At {
		return ErrAccessUnchecked
	}
	s.admitted = nil
	// Route discovery binds the exact driving way. Keep joined ways
	// for pedestrian connectivity only.
	if checks.routeServices || pos.Feature.Kind == MappedServiceRoad {
		return ctx.Err()
	}
	for _, way := range s.JoinedWays {
		if way == s.WayID || !s.reaches(pos.At, way) || slices.Contains(s.admitted, way) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		pos.DrivingWayID = way
		excluded, err := checks.Excluded(ctx, z, pos)
		if err != nil {
			return err
		}
		if excluded {
			continue
		}
		road, err := checks.road(ctx, pos)
		if err != nil {
			return err
		}
		if road.WayID != way || !checks.roadPolicy.admits(road) {
			continue
		}
		if !walking {
			v, err := checks.Direct(ctx, z, pos)
			if err != nil {
				return err
			}
			target := Point{Latitude: z.Latitude, Longitude: z.Longitude}
			if v.Class != AccessDirectRoad || !v.Drivable || !v.directOn(way) || v.Terrain.weak(false) || v.Connection == nil || v.Connection.From != pos || v.Connection.To != target {
				continue
			}
		}
		s.admitted = append(s.admitted, way)
	}
	return ctx.Err()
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
	// Preserve the original position for the access check before both
	// costings switch to the resolved car point.
	if blocked, err := p.stopGapBlocked(ctx, pos.At, at); err != nil || blocked {
		return nil, err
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

// joinEdges retains repeated coordinates. Treat the entire run at the
// stop as one visit, checking every touching way, including both moving
// edges. Point-only edges cannot establish arrival or departure.
func (s *DrivingStop) visit(l Leg, vertex int) (arrived, departed, valid bool) {
	if s == nil || vertex < 0 || vertex >= len(l.Shape) || l.Shape[vertex] != s.At {
		return false, false, false
	}
	lo, hi := vertex, vertex
	for lo > 0 && l.Shape[lo-1] == s.At {
		lo--
	}
	for hi+1 < len(l.Shape) && l.Shape[hi+1] == s.At {
		hi++
	}
	start := 0
	for _, e := range l.Edges {
		end := start + len(e.Shape) - 1
		if end <= start || (start <= hi && end >= lo && !s.permitsStop(s.At, e.WayID)) {
			return false, false, false
		}
		start = end
	}
	return lo > 0, hi+1 < len(l.Shape), start > 0 && start == len(l.Shape)-1
}

// A visit may span intermediate destinations. Only journey endpoints
// can lack one direction of travel.
func (s *DrivingStop) onRoute(base Journey, leg, vertex int) bool {
	if s == nil || leg < 0 || leg >= len(base.Legs) {
		return false
	}
	before, after, ok := s.visit(base.Legs[leg], vertex)
	for i := leg - 1; ok && !before && i >= 0; i-- {
		l := base.Legs[i]
		before, _, ok = s.visit(l, len(l.Shape)-1)
	}
	for i := leg + 1; ok && !after && i < len(base.Legs); i++ {
		_, after, ok = s.visit(base.Legs[i], 0)
	}
	return ok && (before || after)
}

func (s *DrivingStop) arrival(in Leg) bool {
	arrived, _, ok := s.visit(in, len(in.Shape)-1)
	return ok && arrived
}

func (s *DrivingStop) departure(out Leg) bool {
	_, departed, ok := s.visit(out, 0)
	return ok && departed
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
