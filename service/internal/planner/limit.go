package planner

import (
	"fmt"
	"slices"
)

// Only run optional removals on alternatives already admitted to the offer.
func curate(offered []Alternative, fits []bool, removals ...Removal) ([]Alternative, error) {
	var err error
	for _, remove := range removals {
		if remove == nil {
			continue
		}
		offered, fits, err = curateWithLimit(offered, fits, remove)
		if err != nil {
			return nil, err
		}
	}
	return offered, nil
}

// Decide against the full input of this pass before removing anything.
func curateWithLimit(all []Alternative, fits []bool, remove Removal) ([]Alternative, []bool, error) {
	drop := make([]bool, len(all))
	covered := false
	for i := range all {
		removed, err := remove(all, i)
		if err != nil {
			return nil, nil, fmt.Errorf("curating alternative %d: %w", i, err)
		}
		drop[i] = removed
		covered = covered || (fits[i] && !removed)
	}

	// If necessary, keep the first fit as its group's representative.
	// An earlier stretch may have the same general route and captures.
	first := slices.Index(fits, true)
	rescue := first >= 0 && !covered
	if rescue {
		drop[first] = false
	}

	next := make([]bool, 0, len(all))
	offered, err := filterEligible(all, func(produced []Alternative, i int) (bool, error) {
		if drop[i] {
			return true, nil
		}
		if rescue && i != first {
			duplicate, err := RemoveDuplicate([]Alternative{produced[first], produced[i]}, 1)
			if err != nil || duplicate {
				return duplicate, err
			}
		}
		next = append(next, fits[i])
		return false, nil
	})
	return offered, next, err
}
