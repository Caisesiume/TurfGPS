package planner

import (
	"context"
	"encoding/json"
	"io"
)

// WriteStopNotices adapts RecommendationView.Show to the browser's
// read-only stop report. Preserve visit order and supplied disclosure text.
// Do not export locations, journey geometry, user information or costs.
func WriteStopNotices(w io.Writer) func(context.Context, []PresentedAlternative, string) error {
	type routeInfo struct {
		ZoneDataStale bool    `json:"zoneDataStale"`
		Stretch       bool    `json:"stretch"`
		Gain          []int32 `json:"gain,omitempty"`
	}
	type visit struct {
		Zone            int32    `json:"zone"`
		AdditionalZones []int32  `json:"additionalZones,omitempty"`
		Notices         []string `json:"notices"`
	}
	return func(ctx context.Context, offers []PresentedAlternative, notice string) error {
		routes := make([][]visit, len(offers))
		info := make([]routeInfo, len(offers))
		for i, a := range offers {
			info[i].Stretch = a.Stretch
			info[i].ZoneDataStale = a.Journey.ZoneDataStale
			info[i].Gain = a.Gain
			routes[i] = make([]visit, len(a.Stops))
			for j, s := range a.Stops {
				routes[i][j] = visit{Zone: s.Zone, AdditionalZones: s.ZoneIDs()[1:], Notices: append([]string{}, s.AccessNotices...)}
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(struct {
			Routes    [][]visit   `json:"routes"`
			RouteInfo []routeInfo `json:"routeInfo"`
			Limit     string      `json:"candidateLimitNotice"`
		}{routes, info, notice})
	}
}
