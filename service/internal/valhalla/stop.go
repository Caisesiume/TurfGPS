package valhalla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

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
	if stopWayID(pos) <= 0 {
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

// Discovery supplies the shared road for a checked parking node. Locate
// can confirm that road and point, but cannot prove OSM node membership.
func stopWayID(pos planner.StoppingPosition) int64 {
	f := pos.Feature
	if f.OSMType == "w" {
		return f.OSMID
	}
	if f.OSMType == "n" && f.OSMID > 0 && f.Kind == planner.MappedParking &&
		f.SiteChecked && !f.NamedByMarkedSite && f.Restriction == planner.NoRestrictionRecorded {
		return pos.DrivingWayID
	}
	return 0
}

// encoding/json normally overwrites repeated keys. An earlier null or
// conflicting value must invalidate the entire correlation instead, even
// when the repeated key uses case folding or a JSON escape.
type uniqueField[T any] struct {
	seen  bool
	value T
}

func (f *uniqueField[T]) UnmarshalJSON(raw []byte) error {
	if f.seen {
		return errors.New("duplicate routing evidence field")
	}
	f.seen = true
	return json.Unmarshal(raw, &f.value)
}

type correlatedEdge struct {
	ID  uniqueField[int64]    `json:"way_id"`
	Lat uniqueField[*float64] `json:"correlated_lat"`
	Lon uniqueField[*float64] `json:"correlated_lon"`
}

func drivingStop(raw []byte, pos planner.StoppingPosition) (*planner.DrivingStop, error) {
	// Valhalla 3.9.1 src/tyr/locate_serializer.cc writes coordinates
	// at six decimals and way_id as an integer in the nonverbose response.
	var results []struct {
		Lat   uniqueField[*float64]         `json:"input_lat"`
		Lon   uniqueField[*float64]         `json:"input_lon"`
		Edges uniqueField[[]correlatedEdge] `json:"edges"`
	}
	if err := json.Unmarshal(raw, &results); err != nil {
		return nil, fmt.Errorf("decoding stop location: %w", err)
	}
	if len(results) != 1 {
		return nil, errors.New("expected one stop location")
	}
	r := results[0]
	if r.Lat.value == nil || r.Lon.value == nil ||
		*r.Lat.value != locateEcho(pos.At.Latitude) ||
		*r.Lon.value != locateEcho(pos.At.Longitude) {
		return nil, errors.New("stop correlation did not echo the requested location")
	}
	// Explicit null means no road. A missing edges field is malformed.
	if !r.Edges.seen {
		return nil, errors.New("missing stop edges")
	}
	way := stopWayID(pos)
	var at planner.Point
	ambiguous := false
	for i, e := range r.Edges.value {
		lat, lon := e.Lat.value, e.Lon.value
		if e.ID.value <= 0 || lat == nil || lon == nil || math.Abs(*lat) > 90 || math.Abs(*lon) > 180 {
			return nil, errors.New("incomplete or invalid car stop edge")
		}
		point := planner.Point{Latitude: *lat, Longitude: *lon}
		if e.ID.value != way || i > 0 && point != at {
			ambiguous = true
		}
		at = point
	}
	if len(r.Edges.value) == 0 || ambiguous {
		return nil, nil
	}
	if pos.Feature.OSMType == "n" && at != pos.At {
		return nil, nil
	}
	return &planner.DrivingStop{At: at, WayID: way}, nil
}

// Valhalla 3.9.1 sets RapidJSON's maximum decimal places to six for
// locate (baldr/rapidjson_utils.h, internal/dtoa.h Prettify). Truncate
// the decimal digits, not a scaled float: 1.000001 * 1e6 can fall below
// the integer. Scientific notation at exponent -7 is preserved.
func locateEcho(coord float64) float64 {
	if math.Abs(coord) < 1e-7 {
		return 0
	}
	if math.Abs(coord) < 1e-6 {
		return coord
	}
	const places = 6
	decimal := strconv.FormatFloat(coord, 'f', -1, 64)
	dot := strings.IndexByte(decimal, '.')
	if dot < 0 || len(decimal) <= dot+1+places {
		return coord
	}
	truncated, _ := strconv.ParseFloat(decimal[:dot+1+places], 64)
	return truncated
}
