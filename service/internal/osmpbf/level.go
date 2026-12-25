package osmpbf

import "strings"

// LevelTag identifies the complete families examined by RD-101. The loader
// and planner must agree even on qualifiers and empty values. Expanding
// this set requires a new service_tags_revision for earlier publications.
func LevelTag(key string) bool {
	family, _, _ := strings.Cut(key, ":")
	switch family {
	case "bridge", "tunnel", "covered", "indoor", "location", "cutting", "embankment", "layer", "level", "ele":
		return true
	}
	return false
}
