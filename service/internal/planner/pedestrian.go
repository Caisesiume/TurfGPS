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
}

// ValidateWalk returns provider-ordered connections for the same stop and
// zone. Supply every traversed mapped way, including the return journey.
// A barred way invalidates its path only. AccessExcluded is reserved for
// a separate candidate-wide exclusion.
type ValidateWalk func(context.Context, corridor.Zone, StoppingPosition) ([]AccessValidation, error)

func (link *AccessConnection) pedestrianAccess() bool {
	if link == nil || len(link.Ways) == 0 {
		return false
	}
	for _, way := range link.Ways {
		if way.WayID <= 0 || !way.Checked || way.PedestriansBarred || way.AccessRestricted {
			return false
		}
	}
	return true
}

// Check candidate-wide exclusions first. A partial connection must
// never hide a later path that passes every check.
func (c *ClassifiedCandidate) validateWalks(ctx context.Context, checks AccessChecks, pos StoppingPosition, target Point) error {
	if checks.Walk == nil {
		return errors.New("missing walking validator")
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
	for i, v := range paths {
		trial := ClassifiedCandidate{zone: c.zone}
		if err := trial.validateEvidence(ctx, checks, pos, target, StoppingRoad{}, v, true); err != nil {
			return err
		}
		if trial.Class() == AccessParkAndWalk {
			*c = trial
			return nil
		}
		if i == 0 || trial.walk.RoundTrip > 0 || (trial.fallbackWalk > 0 && c.walk.RoundTrip == 0) {
			*c = trial
		}
	}
	return nil
}
