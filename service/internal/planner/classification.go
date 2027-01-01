package planner

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	routeIndex     int
	traversal      *reserveTraversal
	zone           corridor.Zone
	class          AccessClass
	position       StoppingPosition
	identified     StoppingPosition
	reviewPosition StoppingPosition // Only a verified route stop, independent of pricing.
	estimate       AccessEstimate
	walk           WalkMeasurement
	outbound       []WalkSegment
	fallbackWalk   time.Duration
	restricted     bool
	confidence     string
	uncertainty    AccessUncertainty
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

// FallbackWalk returns only a degraded walking time for an uncertain
// candidate. It is never a priced stop.
func (c ClassifiedCandidate) FallbackWalk() (time.Duration, bool) {
	return c.fallbackWalk, c.class == AccessUncertain && c.fallbackWalk > 0
}

// Restricted distinguishes a recorded restriction from missing evidence.
func (c ClassifiedCandidate) Restricted() bool { return c.restricted }

// Confidence remains available for an assessed reserve without retaining
// a price. A candidate with no assessment has no recorded level.
func (c ClassifiedCandidate) Confidence() (string, bool) { return c.confidence, c.confidence != "" }

func (c ClassifiedCandidate) Uncertainty() AccessUncertainty { return c.uncertainty }

// AccessChecks supplies road-specific evidence. Identify returns a mapped
// feature and point, preferring an established direct stop when available.
// Excluded applies independent hard exclusions even for restricted features.
// Direct and Walk examine that same position. An established level or
// barrier failure switches from Direct to Walk. BasePrice supplies all
// stop time except walking, including car exit and entry for park-and-walk.
// The planner adds walking exactly once.
type AccessChecks struct {
	reserveOnly      bool // A recheck cannot turn a lost reserve into a priced stop.
	coordinateScreen coordinateScreen
	vertex           int

	routeWalks    bool
	walkTerrain   CheckWalkTerrain
	approaches    MappedWalkProvider
	routeServices bool
	routeWays     map[Point][]int64
	sites         parkingSites
	routeOffers   *offerSelection
	selectOffer   func(context.Context, StoppingPosition, *DrivingStop) (StopOffer, error)
	ground        CheckGround
	load          AccessLoad
	resolve       resolveStop
	network       *DrivingStop
	Walking       WalkingModel
	roadPolicy    StoppingRoadPolicy
	maximumWalk   WalkingLimit
	road          func(context.Context, StoppingPosition) (StoppingRoad, error)
	// Manoeuvre supplies timing context only after admission. The same
	// driving way can serve several different stopping places.
	Manoeuvre func(context.Context, StoppingPosition) (Manoeuvre, error)
	// WalkingPosition searches for a different established place to stop.
	// Return no point when there is no alternative.
	WalkingPosition func(context.Context, corridor.Zone, StoppingPosition) (StopFeature, *Point, error)
	tolerance       DirectTolerance
	Labels          ConfidenceLabels
	Identify        func(context.Context, corridor.Zone) (StopFeature, *Point, error)
	Excluded        func(context.Context, corridor.Zone, StoppingPosition) (bool, error)
	Direct          ValidateAccess
	Walk            ValidateWalk
	BasePrice       func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error)
}

