package planner

import "fmt"

// Removal reports whether curation rules out produced[i]. It can compare
// that alternative with the full set, including earlier removals. It must
// treat the alternatives as read-only.
type Removal func(produced []Alternative, i int) (bool, error)

// filterEligible returns every survivor in production order (FR-013, #12). The caller
// supplies eligible alternatives already checked for the same journey.
// A nil removal leaves them all eligible. Even a single survivor or an
// empty set stands as it is. Curation can only subtract from the offer.
//
// The result has its own slice but shares the routes and stops it carries.
func filterEligible(produced []Alternative, remove Removal) ([]Alternative, error) {
	offered := make([]Alternative, 0, len(produced))
	for i, alt := range produced {
		if remove != nil {
			drop, err := remove(produced, i)
			if err != nil {
				return nil, fmt.Errorf("curating alternative %d: %w", i, err)
			}
			if drop {
				continue
			}
		}

		offered = append(offered, alt)
	}

	return offered, nil
}
