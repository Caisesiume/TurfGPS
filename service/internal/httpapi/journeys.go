package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// THE WIRE SHAPE BELOW IS PROVISIONAL (#1). No document defines the journey
// API's route or payload: `Architecture.md § The call budget` draws the request
// as origin, destination and budget and fixes no form. The request names an
// origin, a destination, optional ordered intermediate destinations (#2) and
// the user's additional-time limit in seconds (#41, #58). The response names
// each leg's warnings and marked stretches (#271).
//
// A JOURNEY WITH A WARNED LEG IS ANSWERED, NOT REFUSED (#271, `RD-067`). Where
// nothing avoids a marking between two locations the user entered, the
// planner produces the leg warned, and it is answered 200 with the journey; a
// journey it still refuses is the 502 below.
//
// Locations are coordinates. Search, pins and zone names (`DESIGN.md
// § Locations`) resolve to one before planning, through the `Geocoder` port,
// which is not built.

// maxJourneyRequestBytes bounds a planning request's body. The payload is a
// coordinate per required location, a few hundred bytes for the journeys
// `SPECIFICATION.md § Primary use case` describes; the bound only stops a client
// holding a handler on an arbitrarily long body, so it is set well above the
// payload — it admits hundreds of intermediate destinations — and
// carries no meaning beyond that. No document caps how many intermediate
// destinations a journey may name, and this is not that cap.
const maxJourneyRequestBytes = 16 << 10

type wirePoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type journeyRequest struct {
	// Pointers, so that an absent location is told apart from the coordinate
	// (0, 0), which is a real place in the Gulf of Guinea.
	Origin *wireLocation

	// Intermediates are the intermediate destinations in the order the user
	// entered them, which is the order they are visited in (`FR-003`). Absent,
	// null and empty all name none. A null element lacks both axes.
	Intermediates []*wireLocation

	PlacedStops []wirePlacement

	Destination *wireLocation

	// RawMessage keeps the original number and distinguishes it from a
	// quoted string. Absent and null both leave the pointer nil.
	AdditionalTimeSeconds *json.RawMessage

	preferences *recommendationPreferences
}

// wireLocation is a location as a request names it. Its axes are pointers for
// the same reason: an absent or null latitude or longitude would otherwise
// decode as 0 and be planned from, a coordinate nobody entered.
type wireLocation struct {
	Latitude  *float64
	Longitude *float64
}

func (r *journeyRequest) UnmarshalJSON(data []byte) error {
	fields := map[string]any{
		"origin":                  &r.Origin,
		"intermediates":           &r.Intermediates,
		"placed_stops":            &r.PlacedStops,
		"destination":             &r.Destination,
		"additional_time_seconds": &r.AdditionalTimeSeconds,
	}
	if p := r.preferences; p != nil {
		fields["attribute_order"] = &p.order
		fields["max_walk_metres"] = &p.distance
		fields["max_gain_metres"] = &p.gain
		fields["max_gradient"] = &p.gradient
	}
	return decodeJourneyObject(data, fields)
}

// After counts earlier intermediate destinations, with zero meaning
// after the origin. No candidate ID, zone or claimed access class is
// accepted as evidence that the driver placed this stop.
type wirePlacement struct {
	After                 *int
	At, AccessConfirmedAt *wireLocation
}

func (s *wirePlacement) UnmarshalJSON(data []byte) error {
	return decodeJourneyObject(data, map[string]any{
		"after":               &s.After,
		"at":                  &s.At,
		"access_confirmed_at": &s.AccessConfirmedAt,
	})
}

func (l *wireLocation) UnmarshalJSON(data []byte) error {
	return decodeJourneyObject(data, map[string]any{
		"latitude":  &l.Latitude,
		"longitude": &l.Longitude,
	})
}

// encoding/json normally folds case and lets later fields overwrite earlier
// ones. Consume each exact field name once, after decoding JSON escapes.
func decodeJourneyObject(data []byte, fields map[string]any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	open, err := dec.Token()
	if err != nil || open != json.Delim('{') {
		return errors.New("expected a journey request object")
	}

	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || fields[key] == nil {
			return errors.New("unknown or duplicate journey request field")
		}
		if err := dec.Decode(fields[key]); err != nil {
			return err
		}
		delete(fields, key)
	}

	_, err = dec.Token()
	return err
}

// point returns the location as a planner point, and false when it lacks an
// axis.
func (l *wireLocation) point() (planner.Point, bool) {
	if l == nil || l.Latitude == nil || l.Longitude == nil {
		return planner.Point{}, false
	}

	return planner.Point{Latitude: *l.Latitude, Longitude: *l.Longitude}, true
}

type journeyResponse struct {
	PlacedStopIndices []int       `json:"placed_stop_indices,omitempty"`
	ZoneDataStale     bool        `json:"zone_data_stale"`
	Locations         []wirePoint `json:"locations"`
	Legs              []wireLeg   `json:"legs"`
}

