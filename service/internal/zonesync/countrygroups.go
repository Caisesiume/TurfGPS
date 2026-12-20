package zonesync

// zoneIDsByCountry groups a full fetch for aggregates only (FR-037, #40).
// Architecture.md § Retrieving zones describes when the region name
// stands for the country. Keep that inference out of the stored Zone
// and all safety decisions, including speed-limit resolution.
func zoneIDsByCountry(zones []Zone) map[string][]int32 {
	groups := make(map[string][]int32)
	for _, zone := range zones {
		country := zone.RegionName
		if zone.RegionCountry != nil {
			country = *zone.RegionCountry
		}

		groups[country] = append(groups[country], zone.ID)
	}

	return groups
}
