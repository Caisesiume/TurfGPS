package config

import "time"

// Both maximum ages come from Architecture.md § Retrieving zones (#35).
// They are independent of the workers' schedules and have no defaults.
const (
	EnvZoneFeedMaxAge     = "TURFGPS_ZONE_FEED_MAX_AGE"
	EnvZoneFullSyncMaxAge = "TURFGPS_ZONE_FULL_SYNC_MAX_AGE"
)

// ZoneBounds holds the maximum age of each successful write at planning time.
type ZoneBounds struct {
	Feed, FullSync time.Duration
}

// LoadZoneBounds requires both bounds when a planner is built.
func LoadZoneBounds(lookup LookupFunc) (ZoneBounds, error) {
	feed, err := positiveDuration(lookup, EnvZoneFeedMaxAge, 0)
	if err != nil {
		return ZoneBounds{}, err
	}

	full, err := positiveDuration(lookup, EnvZoneFullSyncMaxAge, 0)
	if err != nil {
		return ZoneBounds{}, err
	}

	return ZoneBounds{Feed: feed, FullSync: full}, nil
}
