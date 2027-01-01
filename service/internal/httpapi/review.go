package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func acceptsReview(h http.Header) bool {
	return explicitlyAccepts(h, routeMedia) && explicitlyAccepts(h, "application/vnd.turfgps.review+json")
}

type wireReview struct {
	Token     string       `json:"token"`
	Revision  int          `json:"revision"`
	Routes    []bool       `json:"routes"`
	Removed   int32        `json:"removed"`
	Suggested int32        `json:"suggested"`
	CanUndo   bool         `json:"canUndo"`
	Reserve   *wireReserve `json:"reserve,omitempty"`
}

type wireReserve struct {
	Zone                 recommendationZone `json:"zone"`
	CoordinateBorderline bool               `json:"coordinateBorderline"`
	StoppingUnverified   bool               `json:"stoppingUnverified"`
	UpperBoundSeconds    string             `json:"upperBoundSeconds"`
	RequiresWalk         *bool              `json:"requiresWalk,omitempty"`
	PrivateVisit         *privateVisit      `json:"privateVisit,omitempty"`
}

func (r *wireReserve) bindPrivateWalk(required bool) error {
	walk := r.Zone.Walk
	if required != (walk != nil) || walk != nil && (len(walk.Outbound) < 2 || len(walk.Return) < 2) {
		return errRouteMap
	}
	r.RequiresWalk = &required
	return nil
}

