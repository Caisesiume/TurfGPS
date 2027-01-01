package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Raw messages distinguish omission from an explicit null.
type recommendationPreferences struct {
	order, distance, gain, gradient json.RawMessage
}

func (p recommendationPreferences) apply(req *planner.Request) error {
	if p.order != nil {
		if err := json.Unmarshal(p.order, &req.AttributeOrder); err != nil {
			return err
		}
		if err := planner.ValidateAttributeOrder(req.AttributeOrder); err != nil {
			return err
		}
	}
	set := func(raw json.RawMessage, with func(float64) (planner.WalkingLimit, error)) error {
		if raw == nil {
			return nil
		}
		var value *float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		if value == nil {
			return errors.New("null walking limit")
		}
		// A negative number can round to -0 before the planner checks it.
		if *value == 0 && raw[0] == '-' {
			mantissa := raw
			if i := bytes.IndexAny(raw, "eE"); i >= 0 {
				mantissa = raw[:i]
			}
			if bytes.ContainsAny(mantissa, "123456789") {
				return errors.New("negative walking limit")
			}
		}
		limit, err := with(*value)
		if err != nil {
			return err
		}
		req.MaximumWalk = limit
		return nil
	}
	if err := set(p.distance, planner.NewWalkingLimit); err != nil {
		return err
	}
	if err := set(p.gain, req.MaximumWalk.WithMaximumGain); err != nil {
		return err
	}
	return set(p.gradient, req.MaximumWalk.WithMaximumGradient)
}

// RecommendationSession binds server-owned evidence and weights for a
// single search. The HTTP client supplies neither eligibility nor prices.
type RecommendationSession struct {
	Planner       *planner.Planner
	Choose        planner.SelectCandidates
	Evaluate      planner.EvaluatePromoted
	Ranking       planner.AttributeRanking
	Notices       planner.RecommendationView
	PrivateVisits bool // Enable verified private visit reports.
}

type OpenRecommendations func(context.Context, planner.Request) (RecommendationSession, error)

// WithRecommendations enables reports independently of /journeys.
// A deployment without an evidence provider must leave this unset.
func WithRecommendations(open OpenRecommendations) Option {
	return func(o *options) { o.recommendations = open }
}

// ErrOrderRequired lets a provider require an explicit player order.
var ErrOrderRequired = errors.New("attribute_order is required")

var errWarning = errors.New("stop reports cannot convey private route warnings")

func (s RecommendationSession) report(ctx context.Context, req planner.Request, header http.Header, reviews *reviewStore, bound planner.ReserveBound) ([]byte, string, error) {
	var out bytes.Buffer
	media := "application/json"
	features := requestedMapFeatures(header)
	view := s.Notices
	placed := len(req.PlacedStops)
	view.Show = recommendationReport(&out, header, placed)
	if acceptsReview(header) {
		view.Show = startReview(&out, placed, reviews, bound, features)
	}
	if s.allowsPrivateVisits(header, placed) {
		ordinary := view.Show
		view.Show = func(ctx context.Context, offers []planner.PresentedAlternative, notice string) error {
			// Both ordinary writers reject warnings before writing or storing a review.
			err := ordinary(ctx, offers, notice)
			if !errors.Is(err, errWarning) {
				return err
			}
			report, err := buildPrivateReport(ctx, offers, notice, features)
			if err != nil {
				return err
			}
			media = privateVisitsMedia
			// Editing a shared visit requires the measured walk for every capture.
			grouped := slices.ContainsFunc(offers[0].Stops, func(s planner.PresentedStop) bool { return len(s.ZoneIDs()) > 1 })
			if acceptsPrivateReview(header) && (!grouped || features.distances) {
				if z := planner.NewPrivateZoneReviewWithBound(offers[0], bound); z != nil && z.IsPrivate() {
					state := reviewState{routes: []*planner.ZoneReview{z}, notice: notice, privateGroup: grouped, facts: features.facts}
					if err := attachReview(ctx, reviews, state, wireReview{Routes: []bool{true}}, report); err != nil {
						return err
					}
					if report["review"] != nil {
						media = privateReviewMedia
					}
				}
			}
			return json.NewEncoder(&out).Encode(report)
		}
	}
	if err := s.Planner.PresentRankedRecommendations(ctx, req, s.Choose, s.Evaluate, s.Ranking, view); err != nil {
		return nil, "", err
	}
	return out.Bytes(), media, nil
}

func safeReport(out *bytes.Buffer) func(context.Context, []planner.PresentedAlternative, string) error {
	write := planner.WriteStopNotices(out)
	return func(ctx context.Context, offers []planner.PresentedAlternative, notice string) error {
		for _, offer := range offers {
			for _, leg := range offer.Journey.Legs {
				if leg.Warned || len(leg.Marked) > 0 {
					return errWarning
				}
			}
		}
		return write(ctx, offers, notice)
	}
}

