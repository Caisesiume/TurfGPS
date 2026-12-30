package planner

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"time"
)

// WriteStopNotices adapts RecommendationView.Show to the browser's
// read-only stop report. Preserve visit order and supplied disclosure text.
// Do not export locations, journey geometry, user information or component costs.
func WriteStopNotices(w io.Writer) func(context.Context, []PresentedAlternative, string) error {
	type timeRange struct {
		Lower string `json:"lower"`
		Upper string `json:"upper"`
	}
	type reserveNotice struct {
		CoordinateBorderline bool   `json:"coordinateBorderline"`
		StoppingUnverified   bool   `json:"stoppingUnverified"`
		UpperBoundSeconds    string `json:"upperBoundSeconds"`
	}
	type routeInfo struct {
		ZoneDataStale              bool       `json:"zoneDataStale"`
		Stretch                    bool       `json:"stretch"`
		AdditionalTimeSeconds      string     `json:"additionalTimeSeconds,omitempty"`
		AdditionalTimeRangeSeconds *timeRange `json:"additionalTimeRangeSeconds,omitempty"`
		Gain                       []int32    `json:"gain,omitempty"`
	}
	type visit struct {
		Reserve         *reserveNotice `json:"reserve,omitempty"`
		Zone            int32          `json:"zone"`
		AdditionalZones []int32        `json:"additionalZones,omitempty"`
		Notices         []string       `json:"notices"`
	}
	return func(ctx context.Context, offers []PresentedAlternative, notice string) error {
		routes := make([][]visit, len(offers))
		info := make([]routeInfo, len(offers))
		for i, a := range offers {
			if a.JourneyUpper != nil {
				info[i].AdditionalTimeRangeSeconds = &timeRange{Lower: journeySeconds(a.JourneyTotal), Upper: journeySeconds(*a.JourneyUpper)}
			} else {
				info[i].AdditionalTimeSeconds = journeySeconds(a.JourneyTotal)
			}
			info[i].Stretch = a.Stretch
			info[i].ZoneDataStale = a.Journey.ZoneDataStale
			info[i].Gain = a.Gain
			routes[i] = make([]visit, len(a.Stops))
			for j, s := range a.Stops {
				routes[i][j] = visit{Zone: s.Zone, AdditionalZones: s.ZoneIDs()[1:], Notices: append([]string{}, s.AccessNotices...)}
				if s.ReserveUpperBound > 0 {
					routes[i][j].Reserve = &reserveNotice{CoordinateBorderline: true, StoppingUnverified: true, UpperBoundSeconds: journeySeconds(s.ReserveUpperBound)}
				}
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

// Keep the assessed nanoseconds exact even beyond float64 precision.
func journeySeconds(total time.Duration) string {
	seconds := big.NewRat(int64(total), int64(time.Second))
	digits, _ := seconds.FloatPrec()
	return seconds.FloatString(digits)
}
