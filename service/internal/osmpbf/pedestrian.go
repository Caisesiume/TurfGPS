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