// Require an explicit media range. Wildcards and ordinary JSON clients
// must continue to receive the location-free report.
func recommendationReport(out *bytes.Buffer, header http.Header, placed int) func(context.Context, []planner.PresentedAlternative, string) error {
	if explicitlyAccepts(header, routeMedia) {
		return mappedReport(out, placed, requestedMapFeatures(header))
	}
	return safeReport(out)
}

type mapFeatures struct {
	distances, facts bool
}

func requestedMapFeatures(h http.Header) mapFeatures {
	return mapFeatures{
		distances: explicitlyAccepts(h, walkDistanceMedia),
		facts:     explicitlyAccepts(h, "application/vnd.turfgps.zone-facts+json"),
	}
}

const walkDistanceMedia = "application/vnd.turfgps.walk-distance+json"
const routeMedia = "application/vnd.turfgps.route+json"

func explicitlyAccepts(header http.Header, media string) bool {
	for _, line := range header.Values("Accept") {
		// A quoted parameter can contain commas, so do not split it.
		if strings.ContainsRune(line, '"') {
			continue
		}
		for item := range strings.SplitSeq(line, ",") {
			if strings.EqualFold(strings.TrimSpace(item), media) {
				return true
			}
		}
	}
	return false
}

type recommendationLeg struct {
	Shape []wirePoint `json:"shape"`
}

type recommendationWalk struct {
	OutboundMetres float64     `json:"outbound_metres,omitempty"`
	ReturnMetres   float64     `json:"return_metres,omitempty"`
	Outbound       []wirePoint `json:"outbound"`
	Return         []wirePoint `json:"return"`
}

type zoneFacts struct {
	TakeoverPoints        int16  `json:"takeoverPoints"`
	PointsPerHour         int16  `json:"pointsPerHour"`
	TypeID                *int16 `json:"typeId,omitempty"`
	AdditionalTimeSeconds string `json:"additionalTimeSeconds,omitempty"`
}

func encodeZoneFacts(z planner.MapZone) *zoneFacts {
	f, ok := z.ReviewFacts()
	if !ok {
		return nil
	}
	out := &zoneFacts{TakeoverPoints: f.TakeoverPoints, PointsPerHour: f.PointsPerHour, TypeID: f.TypeID}
	if f.AdditionalTime != nil {
		// Match planner.journeySeconds without rounding through float64.
		seconds := big.NewRat(int64(*f.AdditionalTime), int64(time.Second))
		digits, _ := seconds.FloatPrec()
		out.AdditionalTimeSeconds = seconds.FloatString(digits)
	}
	return out
}

type recommendationZone struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	wirePoint
	Stop  wirePoint           `json:"stop"`
	Walk  *recommendationWalk `json:"walk,omitempty"`
	Facts *zoneFacts          `json:"facts,omitempty"`
}

type recommendationMap struct {
	Locations         []wirePoint          `json:"locations,omitempty"`
	PlacedStopIndices []int                `json:"placed_stop_indices,omitempty"`
	Legs              []recommendationLeg  `json:"legs"`
	Zones             []recommendationZone `json:"zones"`
	PrivateAccess     *privateAccess       `json:"private_access,omitempty"`
}

var errRouteMap = errors.New("incomplete recommendation map")

func validMapPoint(p planner.Point) bool {
	return p.Latitude >= -90 && p.Latitude <= 90 && p.Longitude >= -180 && p.Longitude <= 180
}

func encodeRecommendationMap(j planner.Journey, zones []planner.MapZone, placed int, features mapFeatures) (*recommendationMap, error) {
	if len(j.Legs) == 0 || len(j.Legs)+1 != len(j.Locations) {
		return nil, errRouteMap
	}
	m := recommendationMap{Legs: make([]recommendationLeg, len(j.Legs)), Zones: make([]recommendationZone, len(zones))}
	if placed > 0 {
		// Use the checked visit roles, even when a waypoint or zone shares a point.
		for i := range j.Locations {
			if j.LocationEnd(i).UserStop {
				m.PlacedStopIndices = append(m.PlacedStopIndices, i)
			}
		}
		if len(m.PlacedStopIndices) != placed {
			return nil, errRouteMap
		}
		m.Locations = encodePoints(j.Locations)
	}
	for i, leg := range j.Legs {
		if len(leg.Shape) < 2 {
			return nil, errRouteMap
		}
		for _, p := range leg.Shape {
			if !validMapPoint(p) {
				return nil, errRouteMap
			}
		}
		m.Legs[i].Shape = encodePoints(leg.Shape)
	}
	for i, z := range zones {
		zone, err := encodeRecommendationZone(z)
		if err != nil {
			return nil, err
		}
		if features.facts {
			zone.Facts = encodeZoneFacts(z)
		}
		if features.distances && zone.Walk != nil {
			if metres, ok := z.OutboundMetres(); ok {
				// Checked returns retrace every outbound span, including mapped joins.
				zone.Walk.OutboundMetres, zone.Walk.ReturnMetres = metres, metres
			}
		}
		m.Zones[i] = zone
	}
	return &m, nil
}

