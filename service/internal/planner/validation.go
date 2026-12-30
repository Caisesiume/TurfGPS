package planner

import (
	"context"
	"errors"
	"math"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// AccessConnection is an identified link, supplied by the access provider.
// A distance calculation cannot produce one. The endpoints are the mapped
// stop and the zone coordinate, never a point on a nearby road.
type AccessConnection struct {
	From StoppingPosition
	To   Point
	// WalkEnd is the actual endpoint returned by pedestrian routing.
	// To remains the requested zone coordinate. Unmapped connects a
	// short route to that target when the provider establishes the link.
	// Disconnected is a confirmed break, distinct from unresolved connectivity.
	Disconnected bool
	// The first way carries WalkStart, the actual pedestrian origin.
	Ways      []PedestrianWay
	WalkStart *Point
	ToFootway *FootwayConnection
	WalkEnd   *Point
	Unmapped  *FinalApproach
	// Only a connected walk with an explicitly unavailable profile may use the fallback.
	Profile            []WalkSegment
	ProfileUnavailable bool
}

type ValidateAccess func(context.Context, corridor.Zone, StoppingPosition) (AccessValidation, error)

// AccessValidation reports evidence for the selected regime. AccessExcluded
// is reserved for an independent hard exclusion. A missing fact is unknown.
type AccessValidation struct {
	path        *checkedWalkPath
	checkedWalk *GroundSite // Only after matching both traces and verifying terrain on this publication.
	Class       AccessClass
	Connection  *AccessConnection
	Drivable    bool
	// DirectWayID identifies the stopping way actually examined for
	// bridge, tunnel, layer and barrier evidence. Even at identical
	// coordinates the approach cannot vouch for a bridge or tunnel.
	DirectWayID int64
	// A negative result establishes a mismatch only with resolved
	// structure and level evidence, or a known barrier respectively.
	LevelsCompatible, BarrierFree bool
	Terrain                       TerrainEvidence
}

func (c *ClassifiedCandidate) validate(ctx context.Context, checks AccessChecks, pos StoppingPosition, road StoppingRoad, forceWalk bool) error {
	target := Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}
	if !validPoint(target) {
		return errors.New("invalid zone coordinate")
	}
	walking := forceWalk || !checks.tolerance.within(pos.At, target)
	if walking {
		return c.validateWalks(ctx, checks, pos, target, road)
	}
	v, err := checks.directEvidence(ctx, c.Zone(), pos, road)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if v.establishedSeparation(pos, target) {
		return c.validateWalks(ctx, checks, pos, target, road)
	}
	return c.validateEvidence(ctx, checks, pos, target, road, v, false)
}

// FR-071/072. An unresolved level stays uncertain even when a barrier
// is recorded. An independent exclusion still takes precedence.
func (v AccessValidation) establishedSeparation(pos StoppingPosition, target Point) bool {
	if v.Class != AccessDirectRoad && v.Class != AccessUncertain {
		return false
	}
	if !v.describes(pos, target) || v.DirectWayID != pos.DrivingWayID || !v.Terrain.ClearStructures || !v.Terrain.KnownLevels {
		return false
	}
	return !v.LevelsCompatible || (v.Terrain.KnownBarriers && !v.BarrierFree)
}

func (v AccessValidation) describes(pos StoppingPosition, target Point) bool {
	return v.Drivable && v.Connection != nil && v.Connection.From == pos && v.Connection.To == target
}

