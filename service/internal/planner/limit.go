package planner

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// wholeCost supplies the checked whole additional time relative to the
// fastest conventional route for this request (FR-061, #71).
type wholeCost func(Alternative) (time.Duration, error)

// filterWithLimit keeps a within-limit zone capture through every optional
// curation pass (FR-043, #47). Supply all eligible alternatives for the same
// journey after safety exclusions, before any optional removals. For example,
// pass Beaten(value), RemoveDuplicate and then any further curation here.
// Each pass sees the previous pass's survivors in production order.
func filterWithLimit(eligible []Alternative, limit time.Duration, whole wholeCost, removals ...Removal) ([]Alternative, error) {
	if whole == nil {
		return nil, errors.New("missing whole journey cost")
	}

	fits := make([]bool, len(eligible))
	offered, err := filterEligible(eligible, func(all []Alternative, i int) (bool, error) {
		// Retain #7's validation even when the caller has cached whole costs.
		if _, err := all[i].AdditionalTime(); err != nil {
			return false, err
		}
		added, err := whole(all[i])
		if err != nil {
			return false, err
		}
		fits[i] = len(all[i].Stops) != 0 && added <= limit
		return false, nil
	})
	if err != nil {
		return nil, err
	}

	return curate(offered, fits, removals...)
}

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