func encodeRecommendationZone(z planner.MapZone) (recommendationZone, error) {
	if z.ID <= 0 || strings.TrimSpace(z.Name) == "" || !validMapPoint(z.Point) || !validMapPoint(z.Stop) {
		return recommendationZone{}, errRouteMap
	}
	zone := recommendationZone{ID: z.ID, Name: z.Name, wirePoint: wirePoint(z.Point), Stop: wirePoint(z.Stop)}
	if out, back := z.Walk(); out != nil {
		zone.Walk = &recommendationWalk{Outbound: encodePoints(out), Return: encodePoints(back)}
	}
	return zone, nil
}

// Run the same whole-report private-access check and notice writer before
// attaching geometry. Keep every notice field, including exact time strings.
func mappedReport(out *bytes.Buffer, placed int, features mapFeatures) func(context.Context, []planner.PresentedAlternative, string) error {
	return func(ctx context.Context, offers []planner.PresentedAlternative, notice string) error {
		report, err := buildMappedReport(ctx, offers, notice, placed, features)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(report)
	}
}

func buildMappedReport(ctx context.Context, offers []planner.PresentedAlternative, notice string, placed int, features mapFeatures) (map[string]any, error) {
	var plain bytes.Buffer
	if err := safeReport(&plain)(ctx, offers, notice); err != nil {
		return nil, err
	}
	return attachMaps(ctx, &plain, offers, placed, features, nil)
}

func attachMaps(ctx context.Context, plain *bytes.Buffer, offers []planner.PresentedAlternative, placed int, features mapFeatures, access *privateAccess) (map[string]any, error) {
	var report map[string]any
	dec := json.NewDecoder(plain)
	dec.UseNumber()
	if err := dec.Decode(&report); err != nil {
		return nil, err
	}
	info, ok := report["routeInfo"].([]any)
	if !ok || len(info) != len(offers) {
		return nil, errRouteMap
	}
	for i, offer := range offers {
		zones, err := offer.MapZones()
		if err != nil {
			return nil, err
		}
		route, ok := info[i].(map[string]any)
		if !ok {
			return nil, errRouteMap
		}
		m, err := encodeRecommendationMap(offer.Journey, zones, placed, features)
		if err != nil {
			return nil, err
		}
		m.PrivateAccess = access
		route["map"] = m
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return report, nil
}

func recommendations(open OpenRecommendations, timeout time.Duration, reviews *reviewStore, bound planner.ReserveBound) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		const unavailable = "recommendations are unavailable"
		if timeout <= 0 {
			http.Error(w, unavailable, http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		// Keep the read deadline until net/http finishes draining unread
		// request bytes, including on an early media-type refusal.
		_ = http.NewResponseController(w).SetReadDeadline(deadline)
		if open == nil {
			http.Error(w, unavailable, http.StatusServiceUnavailable)
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			http.Error(w, "expected a JSON journey", http.StatusUnsupportedMediaType)
			return
		}
		req, ok := readJourneyRequest(w, r, true)
		if !ok {
			return
		}
		if ctx.Err() != nil {
			http.Error(w, "recommendation request expired", http.StatusGatewayTimeout)
			return
		}
		session, err := open(ctx, req)
		if errors.Is(err, ErrOrderRequired) {
			http.Error(w, ErrOrderRequired.Error(), http.StatusBadRequest)
			return
		}
		var body []byte
		ready := err == nil && session.Planner != nil && session.Evaluate != nil && session.Ranking.Valid()
		if ready && ctx.Err() == nil {
			body, media, err = session.report(ctx, req, r.Header, reviews, bound)
		}
		switch {
		case ctx.Err() != nil:
			http.Error(w, "recommendation request expired", http.StatusGatewayTimeout)
		case !ready || errors.Is(err, planner.ErrNoZoneCopy) || errors.Is(err, planner.ErrZoneCopyUnreadable) || errors.Is(err, planner.ErrNoEndTolerance):
			http.Error(w, unavailable, http.StatusServiceUnavailable)
		case errors.Is(err, planner.ErrPlacement) || errors.Is(err, planner.ErrNotACoordinate) || errors.Is(err, planner.ErrReturnToOrigin):
			http.Error(w, "invalid journey", http.StatusBadRequest)
		case errors.Is(err, errWarning):
			http.Error(w, "a route requires private access review", http.StatusUnprocessableEntity)
		case err != nil || len(body) == 0:
			http.Error(w, "could not prepare recommendations", http.StatusBadGateway)
		default:
			w.Header().Set("Content-Type", media)
			_, _ = w.Write(body)
		}
	}
}