func (c *ClassifiedCandidate) validateEvidence(ctx context.Context, checks AccessChecks, pos StoppingPosition, target Point, road StoppingRoad, v AccessValidation, walking bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if v.Class == AccessExcluded {
		c.class = AccessExcluded
		return nil
	}
	required := AccessDirectRoad
	if walking {
		required = AccessParkAndWalk
	}
	if walking && v.Connection != nil && v.Connection.Unmapped != nil {
		v.Terrain.MappedTerrain = false
	}
	level, err := checks.Labels.level(v.Terrain, walking)
	if err != nil {
		return err
	}
	c.uncertainty = AccessUncertainty{UnmappedApproach: !v.Terrain.MappedTerrain, IncompleteProfile: walking && !v.Terrain.CompleteProfile}
	c.confidence = checks.Labels.Uncertain
	if !v.describes(pos, target) {
		return nil
	}
	if walking {
		if v.Class != required && v.Class != AccessUncertain {
			return nil
		}
		if !v.Connection.pedestrianAccess() || !v.Connection.linkedTo(checks.network) || !v.Connection.reachesTarget() || !v.Terrain.ConnectedPath {
			return nil
		}
		if !v.Terrain.CompleteProfile {
			c.fallbackWalk = checks.Walking.fallback(v.Connection, v.Terrain)
			return nil
		}
		if !v.Terrain.RoutedDistance {
			return nil
		}
		if !v.Connection.profiled() {
			c.uncertainty.IncompleteProfile = true
			return nil
		}
		c.outbound = copyWalk(v.Connection.outbound())
		c.walk = checks.Walking.measureProfile(c.outbound)
		if c.walk.RoundTrip == 0 {
			return nil
		}
	} else if !v.directOn(road.WayID) {
		return nil
	}
	if level == checks.Labels.Uncertain {
		return nil
	}
	if walking && !checks.maximumWalk.permits(c.walk) {
		if v.Class == required {
			c.class = AccessExcluded
		}
		return nil
	}
	site := GroundSite{Load: checks.load, Stop: pos, ZoneID: c.zone.ID, Target: target}
	verified := !walking || (v.checkedWalk != nil && *v.checkedWalk == site)
	if checks.routeServices && level == checks.Labels.Supported {
		if verified && v.Class == AccessUncertain {
			c.traversal = &reserveTraversal{site: site, walk: c.walk}
			return nil
		}
		if v.Class == required && c.screenCoordinate(checks, site, walking, verified, v) {
			return nil
		}
	}
	if v.Class != required || checks.reserveOnly {
		return nil
	}
	if !checks.routeServices {
		if err := c.checkStopOffer(ctx, checks, pos, walking); err != nil || c.class == AccessExcluded {
			return err
		}
	}
	walk := c.walk.RoundTrip
	if checks.Manoeuvre != nil {
		manoeuvre, err := checks.Manoeuvre(ctx, pos)
		if err != nil {
			return err
		}
		road.Manoeuvre = manoeuvre
	}
	stop, err := checks.BasePrice(ctx, c.Zone(), pos, road, required)
	if err != nil {
		return err
	}
	if stop.Zone != c.zone.ID || stop.At != pos.At {
		return errors.New("access estimate inconsistent with the identified stop")
	}
	if stop.access == AccessParkAndWalk {
		return errors.New("base price already includes a walk")
	}
	if stop.Uncertainty != (AccessUncertainty{}) {
		return errors.New("priced stop contradicts supported terrain evidence")
	}
	// Neither a shared parking node nor a service way verifies permission.
	if checks.routeServices || pos.Feature.Kind == MappedServiceRoad {
		level = checks.Labels.Uncertain
		c.uncertainty.StoppingUnverified = true
		stop.Uncertainty = c.uncertainty
	}
	if stop.Time <= 0 || stop.Time > math.MaxInt64-walk {
		return errors.New("invalid or overflowing stop time")
	}
	stop.Time += walk
	stop.network = checks.network
	stop.verified = nil
	if s := checks.routeOffers; s != nil && s.route.ordinary != nil {
		if visits := s.visits[stop.At]; len(visits) == 1 && s.route.Legs[visits[0].leg].Warned {
			v := visits[0]
			index := v.vertex
			for _, leg := range s.route.Legs[:v.leg] {
				index += len(leg.Shape)
			}
			stop.routeVertex = &index
			stop.verified = &warnedVisit{drive: s.route.ordinary, visit: v, zone: stop.Zone, network: stop.network}
		}
	}
	stop.access = required
	stop.walk = c.walk
	stop.path = nil
	if walking && verified && v.path != nil && v.path.site == site {
		path := *v.path
		path.outboundMetres = c.walk.OutboundMetres
		stop.path = &path
	}
	estimate, err := NewAccessEstimate(stop, level)
	if err != nil {
		return err
	}
	c.class, c.position, c.estimate, c.confidence = required, pos, estimate, level
	return nil
}

func (v AccessValidation) directOn(way int64) bool {
	return v.DirectWayID == way && v.LevelsCompatible && v.BarrierFree
}

func (c *ClassifiedCandidate) checkStopOffer(ctx context.Context, checks AccessChecks, pos StoppingPosition, walking bool) error {
	if err := checks.network.checkJunction(ctx, c.Zone(), pos, checks, walking); err != nil {
		return err
	}
	if checks.selectOffer != nil {
		offer, err := checks.selectOffer(ctx, pos, checks.network)
		if err != nil {
			return err
		}
		if offer != OfferEligible {
			c.class = AccessExcluded
			return nil
		}
	} else if checks.routeServices {
		return ErrAccessUnchecked
	}
	return nil
}
