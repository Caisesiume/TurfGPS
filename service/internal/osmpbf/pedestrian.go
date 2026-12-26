package osmpbf

import "strings"

// PedestrianTag is shared by the batch writer and RD-103 reader. A
// qualified or malformed permission must survive even when its value is
// empty. Otherwise the planner could treat an unresolved way as unmarked.
func PedestrianTag(key string) bool {
	for field := range strings.SplitSeq(key, ":") {
		name := strings.TrimSpace(field)
		if strings.EqualFold(name, "foot") || strings.EqualFold(name, "access") {
			return true
		}
	}
	return false
}

// WalkingSurfaceTag retains qualified and malformed keys even when their
// values are blank. Keep this independent of RD-103 permission checks.
func WalkingSurfaceTag(key string) bool {
	for field := range strings.SplitSeq(key, ":") {
		if strings.EqualFold(strings.TrimSpace(field), "surface") {
			return true
		}
	}
	return false
}
