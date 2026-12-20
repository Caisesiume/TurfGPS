package turf

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"testing"
)

// Synthetic limits exercise the configured relation without copying the
// published value from Architecture.md § Retrieving zones.
func zoneConfig() ZoneRequestConfig {
	return ZoneRequestConfig{
		Endpoint:    "https://example.test/" + APIVersion + "/zones",
		MaxArea:     0.03,
		MaxRequests: 8,
	}
}

// Inspect the JSON independently of the builder's field tags.
func postedBounds(t *testing.T, cfg ZoneRequestConfig, req *http.Request) ZoneBounds {
	t.Helper()
	defer func() { _ = req.Body.Close() }()
	if req.Method != http.MethodPost || req.URL.String() != cfg.Endpoint || req.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected zone request: %s %s %v", req.Method, req.URL, req.Header)
	}

	var areas []map[string]map[string]float64
	if err := json.NewDecoder(req.Body).Decode(&areas); err != nil || len(areas) != 1 {
		t.Fatalf("want one JSON area, got %v, error %v", areas, err)
	}
	corner := func(key string) ZoneCorner {
		p := areas[0][key]
		lat, okLat := p["latitude"]
		lon, okLon := p["longitude"]
		if !okLat || !okLon {
			t.Fatalf("missing coordinates for %s in %v", key, areas)
		}
		return ZoneCorner{lat, lon}
	}
	return ZoneBounds{corner("southWest"), corner("northEast")}
}

// #21 AC1. Even an exact multiple can need another strip when subtracting
// the serialized endpoints would round the nominal span up.
func TestZoneRequestsSplit(t *testing.T) {
	cfg := zoneConfig()
	for name, box := range map[string]ZoneBounds{
		"longitude":     {ZoneCorner{59, 18}, ZoneCorner{59.25, 18 + 4*cfg.MaxArea*3}},
		"latitude":      {ZoneCorner{-70, -120}, ZoneCorner{-70 + 4*cfg.MaxArea*3, -119.75}},
		"crossing zero": {ZoneCorner{-0.125, -6 * cfg.MaxArea}, ZoneCorner{0.125, 6 * cfg.MaxArea}},
		"just over":     {ZoneCorner{}, ZoneCorner{1, math.Nextafter(cfg.MaxArea, 1)}},
	} {
		t.Run(name, func(t *testing.T) {
			reqs, err := cfg.Requests(t.Context(), box)
			if err != nil {
				t.Fatal(err)
			}
			sw, ne := box.SouthWest, box.NorthEast
			area := (ne.Latitude - sw.Latitude) * (ne.Longitude - sw.Longitude)
			if len(reqs) < 2 || len(reqs) > int(math.Ceil(area/cfg.MaxArea))+1 {
				t.Fatalf("got %d requests for oversized box, want a split close to the area minimum", len(reqs))
			}
			next := sw
			for i, req := range reqs {
				tile := postedBounds(t, cfg, req)
				a, b := tile.SouthWest, tile.NorthEast
				if a != next || b.Latitude <= a.Latitude || b.Longitude <= a.Longitude || b.Latitude > ne.Latitude || b.Longitude > ne.Longitude {
					t.Fatalf("tile %d fails coverage from %v to %v: %v", i, next, ne, tile)
				}
				if product := (b.Latitude - a.Latitude) * (b.Longitude - a.Longitude); product > cfg.MaxArea {
					t.Fatalf("tile %d serialized product %g exceeds configured limit %g", i, product, cfg.MaxArea)
				}
				switch {
				case b.Latitude == ne.Latitude && a.Latitude == sw.Latitude:
					next.Longitude = b.Longitude
				case b.Longitude == ne.Longitude && a.Longitude == sw.Longitude:
					next.Latitude = b.Latitude
				default:
					t.Fatalf("tile %d leaves a gap: %v", i, tile)
				}
				if i == len(reqs)-1 && b != ne {
					t.Fatalf("coverage stops at %v, want %v", b, ne)
				}
			}
		})
	}
}

// #21 AC2. A per-axis implementation can pass the product check on every tile.
func TestZoneRequestsWhole(t *testing.T) {
	cfg := zoneConfig()
	for _, box := range []ZoneBounds{
		{ZoneCorner{}, ZoneCorner{cfg.MaxArea, 2 * cfg.MaxArea}},
		{ZoneCorner{}, ZoneCorner{cfg.MaxArea / 4, 2}},
		{ZoneCorner{}, ZoneCorner{2, cfg.MaxArea / 4}},
		{ZoneCorner{}, ZoneCorner{1, cfg.MaxArea}},
	} {
		reqs, err := cfg.Requests(t.Context(), box)
		if err != nil || len(reqs) != 1 {
			t.Fatalf("legal corridor got %d requests, want one (error %v)", len(reqs), err)
		}
		if got := postedBounds(t, cfg, reqs[0]); got != box {
			t.Fatalf("legal corridor changed from %v to %v", box, got)
		}
	}
}

func TestZoneRequestsRefusePartialResults(t *testing.T) {
	cfg := zoneConfig()
	box := ZoneBounds{ZoneCorner{}, ZoneCorner{1, cfg.MaxArea}}
	refuse := func(c ZoneRequestConfig, b ZoneBounds) {
		t.Helper()
		if reqs, err := c.Requests(t.Context(), b); err == nil || len(reqs) != 0 {
			t.Fatalf("got %d requests and error %v for %+v, %+v", len(reqs), err, c, b)
		}
	}
	for _, endpoint := range []string{"", "https://example.test/other/zones", cfg.Endpoint + "/all", cfg.Endpoint + "/%2e%2e/zones"} {
		bad := cfg
		bad.Endpoint = endpoint
		refuse(bad, box)
	}
	for _, limit := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		bad := cfg
		bad.MaxArea = limit
		refuse(bad, box)
	}
	for _, corner := range []ZoneCorner{{0, 1}, {1, -1}, {91, 1}, {1, 181}, {math.NaN(), 1}, {1, math.Inf(1)}} {
		refuse(cfg, ZoneBounds{ZoneCorner{}, corner})
	}

	refuse(cfg, ZoneBounds{ZoneCorner{-90, -180}, ZoneCorner{90, 180}})
	cfg.MaxArea /= 2
	cfg.MaxRequests = 2
	if reqs, err := cfg.Requests(t.Context(), box); err != nil || len(reqs) != 2 {
		t.Fatalf("halving the configured limit got %d requests, want exactly the budget of two (error %v)", len(reqs), err)
	}
	cfg.MaxRequests = 1
	refuse(cfg, box)
	cfg.MaxRequests = 0
	refuse(cfg, box)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if reqs, err := zoneConfig().Requests(ctx, box); !errors.Is(err, context.Canceled) || len(reqs) != 0 {
		t.Fatalf("cancelled construction returned %d requests and %v", len(reqs), err)
	}
}
