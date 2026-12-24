package valhalla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var _ planner.DrivingStopResolver = (*Client)(nil)

// ResolveDrivingStop correlates a mapped way using the same car location
// options as Route. A nearby way cannot identify a parking node or relation.
// The planner checks feature eligibility, drift, access and the actual
// arrival/departure ways separately. Correlation grants no permission.
func (c *Client) ResolveDrivingStop(ctx context.Context, pos planner.StoppingPosition) (*planner.DrivingStop, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if pos.Feature.OSMType != "w" || pos.Feature.OSMID <= 0 {
		return nil, nil
	}
	raw, err := c.post(ctx, c.locateURL, locateRequest{
		Locations: []location{{Lat: pos.At.Latitude, Lon: pos.At.Longitude}},
		Costing:   costingCar,
	})
	if err != nil {
		return nil, err
	}
	return drivingStop(raw, pos)
}

func drivingStop(raw []byte, pos planner.StoppingPosition) (*planner.DrivingStop, error) {
	// Valhalla 3.9.1 src/tyr/locate_serializer.cc writes coordinates
	// at six decimals and way_id as an integer in the nonverbose response.
	var results []struct {
		Lat   *float64        `json:"input_lat"`
		Lon   *float64        `json:"input_lon"`
		Edges json.RawMessage `json:"edges"`
	}
	if err := json.Unmarshal(raw, &results); err != nil {
		return nil, fmt.Errorf("decoding stop location: %w", err)
	}
	if len(results) != 1 {
		return nil, errors.New("expected one stop location")
	}
	r := results[0]
	if r.Lat == nil || r.Lon == nil || *r.Lat != math.Round(pos.At.Latitude*shapePrecision)/shapePrecision || *r.Lon != math.Round(pos.At.Longitude*shapePrecision)/shapePrecision {
		return nil, errors.New("stop correlation did not echo the requested location")
	}
	// Explicit null means no road. A missing edges field is malformed.
	var edges []struct {
		ID  int64    `json:"way_id"`
		Lat *float64 `json:"correlated_lat"`
		Lon *float64 `json:"correlated_lon"`
	}
	if err := json.Unmarshal(r.Edges, &edges); err != nil {
		return nil, fmt.Errorf("decoding correlated stop edges: %w", err)
	}
	var at planner.Point
	ambiguous := false
	for i, e := range edges {
		if e.ID <= 0 || e.Lat == nil || e.Lon == nil || math.Abs(*e.Lat) > 90 || math.Abs(*e.Lon) > 180 {
			return nil, errors.New("incomplete or invalid car stop edge")
		}
		point := planner.Point{Latitude: *e.Lat, Longitude: *e.Lon}
		if e.ID != pos.Feature.OSMID || i > 0 && point != at {
			ambiguous = true
		}
		at = point
	}
	if len(edges) == 0 || ambiguous {
		return nil, nil
	}
	return &planner.DrivingStop{At: at, WayID: pos.Feature.OSMID}, nil
}
