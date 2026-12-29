package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// A draft point is neither a placement nor a request to route. Only a
// verified lookup may return false, and it clears no independent warning.
func stoppingNotice(plans *planner.Planner, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		const unavailable = "stopping notice unavailable"
		if timeout <= 0 {
			http.Error(w, unavailable, http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetReadDeadline(deadline)
		if plans == nil {
			http.Error(w, unavailable, http.StatusServiceUnavailable)
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
			return
		}
		const invalid = "invalid stopping notice request"
		if r.URL.RawQuery != "" {
			http.Error(w, invalid, http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxJourneyRequestBytes))
		var tooLarge *http.MaxBytesError
		var location wireLocation
		switch {
		case ctx.Err() != nil || errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
			http.Error(w, unavailable, http.StatusGatewayTimeout)
			return
		case errors.As(err, &tooLarge):
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		case err != nil || json.Unmarshal(data, &location) != nil:
			http.Error(w, invalid, http.StatusBadRequest)
			return
		}
		at, ok := location.point()
		if !ok || !validMapPoint(at) {
			http.Error(w, invalid, http.StatusBadRequest)
			return
		}
		uncertain, err := plans.StoppingNotice(ctx, at)
		switch {
		case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, os.ErrDeadlineExceeded):
			http.Error(w, unavailable, http.StatusGatewayTimeout)
		case err != nil:
			http.Error(w, unavailable, http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Uncertain bool `json:"uncertain"`
			}{uncertain})
		}
	}
}
