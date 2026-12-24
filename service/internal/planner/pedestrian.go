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

func (checks AccessChecks) walkEvidence(ctx context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
	if checks.Walk == nil {
		return AccessValidation{}, errors.New("missing walking validator")
	}
	paths, err := checks.Walk(ctx, z, pos)
	if err != nil {
		return AccessValidation{}, err
	}
	var chosen *AccessValidation
	for i := range paths {
		if err := ctx.Err(); err != nil {
			return AccessValidation{}, err
		}
		v := &paths[i]
		if v.Class == AccessExcluded {
			return *v, nil
		}
		if chosen == nil && v.Connection.pedestrianAccess() {
			chosen = v
		}
	}
	if chosen != nil {
		return *chosen, nil
	}
	// No verified connection. Preserve available terrain evidence for
	// disclosure, but never feed an unchecked path to either price model.
	if len(paths) != 0 {
		v := paths[0]
		v.Class = AccessUncertain
		v.Connection = nil
		return v, nil
	}
	return AccessValidation{}, nil
}
