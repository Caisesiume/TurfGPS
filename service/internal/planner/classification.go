package planner

import (
	"context"
	"errors"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// AccessClass is one terminal outcome of access classification (FR-067).
// The zero value leaves access uncertain.
type AccessClass uint8

const (
	AccessUncertain AccessClass = iota
	AccessDirectRoad
	AccessParkAndWalk
	AccessExcluded
)

// ClassifiedCandidate pairs a promoted zone with its result on this road.
// Only completed direct and walking estimates carry a priced stop.
type ClassifiedCandidate struct {
	zone       corridor.Zone
	class      AccessClass
	position   StoppingPosition
	estimate   AccessEstimate
	restricted bool
}

// Zone returns a copy so callers cannot change the promotion's type metadata.
func (c ClassifiedCandidate) Zone() corridor.Zone {
	z := c.zone
	if z.TypeID != nil {
		z.TypeID = new(*z.TypeID)
	}
	return z
}

func (c ClassifiedCandidate) Class() AccessClass { return c.class }

// Position returns the mapped stop used for a completed direct or walking estimate.
func (c ClassifiedCandidate) Position() (StoppingPosition, bool) {
	return c.position, c.estimate.valid()
}

// Estimate is absent for uncertain and excluded candidates.
func (c ClassifiedCandidate) Estimate() (AccessEstimate, bool) {
	return c.estimate, c.estimate.valid()
}

// Restricted distinguishes a recorded restriction from missing evidence.
func (c ClassifiedCandidate) Restricted() bool { return c.restricted }

// AccessChecks supplies road-specific map evidence and checks. Identify
// returns the feature and its mapped point, or nil for no point. Excluded
// applies independent hard exclusions even for a restricted feature.
// Estimate applies the remaining access rules and supplies a labelled
// stop cost for either confident outcome. Errors abort the entire batch.
type AccessChecks struct {
	Identify func(context.Context, corridor.Zone) (StopFeature, *Point, error)
	Excluded func(context.Context, corridor.Zone, StoppingPosition) (bool, error)
	Estimate func(context.Context, corridor.Zone, StoppingPosition) (AccessClass, AccessEstimate, error)
}

// ClassifyAccess runs in promotion order. A bare class or coordinate
// cannot establish a stop. See RD-001, RD-002, RD-004 and RD-007.
func (p Promotion) ClassifyAccess(ctx context.Context, checks AccessChecks) ([]ClassifiedCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if checks.Identify == nil || checks.Excluded == nil || checks.Estimate == nil {
		return nil, errors.New("incomplete access checks")
	}
	out := make([]ClassifiedCandidate, len(p.Zones))
	for i, z := range p.Zones {
		c := ClassifiedCandidate{zone: z}
		if err := c.classify(ctx, checks); err != nil {
			return nil, fmt.Errorf("classifying zone %d: %w", z.ID, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

func (c *ClassifiedCandidate) classify(ctx context.Context, checks AccessChecks) error {
	feature, at, err := checks.Identify(ctx, c.Zone())
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if at == nil || !validPoint(*at) || !feature.identified() {
		return nil
	}
	pos := StoppingPosition{At: *at, Feature: feature}
	c.restricted = feature.Restriction == RestrictionRecorded
	excluded, err := checks.Excluded(ctx, c.Zone(), pos)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if excluded {
		c.class = AccessExcluded
		return nil
	}
	if feature.Restriction != NoRestrictionRecorded {
		return nil
	}
	class, estimate, err := checks.Estimate(ctx, c.Zone(), pos)
	if err != nil {
		return err
	}
	switch class {
	case AccessExcluded:
		c.class = AccessExcluded
	case AccessDirectRoad, AccessParkAndWalk:
		if !estimate.valid() || estimate.Stop().Zone != c.zone.ID || estimate.Stop().At != pos.At {
			return errors.New("access estimate missing or inconsistent with the identified stop")
		}
		c.class, c.position, c.estimate = class, pos, estimate
	}
	return nil
}