// wireLeg is a leg of the journey. warned is always written, so a client
// reading the shape is never left to infer from an absent field that the leg
// is an ordinary road (#271, `FR-129`); marked names each marked stretch of a
// warned leg on the shape (`FR-131`), and is absent from a leg not warned.
//
// NO CLIENT READS IT YET. Showing the warned leg, its warning and the
// confirmation is the frontend story's (`FR-132` to `FR-134`); until it lands,
// a client must show a journey holding a warned leg as not planned.
type wireLeg struct {
	Shape  []wirePoint  `json:"shape"`
	Warned bool         `json:"warned"`
	Marked []wireMarked `json:"marked,omitempty"`
}

// wireMarked is one marked stretch of a warned leg: the feature, "way" or
// "barrier" with its OpenStreetMap type and id, and the stretch as indices
// into the leg's shape, from and to both included. A barrier carries the
// point the leg passes it at as well.
type wireMarked struct {
	Kind    string     `json:"kind"`
	OSMType string     `json:"osm_type"`
	OSMID   int64      `json:"osm_id"`
	From    int        `json:"from"`
	To      int        `json:"to"`
	At      *wirePoint `json:"at,omitempty"`
}

// errPlanTimedOut is the cause a plan's own deadline is given, so that the
// refusal it earns is told apart from a routing call that timed out on its own
// account or a client that went away.
var errPlanTimedOut = errors.New("the plan outlived its deadline")

// planJourney answers `POST /journeys`: it plans the journey the request names
// and returns it.
//
// NOTHING HERE LOGS A REQUEST OR AN ERROR, for the reason `NewHandler` gives
// and one more: the request carries the user's origin, which is frequently
// their home (`Architecture.md § Personal data`), and a routing error may
// quote it. Each failure is answered with a status and a fixed message, never
// the error.
//
// One refusal is logged, by its fields alone: a leg whose end the provider
// placed beyond the end tolerance (#250). The deployment measures the
// tolerance's value from those refusals (`DEPLOYMENT.md`), and nothing else
// would surface them. The line names the leg, the end, its distance from its
// location and the tolerance, read off planner.EndBeyondToleranceError, which
// holds no location; it never writes the error's text, the request, or a
// coordinate.
//
// A positive timeout bounds the whole of it, as WithPlanTimeout describes. The
// deadline is taken before the body is read, not after: the server's write
// budget is already running by then, and a deadline started after a slow body
// would be measured from a later instant than the budget it protects.
func planJourney(plans *planner.Planner, timeout time.Duration, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if plans == nil {
			http.Error(w, "journey planning is unavailable: no routing provider is configured", http.StatusServiceUnavailable)

			return
		}

		ctx := r.Context()

		if timeout > 0 {
			var cancel context.CancelFunc

			ctx, cancel = context.WithTimeoutCause(ctx, timeout, errPlanTimedOut)
			defer cancel()
		}

		req, ok := decodeJourneyRequest(w, r)
		if !ok {
			return
		}

		journey, err := plans.Plan(ctx, req)

		var beyond *planner.EndBeyondToleranceError

		switch {
		case errors.Is(err, planner.ErrPlacement):
			http.Error(w, planner.ErrPlacement.Error(), http.StatusBadRequest)
			return
		case errors.Is(err, planner.ErrNotACoordinate):
			http.Error(w, "a location is not a coordinate", http.StatusBadRequest)

			return
		// `FR-012`'s refusal (#5): the request is refused on what it names, as
		// one with no destination is (`FR-005`).
		case errors.Is(err, planner.ErrReturnToOrigin):
			http.Error(w, "no journey is planned: a journey ending at its origin names an intermediate destination other than the origin", http.StatusBadRequest)

			return
		// `FR-033`'s refusal (#33), answered as unavailability: the request is
		// sound and the service holds no zone data to plan it from. What a user
		// is shown of it has no source yet; this message is the wire's.
		case errors.Is(err, planner.ErrNoZoneCopy):
			http.Error(w, "no journey is planned: the service holds no local copy of the zone set", http.StatusServiceUnavailable)

			return
		case errors.Is(err, planner.ErrZoneCopyUnreadable):
			http.Error(w, "no journey is planned: the local copy of the zone set could not be read", http.StatusServiceUnavailable)

			return
		// An unset end tolerance is the deployment's, as no routing provider
		// is: no leg is served until it is configured (#250), whatever the
		// request names.
		case errors.Is(err, planner.ErrNoEndTolerance):
			http.Error(w, "no journey is planned: no end tolerance is configured", http.StatusServiceUnavailable)

			return
		case errors.As(err, &beyond):
			log.Warn("a leg was refused: the routing provider placed its end beyond the end tolerance",
				"leg", beyond.Leg, "end", beyond.End,
				"distance_metres", beyond.DistanceMetres, "tolerance_metres", beyond.ToleranceMetres)
			http.Error(w, "the journey could not be routed", http.StatusBadGateway)

			return
		case err != nil && errors.Is(context.Cause(ctx), errPlanTimedOut):
			http.Error(w, "the journey could not be routed within the time a plan is allowed", http.StatusGatewayTimeout)

			return
		case err != nil:
			http.Error(w, "the journey could not be routed", http.StatusBadGateway)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(encodeJourney(journey))
	}
}

