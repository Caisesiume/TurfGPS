package planner

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestPrefixFallbackReplacementUndoRechecksWalk(t *testing.T) {
	b, checks := prefixFixture(t, "")
	for i := range b.road.Zones {
		b.road.Zones[i].Name = "Walk"
	}
	evaluate := CheckedPrefixRecommendations(checks, testTimings, nil, false)
	grouped, err := evaluate(t.Context(), b)
	if err != nil || len(grouped) != 1 || len(grouped[0].individuals) != 2 {
		t.Fatalf("expected a shared pair: %v", err)
	}
	// Both independent walks fit, but the pair needs another takeover.
	far := grouped[0].individuals[1].candidate.estimate.stop
	seconds := (far.Time + time.Second - 1) / time.Second
	if seconds*time.Second >= grouped[0].candidate.estimate.stop.Time {
		t.Fatal("fixture must require independent fallback")
	}
	req := Request{Origin: home, Destination: shops, AdditionalTimeLimit: testLimit(t, strconv.FormatInt(int64(seconds), 10))}
	b.planner.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{nil, b.road.Zones, nil}}
	engine := b.planner.routing.(walkEngine)
	changed := false
	router := walkEngine{engine, func(a, d Point) (PedestrianPath, error) {
		path, err := engine.path(a, d)
		// Same coordinates, distances and retrace, but a different mapped way.
		if changed && (a == far.path.site.Target || d == far.path.site.Target) {
			path.Edges[0].WayID++
		}
		return path, err
	}}
	b.planner.routing = struct {
		RouteOptions
		PedestrianRouter
	}{engine.RoutingProvider.(RouteOptions), router}
	var shown PresentedAlternative
	err = b.planner.PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) { return 1, nil }, RecommendationView{Show: func(_ context.Context, offers []PresentedAlternative, _ string) error {
		for _, a := range offers {
			if len(a.Stops) == 1 && slices.Equal(a.Stops[0].ZoneIDs(), []int32{1}) {
				shown = a
			}
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	review := startZoneReview(t, shown)
	if len(review.index.prefixes) != 1 {
		t.Fatal("missing shared offer behind fallback")
	}
	next, replacement, err := review.Reject(t.Context(), 1)
	if err != nil || len(replacement.Stops) != 1 || !slices.Equal(replacement.Stops[0].ZoneIDs(), []int32{2}) || replacement.JourneyTotal != far.Time {
		t.Fatalf("expected independent far walk: %v %v", replacement.Stops, err)
	}
	changed = true
	// The new walk still qualifies on its own. Only the original review is stale.
	fresh, err := evaluate(t.Context(), b)
	if err != nil || len(fresh) != 2 {
		t.Fatalf("expected two independent walks after the way changed: %v", err)
	}
	current := fresh[1].candidate.estimate.stop
	if current.Zone != far.Zone || current.Time != far.Time || current.path == nil ||
		slices.Equal(current.path.retraced, far.path.retraced) {
		t.Fatal("expected a different checked way at the same price")
	}
	if restored, report, err := next.Undo(t.Context()); !errors.Is(err, ErrReviewStale) || restored != nil || len(report.Stops) != 0 {
		t.Fatalf("Undo released a selection despite changed outgoing walk: %v", err)
	}
	changed = false
	_, restored, err := next.Undo(t.Context())
	if err != nil || len(restored.Stops) != 1 || restored.Stops[0].Stop != shown.Stops[0].Stop || restored.JourneyTotal != shown.JourneyTotal {
		t.Fatalf("original fallback not restored: %v %v", restored.Stops, err)
	}
}