// ClassifyAccess runs in promotion order. A bare class or coordinate
// cannot establish a stop. See RD-001, RD-002, RD-004 and RD-007.
func (p Promotion) ClassifyAccess(ctx context.Context, checks AccessChecks) ([]ClassifiedCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	checks.resolve = p.resolve
	if checks.routeWalks {
		return nil, fmt.Errorf("%w: walking routes need a checked detour base", ErrAccessUnchecked)
	}
	checks.tolerance = p.direct
	checks.roadPolicy = p.stopping
	checks.maximumWalk = p.maximumWalk
	missingSource := !checks.routeServices && (checks.WalkingPosition == nil || checks.Identify == nil)
	if checks.resolve == nil || checks.roadPolicy.maximum == nil || checks.road == nil || missingSource || checks.Excluded == nil || checks.BasePrice == nil || !checks.tolerance.valid() {
		return nil, errors.New("incomplete access checks")
	}
	if checks.routeServices && len(p.Zones) > 0 {
		checks.routeWays = p.waysAtVertices()
	}
	out := make([]ClassifiedCandidate, len(p.Zones))
	for i, z := range p.Zones {
		c := ClassifiedCandidate{zone: z}
		if err := c.classify(ctx, checks, p); err != nil {
			return nil, fmt.Errorf("classifying zone %d: %w", z.ID, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

func (c *ClassifiedCandidate) classify(ctx context.Context, checks AccessChecks, p Promotion) error {
	if checks.routeServices {
		pos, index, err := p.serviceStop(ctx, c.Zone(), checks)
		if err != nil || pos == nil {
			return err
		}
		if checks.routeOffers != nil {
			checks.routeOffers = checks.routeOffers.atVisit(pos.At, index)
			checks.selectOffer = checks.routeOffers.selectOffer
		}
		checks.vertex = index
		if err := c.checkPosition(ctx, checks, *pos, nil); err != nil {
			return err
		}
		// Walking validation can replace the candidate with the chosen walk.
		c.routeIndex = index
		if c.traversal != nil {
			c.traversal.visit = index
		}
		c.estimate.stop.routeVertex = new(index)
		return nil
	}
	feature, at, err := checks.Identify(ctx, c.Zone())
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if at == nil {
		return nil
	}
	return c.checkPosition(ctx, checks, StoppingPosition{At: *at, Feature: feature}, nil)
}

func (c *ClassifiedCandidate) checkPosition(ctx context.Context, checks AccessChecks, pos StoppingPosition, refused *StoppingRoad) error {
	feature := pos.Feature
	if !validPoint(pos.At) || !feature.identified() {
		return nil
	}
	if checks.routeServices {
		shared := feature.Kind == MappedParking && feature.OSMType == "n"
		if pos.offer() != OfferEligible || (!shared && feature.Kind != MappedServiceRoad) {
			return nil
		}
		if checks.selectOffer == nil {
			return ErrAccessUnchecked
		}
	}
	if checks.Excluded == nil || checks.resolve == nil || checks.road == nil {
		return ErrAccessUnchecked
	}
	identified := pos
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
	// Supplied polygons can become uncertain before the final offer check.
	// Apply the site veto before assessment, without granting discovery or
	// changing the identity supplied by the caller.
	if feature.Kind == MappedParking && feature.OSMType != "n" {
		if err := feature.checkParkingSite(ctx, checks.sites, checks.load); err != nil {
			return err
		}
	}
	if feature.Kind == MappedParking && feature.NamedByMarkedSite {
		c.class = AccessExcluded
		return nil
	}
	if feature.Restriction != NoRestrictionRecorded {
		return nil
	}
	resolved, err := checks.resolve(ctx, pos)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if resolved == nil || resolved.WayID <= 0 || !validPoint(resolved.At) {
		return nil
	}
	if checks.routeServices && !resolved.matchesPosition(pos) {
		return nil
	}
	checks.network = resolved
	pos.DrivingWayID = resolved.WayID
	pos.At = resolved.At
	excluded, err = checks.Excluded(ctx, c.Zone(), pos)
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
	road, err := checks.road(ctx, pos)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target := Point{Latitude: c.zone.Latitude, Longitude: c.zone.Longitude}
	if !validPoint(target) {
		return errors.New("invalid zone coordinate")
	}
	if refused != nil && refused.WayID == road.WayID {
		return nil
	}
	if !checks.roadPolicy.admits(road) {
		if checks.routeServices || refused != nil || !checks.tolerance.within(pos.At, target) {
			return nil
		}
		alternative, point, err := checks.WalkingPosition(ctx, c.Zone(), pos)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if point == nil || *point == pos.At {
			return nil
		}
		return c.checkPosition(ctx, checks, StoppingPosition{At: *point, Feature: alternative}, &road)
	}
	if road.WayID != pos.DrivingWayID {
		return nil
	}
	if feature.Kind == MappedServiceRoad {
		if feature.OSMType != "w" || feature.OSMID != road.WayID {
			return nil
		}
		if road.service != NoRestrictionRecorded {
			c.restricted = road.service == RestrictionRecorded
			return nil
		}
	}
	// Discovery binds one exact way even when a walk starts on a joined
	// way. Check that visit before terrain or walk evidence can be uncertain.
	if checks.routeServices {
		if err := c.checkStopOffer(ctx, checks, pos, false); err != nil || c.class == AccessExcluded {
			return err
		}
	}
	if err := c.validate(ctx, checks, pos, road, refused != nil); err != nil {
		return err
	}
	// Walking validation may have replaced the entire candidate.
	if checks.routeServices && c.class != AccessExcluded {
		c.reviewPosition = pos
		c.uncertainty.StoppingUnverified = true
	}
	c.identified = identified
	return nil
}