// Validate every mapped route before retaining any of them. Unsupported
// alternatives keep their indices but cannot be selected for editing.
func startReview(out *bytes.Buffer, placed int, store *reviewStore, bound planner.ReserveBound, features mapFeatures) func(context.Context, []planner.PresentedAlternative, string) error {
	return func(ctx context.Context, offers []planner.PresentedAlternative, notice string) error {
		report, err := buildMappedReport(ctx, offers, notice, placed, features)
		if err != nil {
			return err
		}
		state := reviewState{routes: make([]*planner.ZoneReview, len(offers)), notice: notice, placed: placed, facts: features.facts}
		meta := wireReview{Routes: make([]bool, len(offers))}
		supported := false
		for i, a := range offers {
			if err := ctx.Err(); err != nil {
				return err
			}
			if z := planner.NewZoneReviewWithBound(a, bound); z != nil {
				state.routes[i] = z
				meta.Routes[i] = true
				supported = true
			}
		}
		if supported {
			if err := attachReview(ctx, store, state, meta, report); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(report)
	}
}

// A full or disabled store leaves the verified report read-only.
func attachReview(ctx context.Context, store *reviewStore, state reviewState, meta wireReview, report map[string]any) error {
	token, err := store.start(ctx, state)
	if errors.Is(err, errReviewCapacity) || errors.Is(err, errReviewExpired) {
		return nil
	}
	if err != nil {
		return err
	}
	meta.Token = token
	report["review"] = meta
	return nil
}

type reviewRequest struct {
	token, action    string
	revision, route  int
	zone             int32
	reserve, private bool
	mapFeatures
}

func parseReview(data []byte) (reviewRequest, error) {
	q := reviewRequest{revision: -1, route: -1}
	fields := map[string]any{"token": &q.token, "revision": &q.revision, "route": &q.route, "action": &q.action, "zone": &q.zone}
	// The object decoder consumes exact keys once. Validate the entire
	// document as well so trailing data never reaches the store.
	if !json.Valid(data) || decodeJourneyObject(data, fields) != nil || q.revision < 0 || q.route < 0 || len(q.token) != 43 {
		return reviewRequest{}, planner.ErrReviewChange
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(q.token)
	if err != nil || len(raw) != 32 {
		return reviewRequest{}, planner.ErrReviewChange
	}
	_, zoneAbsent := fields["zone"]
	if q.action == "verify" && zoneAbsent && q.route == 0 {
		return q, nil
	}
	if ((q.action == "reject" || q.action == "accept") && q.zone > 0) || (q.action == "undo" && zoneAbsent) {
		return q, nil
	}
	return reviewRequest{}, planner.ErrReviewChange
}

func (q reviewRequest) allowsPrivate(state reviewState, selected *planner.ZoneReview) bool {
	if !q.private || state.privateGroup && !q.distances {
		return false
	}
	// A locally declined proposal never became part of the selection.
	if q.action == "accept" || selected.RequiresReserveMedia(q.action == "undo") {
		return q.distances && q.reserve
	}
	return true
}

func (q reviewRequest) apply(ctx context.Context, state reviewState) (reviewState, []byte, error) {
	if q.facts != state.facts || q.route >= len(state.routes) || state.routes[q.route] == nil {
		return reviewState{}, nil, planner.ErrReviewChange
	}
	selected := state.routes[q.route]
	private := selected.IsPrivate()
	if private && !q.allowsPrivate(state, selected) {
		return reviewState{}, nil, planner.ErrReviewChange
	}
	var next *planner.ZoneReview
	var offer planner.PresentedAlternative
	var err error
	if !private && !q.reserve && selected.RequiresReserveMedia(q.action == "undo") {
		return reviewState{}, nil, planner.ErrReviewChange
	}
	switch q.action {
	case "accept":
		if !q.reserve || state.disclosed != q.zone {
			return reviewState{}, nil, planner.ErrReviewChange
		}
		next, offer, err = selected.AcceptReserve(ctx, q.zone)
	case "undo":
		next, offer, err = selected.Undo(ctx)
	case "reject":
		next, offer, err = selected.Reject(ctx, q.zone)
	default:
		return reviewState{}, nil, planner.ErrReviewChange
	}
	if err != nil {
		return reviewState{}, nil, err
	}
	if next == nil || next.IsPrivate() != private {
		return reviewState{}, nil, planner.ErrReviewStale
	}
	var report map[string]any
	offers := []planner.PresentedAlternative{offer}
	if private {
		report, err = buildPrivateReport(ctx, offers, state.notice, q.mapFeatures)
	} else {
		report, err = buildMappedReport(ctx, offers, state.notice, state.placed, q.mapFeatures)
	}
	if err != nil {
		return reviewState{}, nil, err
	}
	// Even the last removal leaves an editable route for Undo.
	meta := wireReview{Token: q.token, Revision: q.revision + 1, Routes: []bool{true}}
	meta.Removed, meta.Suggested, meta.CanUndo = next.Change()
	state.disclosed = 0
	if q.reserve && (!private || q.distances) && q.action == "reject" && meta.Suggested == 0 {
		proposal, err := next.ReserveProposal(ctx)
		if err != nil {
			return reviewState{}, nil, err
		}
		if proposal != nil && (!private || proposal.PrivateVisit != nil) {
			zone, err := encodeRecommendationZone(proposal.Zone)
			if err != nil {
				return reviewState{}, nil, err
			}
			state.disclosed = zone.ID
			meta.Reserve = &wireReserve{Zone: zone, CoordinateBorderline: true, StoppingUnverified: true, UpperBoundSeconds: proposal.UpperBoundSeconds}
			if private {
				if err := meta.Reserve.bindPrivateWalk(proposal.RequiresWalk); err != nil {
					return reviewState{}, nil, err
				}
				visit, err := encodePrivateVisit(offer.Journey, *proposal.PrivateVisit, proposal.Zone.Stop)
				if err != nil {
					return reviewState{}, nil, err
				}
				visit.Zone = zone.ID
				meta.Reserve.PrivateVisit = &visit
			}
		}
	}
	report["review"] = meta
	state.routes = []*planner.ZoneReview{next}
	body, err := json.Marshal(report)
	return state, body, err
}

func reviewHandler(store *reviewStore, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if timeout <= 0 {
			http.Error(w, "review unavailable", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetReadDeadline(deadline)
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		if !acceptsReview(r.Header) || r.URL.RawQuery != "" {
			http.Error(w, "invalid review request", http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxJourneyRequestBytes))
		var tooLarge *http.MaxBytesError
		switch {
		case ctx.Err() != nil || errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
			http.Error(w, "review upload expired", http.StatusGatewayTimeout)
			return
		case errors.As(err, &tooLarge):
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		case err != nil:
			http.Error(w, "invalid review request", http.StatusBadRequest)
			return
		}
		q, err := parseReview(data)
		// Existing map clients validate the exact review key set.
		q.private = acceptsPrivateReview(r.Header)
		q.mapFeatures = requestedMapFeatures(r.Header)
		q.reserve = explicitlyAccepts(r.Header, "application/vnd.turfgps.reserve+json")
		var body []byte
		if err == nil && q.action == "verify" {
			if !q.private {
				err = planner.ErrReviewChange
			} else {
				err = store.verify(ctx, q)
			}
		} else if err == nil {
			body, err = store.update(ctx, q.token, q.revision, func(state reviewState) (reviewState, []byte, error) {
				next, data, err := q.apply(ctx, state)
				if err == nil && next.routes[0].IsPrivate() {
					media = privateReviewMedia
				}
				return next, data, err
			})
		}
		switch {
		case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, os.ErrDeadlineExceeded):
			http.Error(w, "review request expired", http.StatusGatewayTimeout)
		case errors.Is(err, errReviewConflict):
			http.Error(w, "review revision changed", http.StatusConflict)
		case errors.Is(err, errReviewExpired) || errors.Is(err, planner.ErrReviewStale):
			http.Error(w, "review expired; plan again", http.StatusGone)
		case errors.Is(err, planner.ErrReviewBudget):
			http.Error(w, "The stop could exceed the journey’s additional-time ceiling.", http.StatusUnprocessableEntity)
		case errors.Is(err, planner.ErrReviewChange):
			http.Error(w, "invalid review change", http.StatusBadRequest)
		case err != nil:
			http.Error(w, "could not verify review", http.StatusUnprocessableEntity)
		case q.action == "verify":
			w.Header().Set("Content-Type", privateReviewMedia)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Content-Type", media)
			_, _ = w.Write(body)
		}
	}
}
