package turf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
)

// ZoneBounds is one non-wrapping area in degrees, as in the Turf API index.
type ZoneBounds struct {
	SouthWest ZoneCorner `json:"southWest"`
	NorthEast ZoneCorner `json:"northEast"`
}

// ZoneCorner holds a latitude and longitude in degrees.
type ZoneCorner struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// ZoneRequestConfig has no defaults. Endpoint and MaxArea (the span product
// in square degrees) come from Architecture.md § Retrieving zones. MaxRequests
// is the caller's budget for one box, separate from the process rate limit.
type ZoneRequestConfig struct {
	Endpoint    string
	MaxArea     float64
	MaxRequests int
}

// Requests builds the complete set of zone POSTs or returns no requests.
// It sends nothing. Any future sender must use the process's limitedTransport.
func (c ZoneRequestConfig) Requests(ctx context.Context, box ZoneBounds) ([]*http.Request, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("parsing the zones endpoint: %w", err)
	}
	if err := addressesCurrentVersion(u); err != nil {
		return nil, fmt.Errorf("the zones endpoint: %w", err)
	}
	if u.Scheme != "https" || u.Hostname() == "" || u.EscapedPath() != "/"+APIVersion+"/zones" {
		return nil, errors.New("expected a resolved HTTPS zones endpoint")
	}
	if !(c.MaxArea > 0) || math.IsInf(c.MaxArea, 1) || c.MaxRequests <= 0 {
		return nil, errors.New("zone requests require a finite positive area limit and a positive request budget")
	}

	sw, ne := box.SouthWest, box.NorthEast
	if !(-90 <= sw.Latitude && sw.Latitude < ne.Latitude && ne.Latitude <= 90 &&
		-180 <= sw.Longitude && sw.Longitude < ne.Longitude && ne.Longitude <= 180) {
		return nil, errors.New("invalid or unordered zone bounds")
	}

	// Cut only along the longer axis to preserve precision at each seam.
	lat, lon := ne.Latitude-sw.Latitude, ne.Longitude-sw.Longitude
	start, end, width := &box.SouthWest.Longitude, &box.NorthEast.Longitude, lat
	if lat > lon {
		start, end, width = &box.SouthWest.Latitude, &box.NorthEast.Latitude, lon
	}
	stop := *end
	var requests []*http.Request
	for *start < stop {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(requests) == c.MaxRequests {
			return nil, errors.New("zone bounds exceed the request budget")
		}
		*end = zoneEdge(*start, stop, width, c.MaxArea)
		if *end == *start {
			return nil, errors.New("no representable zone span fits the area limit")
		}

		body, err := json.Marshal([]ZoneBounds{box})
		if err != nil {
			return nil, fmt.Errorf("encoding zone bounds: %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("building the zones request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "TurfGPS")
		requests = append(requests, req)
		*start = *end
	}
	return requests, nil
}

// zoneEdge returns the furthest legal end coordinate. Adding a nominal
// span to a nonzero start can round up. Compare the differences of the
// actual float64 endpoints, which encoding/json round-trips unchanged.
func zoneEdge(start, end, width, limit float64) float64 {
	if (end-start)*width <= limit {
		return end
	}
	lo, hi := start, end
	for {
		mid := lo + (hi-lo)/2
		if mid == lo || mid == hi {
			return lo
		}
		if (mid-start)*width <= limit {
			lo = mid
		} else {
			hi = mid
		}
	}
}
