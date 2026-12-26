package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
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
	Planner  *planner.Planner
	Choose   planner.SelectCandidates
	Evaluate planner.EvaluatePromoted
	Ranking  planner.AttributeRanking
	Notices  planner.RecommendationView
}

type OpenRecommendations func(context.Context, planner.Request) (RecommendationSession, error)

// WithRecommendations enables read-only reports independently of /journeys.
// A deployment without an evidence provider must leave this unset.
func WithRecommendations(open OpenRecommendations) Option {
	return func(o *options) { o.recommendations = open }
}

// ErrOrderRequired lets a provider require an explicit player order.
var ErrOrderRequired = errors.New("attribute_order is required")

// ErrSelectionUnavailable refuses a report when its candidate set requires a
// selection policy that the service cannot supply.
var ErrSelectionUnavailable = errors.New("candidate selection unavailable")

var errWarning = errors.New("stop reports cannot convey private route warnings")

func (s RecommendationSession) report(ctx context.Context, req planner.Request) ([]byte, error) {
	var out bytes.Buffer
	view := s.Notices
	view.Show = safeReport(&out)
	if err := s.Planner.PresentRankedRecommendations(ctx, req, s.Choose, s.Evaluate, s.Ranking, view); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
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

func recommendations(open OpenRecommendations, timeout time.Duration) http.HandlerFunc {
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
			body, err = session.report(ctx, req)
		}
		switch {
		case ctx.Err() != nil:
			http.Error(w, "recommendation request expired", http.StatusGatewayTimeout)
		case !ready || errors.Is(err, ErrSelectionUnavailable) || errors.Is(err, planner.ErrNoZoneCopy) || errors.Is(err, planner.ErrZoneCopyUnreadable) || errors.Is(err, planner.ErrNoEndTolerance):
			http.Error(w, unavailable, http.StatusServiceUnavailable)
		case errors.Is(err, planner.ErrPlacement) || errors.Is(err, planner.ErrNotACoordinate) || errors.Is(err, planner.ErrReturnToOrigin):
			http.Error(w, "invalid journey", http.StatusBadRequest)
		case errors.Is(err, errWarning):
			http.Error(w, "a route requires private access review", http.StatusUnprocessableEntity)
		case err != nil || len(body) == 0:
			http.Error(w, "could not prepare recommendations", http.StatusBadGateway)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		}
	}
}
