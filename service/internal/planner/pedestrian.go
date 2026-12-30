package planner

import (
	"context"
	"errors"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// PedestrianWay reports the map evidence on one traversed way. Checked
// includes a successful lookup with no restriction tags. A missing lookup
// gives no evidence about the way in either direction.
type PedestrianWay struct {
	WayID                               int64
	Checked                             bool
	PedestriansBarred, AccessRestricted bool
	// PlainSurfaceTag is a raw observation only. It cannot establish
	// continuous coverage, a walking speed or permission to walk.
	PlainSurfaceTag string
}

// ValidateWalk returns provider-ordered connections for the same stop and
// zone. Supply every traversed mapped way, including the return journey.
// A barred way invalidates its path only. AccessExcluded is reserved for
// a separate candidate-wide exclusion. A successful empty result means
// no walking path exists. Report provider failures as errors.
type ValidateWalk func(context.Context, corridor.Zone, StoppingPosition) ([]AccessValidation, error)

func (link *AccessConnection) pedestrianAccess() bool {
	return link != nil && usableWays(link.Ways)
}

func usableWays(ways []PedestrianWay) bool {
	if len(ways) == 0 {
		return false
	}
	for _, way := range ways {
		if way.WayID <= 0 || !way.Checked || way.PedestriansBarred || way.AccessRestricted {
			return false
		}
	}
	return true
}

// Check candidate-wide exclusions first. A partial connection must
// never hide a later path that passes every check.
func (c *ClassifiedCandidate) validateWalks(ctx context.Context, checks AccessChecks, pos StoppingPosition, target Point, road StoppingRoad) error {
	if checks.Walk == nil {
		return errors.New("missing walking validator")
	}
	if checks.Walking.Threshold.maximum == nil {
		return errors.New("walking requires a configured gradient threshold")
	}
	paths, err := checks.Walk(ctx, c.Zone(), pos)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, v := range paths {
		if v.Class == AccessExcluded {
			c.class = AccessExcluded
			return nil
		}
	}
	// RD-007. This method is reached only after establishing a stop.
	c.class = AccessExcluded
	for _, v := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		if v.Connection.unreachable(pos.At, target) || checks.Walking.Threshold.excludes(v.Connection) {
			continue
		}
		trial := ClassifiedCandidate{zone: c.zone}
		if err := trial.validateEvidence(ctx, checks, pos, target, road, v, true); err != nil {
			return err
		}
		// A reviewed borderline walk already has full traversal evidence.
		// A later path to the same target must not displace it.
		if trial.Class() == AccessParkAndWalk || (trial.uncertainty.CoordinateBorderline && trial.traversal != nil) {
			*c = trial
			return nil
		}
		if c.class == AccessExcluded || trial.walk.RoundTrip > 0 || (trial.fallbackWalk > 0 && c.walk.RoundTrip == 0) {
			*c = trial
		}
	}
	return nil
}

// A reported gap is a broken path. Unknown connectivity and missing
// evidence alone cannot prove a break (FR-082).
func (link *AccessConnection) unreachable(start, target Point) bool {
	if link == nil || link.Disconnected || link.From.At != start {
		return true
	}
	if a := link.ToFootway; a != nil && a.From != start {
		return true
	}
	if link.WalkStart != nil && validPoint(*link.WalkStart) && !link.joinsCar() {
		return true
	}
	// The last section's destination is independent of evidence about
	// the join. A missing mapped endpoint cannot erase a known shortfall.
	if a := link.Unmapped; a != nil && a.To != target {
		return true
	}
	if link.WalkEnd != nil && validPoint(*link.WalkEnd) && !link.joinsTarget(target) {
		return true
	}
	for _, w := range link.Ways {
		if w.PedestriansBarred || w.AccessRestricted {
			return true
		}
	}
	return false
}
