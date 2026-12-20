package planner

import (
	"slices"
	"time"
)

// OfferWithLimit applies final curation while keeping a zone capture within
// the user's stated limit whenever eligible contains one (FR-043, #47).
// As for Offer, pass only checked alternatives for the same journey. Apply
// exclusions and other eligibility filters upstream, never through curate.
// Run Beaten and then RemoveDuplicate in prior Offer passes.
//
// If curation would lose every fitting capture, keep the first in production
// order at its original position among survivors. No other decision changes.
func OfferWithLimit(eligible []Alternative, limit time.Duration, curate Removal) ([]Alternative, error) {
	var fallback *Alternative
	var position, kept int
	var covered bool

	offered, err := Offer(eligible, func(all []Alternative, i int) (bool, error) {
		added, err := all[i].AdditionalTime()
		if err != nil {
			return false, err
		}

		var drop bool
		if curate != nil {
			drop, err = curate(all, i)
			if err != nil {
				return false, err
			}
		}

		// Each Turf stop captures a zone.
		if len(all[i].Stops) != 0 && added <= limit {
			if !drop {
				covered = true
			} else if fallback == nil {
				fallback, position = &all[i], kept
			}
		}
		if !drop {
			kept++
		}
		return drop, nil
	})
	if err != nil {
		return nil, err
	}
	if !covered && fallback != nil {
		offered = slices.Insert(offered, position, *fallback)
	}
	return offered, nil
}