// decodeJourneyRequest reads the request body, answering the request itself and
// returning false when a location is incomplete or the user has not supplied
// a positive additional-time limit.
//
// An unknown field is refused rather than ignored. A client that sends one is
// asking for something this shape cannot express — or naming intermediate
// destinations under another name — and planning the journey without it would
// answer a question it did not ask.
func decodeJourneyRequest(w http.ResponseWriter, r *http.Request) (planner.Request, bool) {
	return readJourneyRequest(w, r, false)
}

func readJourneyRequest(w http.ResponseWriter, r *http.Request, forRecommendations bool) (planner.Request, bool) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJourneyRequestBytes))

	var body journeyRequest
	if forRecommendations {
		body.preferences = &recommendationPreferences{}
	}

	if err := dec.Decode(&body); err != nil {
		if forRecommendations && errors.Is(err, os.ErrDeadlineExceeded) {
			http.Error(w, "journey upload timed out", http.StatusRequestTimeout)
			return planner.Request{}, false
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "the request body is too large", http.StatusRequestEntityTooLarge)

			return planner.Request{}, false
		}

		http.Error(w, "the request body is not a journey request", http.StatusBadRequest)

		return planner.Request{}, false
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if forRecommendations && errors.Is(err, os.ErrDeadlineExceeded) {
			http.Error(w, "journey upload timed out", http.StatusRequestTimeout)
			return planner.Request{}, false
		}
		http.Error(w, "the request body holds more than one journey request", http.StatusBadRequest)

		return planner.Request{}, false
	}

	if body.Origin == nil || body.Destination == nil {
		http.Error(w, "a journey request names an origin and a destination", http.StatusBadRequest)

		return planner.Request{}, false
	}

	origin, hasOrigin := body.Origin.point()
	destination, hasDestination := body.Destination.point()
	intermediates := make([]planner.Point, len(body.Intermediates))
	hasIntermediates := true

	for i := range body.Intermediates {
		var ok bool

		intermediates[i], ok = body.Intermediates[i].point()
		hasIntermediates = hasIntermediates && ok
	}

	if !hasOrigin || !hasDestination || !hasIntermediates {
		http.Error(w, "a location names a latitude and a longitude", http.StatusBadRequest)

		return planner.Request{}, false
	}

	// Match planner.validPoint before a recommendation session opens.
	outOfRange := func(p planner.Point) bool {
		return p.Latitude < -90 || p.Latitude > 90 || p.Longitude < -180 || p.Longitude > 180
	}
	if outOfRange(origin) || outOfRange(destination) || slices.ContainsFunc(intermediates, outOfRange) {
		http.Error(w, "a location is not a coordinate", http.StatusBadRequest)
		return planner.Request{}, false
	}

	var placements []planner.PlacedStop
	for _, s := range body.PlacedStops {
		at, hasPoint := s.At.point()
		confirmed, hasConfirmation := s.AccessConfirmedAt.point()
		if s.After == nil || !hasPoint || !hasConfirmation {
			http.Error(w, planner.ErrPlacement.Error(), http.StatusBadRequest)
			return planner.Request{}, false
		}
		placements = append(placements, planner.PlacedStop{After: *s.After, At: at, AccessConfirmedAt: &confirmed})
	}

	if body.AdditionalTimeSeconds == nil {
		http.Error(w, "a journey request requires additional_time_seconds", http.StatusBadRequest)

		return planner.Request{}, false
	}

	limit, err := planner.ParseTimeLimit(string(*body.AdditionalTimeSeconds))
	if err != nil {
		http.Error(w, "additional_time_seconds must be a positive decimal number", http.StatusBadRequest)

		return planner.Request{}, false
	}

	req := planner.Request{
		Origin:              origin,
		Intermediates:       intermediates,
		PlacedStops:         placements,
		Destination:         destination,
		AdditionalTimeLimit: limit,
	}
	if body.preferences != nil {
		if err := body.preferences.apply(&req); err != nil {
			http.Error(w, "invalid recommendation preferences", http.StatusBadRequest)
			return planner.Request{}, false
		}
	}
	return req, true
}

func encodeJourney(j planner.Journey) journeyResponse {
	out := journeyResponse{ZoneDataStale: j.ZoneDataStale, Locations: encodePoints(j.Locations), Legs: make([]wireLeg, len(j.Legs))}
	for i := range j.Locations {
		if j.LocationEnd(i).UserStop {
			out.PlacedStopIndices = append(out.PlacedStopIndices, i)
		}
	}

	for i, leg := range j.Legs {
		out.Legs[i] = wireLeg{Shape: encodePoints(leg.Shape), Warned: leg.Warned}

		for _, m := range leg.Marked {
			w := wireMarked{Kind: m.Kind, OSMType: m.OSMType, OSMID: m.OSMID, From: m.From, To: m.To}
			if m.Kind == "barrier" {
				at := wirePoint(m.At)
				w.At = &at
			}

			out.Legs[i].Marked = append(out.Legs[i].Marked, w)
		}
	}

	return out
}

func encodePoints(points []planner.Point) []wirePoint {
	out := make([]wirePoint, len(points))

	for i, p := range points {
		out[i] = wirePoint(p)
	}

	return out
}
