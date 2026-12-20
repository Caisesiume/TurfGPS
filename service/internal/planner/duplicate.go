package planner

import "slices"

// RemoveDuplicate is an Offer removal that keeps the first survivor for
// each general route and captured zone set (FR-014, #13). Run other removals
// such as #14 in a prior Offer pass. An earlier, beaten alternative must
// never suppress a later survivor.
//
// The general route is Base's ordered locations and exact path (leg shapes
// and ordered way IDs with their stretches). Routes between the same ends
// can differ. Zone-level detours belong to Journey and only the set of
// captured IDs matters, regardless of visit order or repeated stops.
func RemoveDuplicate(produced []Alternative, i int) (bool, error) {
	candidate := produced[i]
	zones := candidate.Captured()
	for _, earlier := range produced[:i] {
		if sameGeneralRoute(earlier.Base, candidate.Base) && slices.Equal(earlier.Captured(), zones) {
			return true, nil
		}
	}

	return false, nil
}

func sameGeneralRoute(a, b Journey) bool {
	return slices.Equal(a.Locations, b.Locations) && slices.EqualFunc(a.Legs, b.Legs, func(x, y Leg) bool {
		// Reuse the planner's exact leg comparison, ignoring changes in
		// driving estimates on these local copies.
		x.Duration, y.Duration = 0, 0
		return x.same(y)
	})
}
