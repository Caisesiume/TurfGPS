package planner

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// AccessConnection is an identified link, supplied by the access provider.
// A distance calculation cannot produce one. The endpoints are the mapped
// stop and the zone coordinate, never a point on a nearby road.
type AccessConnection struct {
	From StoppingPosition
	To   Point
	// Only a connected walk with an explicitly unavailable profile may use the fallback.
	Profile            []WalkSegment
	ProfileUnavailable bool
}

type ValidateAccess func(context.Context, corridor.Zone, StoppingPosition) (AccessValidation, error)

// AccessValidation reports evidence for the selected regime. AccessExcluded
// is reserved for an independent hard exclusion. A missing fact is unknown.
type AccessValidation struct {
	Class      AccessClass
	Connection *AccessConnection
	Drivable   bool
	// DirectWayID identifies the stopping way actually examined for
	// bridge, tunnel, layer and barrier evidence. Even at identical
	// coordinates the approach cannot vouch for a bridge or tunnel.
	DirectWayID                   int64
	LevelsCompatible, BarrierFree bool
	Terrain                       TerrainEvidence
}

func (c *ClassifiedCandidate) validate(ctx context.Context, checks AccessChecks, pos StoppingPosition, road StoppingRoad, forceWalk bool) error {
	target := Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}
	if !validPoint(target) {
		return errors.New("invalid zone coordinate")
	}
	walking := forceWalk || !checks.tolerance.within(pos.At, target)
	validate, required := checks.Direct, AccessDirectRoad
	if walking {
		validate, required = checks.Walk, AccessParkAndWalk
	}
	if validate == nil {
		return errors.New("missing validator for selected access regime")
	}
	v, err := validate(ctx, c.Zone(), pos)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if v.Class == AccessExcluded {
		c.class = AccessExcluded
		return nil
	}
	level, err := checks.Labels.level(v.Terrain, walking)
	if err != nil {
		return err
	}
	c.uncertainty = AccessUncertainty{UnmappedApproach: !v.Terrain.MappedTerrain, IncompleteProfile: walking && !v.Terrain.CompleteProfile}
	c.confidence = checks.Labels.Uncertain
	if !v.Drivable || v.Connection == nil || v.Connection.From != pos || v.Connection.To != target {
		return nil
	}
	if walking && (v.Class == required || v.Class == AccessUncertain) && !v.Terrain.CompleteProfile {
		c.fallbackWalk = checks.Walking.fallback(v.Connection, v.Terrain)
		return nil
	}
	if v.Class != required {
		return nil
	}
	if !walking && (v.DirectWayID != road.WayID || !v.LevelsCompatible || !v.BarrierFree) {
		return nil
	}
	if level == checks.Labels.Uncertain {
		return nil
	}

	var walk time.Duration
	if walking {
		var ok bool
		walk, ok = checks.Walking.roundTrip(v.Connection.Profile)
		if !ok || v.Connection.ProfileUnavailable {
			return nil
		}
	}
	stop, err := checks.BasePrice(ctx, c.Zone(), pos, required)
	if err != nil {
		return err
	}
	if stop.Zone != c.zone.ID || stop.At != pos.At {
		return errors.New("access estimate inconsistent with the identified stop")
	}
	if stop.Uncertainty != (AccessUncertainty{}) {
		return errors.New("priced stop contradicts supported terrain evidence")
	}
	if stop.Time <= 0 || stop.Time > math.MaxInt64-walk {
		return errors.New("invalid or overflowing stop time")
	}
	stop.Time += walk
	estimate, err := NewAccessEstimate(stop, level)
	if err != nil {
		return err
	}
	c.class, c.position, c.estimate, c.confidence = required, pos, estimate, level
	return nil
}
