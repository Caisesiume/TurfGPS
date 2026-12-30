package main

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

type changedWalkMap struct {
	prefixMap
	barred bool
}

func (m *changedWalkMap) PedestrianWays(ctx context.Context, load planner.AccessLoad, ids []int64) (planner.PedestrianWayBatch, error) {
	batch, err := m.prefixMap.PedestrianWays(ctx, load, ids)
	if m.barred {
		batch.Ways[2].Tags["foot"] = "no"
	}
	return batch, err
}

// Synthetic provider fault injection. Production pins obstacle files per load.
// Hold the load and routed spans fixed to isolate replay from publication checks.
type changingClearance struct {
	planner.MappedWalkProvider
	afterGate planner.MappedWalkProvider
	blocked   bool
}

func (c *changingClearance) CheckWalkTerrain(ctx context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	v, err := c.MappedWalkProvider.CheckWalkTerrain(ctx, site, spans)
	if site.ZoneID == 7 && c.afterGate != nil {
		c.MappedWalkProvider, c.afterGate = c.afterGate, nil
	}
	if site.ZoneID == 8 && v.Barriers == planner.BarrierBetween {
		c.blocked = true
	}
	return v, err
}

type levelWalk struct{ reportWalks }

func (*levelWalk) CheckWalkTerrain(_ context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	v := planner.WalkTerrain{Site: site, Drivable: true, Connected: true, AreasClear: true,
		Structures: planner.StructuresClear, Barriers: planner.BarriersClear, KnownSurface: true, CompleteProfile: true}
	for _, span := range spans {
		height := 10.0
		grade := &planner.GroundGrade{Load: site.Load, Span: span, Source: "fixture", StartMetres: &height, EndMetres: &height}
		v.Samples = append(v.Samples, planner.WalkSample{Span: span, Ground: grade, Surface: "stone"})
	}
	return v, nil
}

func changedWalkHandler(t *testing.T, m *changedWalkMap, reserve bool) (http.Handler, *changingClearance, planner.MappedWalkProvider) {
	t.Helper()

	in := reportInputsWithMap(t, m)
	load, err := m.CurrentLoad(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	evidence := "stops-v3\t1\t" + clearSHA256 + "\n" +
		"7\t59.0001\t18\t1\t59\t18\tservice-walk\troadside\tfixture-7\n" +
		"8\t59.0002\t18\t1\t59\t18\tservice-walk\troadside\tfixture-8\n"
	if reserve {
		evidence += "measured-m\t24\tsurvey-8\nborderline\t1\t0\t24\tsurvey-8\tvisit-8\n"
	}
	pinLiveEvidence(t, env, "TURFGPS_STOP_EVIDENCE", evidence)
	stops, err := elevation.OpenStops(env["TURFGPS_STOP_EVIDENCE_FILE"], env["TURFGPS_STOP_EVIDENCE_SHA256"], load)
	if err != nil {
		t.Fatal(err)
	}
	obstacles := func(rows ...string) planner.MappedWalkProvider {
		pinObstacles(t, env, rows...)
		o, err := elevation.OpenObstacles(env[config.EnvObstaclesFile], env[config.EnvObstaclesSHA256], load)
		if err != nil {
			t.Fatal(err)
		}
		return o.CheckWalks(&levelWalk{})
	}
	clear := obstacles()
	walks := &changingClearance{MappedWalkProvider: clear}
	in.Walks, in.Between, in.CheckedPrefixes = walks, nil, true
	in.Checks.Excluded, in.Checks.Manoeuvre = stops.Excluded, stops.Manoeuvre
	in.Checks = in.Checks.WithCoordinateScreen(stops.Snapshot(), stops.Measurement, stops.CoordinateReview)
	open := openRecommendations(func(context.Context, planner.Request) (recommendationInputs, error) { return in, nil })
	bound, err := planner.NewReserveBound(time.Second, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewHandler(nil, httpapi.WithPlanTimeout(time.Second), httpapi.WithRecommendations(open),
		httpapi.WithReviewLifetime(time.Minute), httpapi.WithReserveBound(bound))
	canal := obstacles("barrier\tcanal\tPOLYGON ((17.999 59.00014,18.001 59.00014,18.001 59.00016,17.999 59.00016,17.999 59.00014))")
	return h, walks, canal
}

func TestReviewChangedWalk(t *testing.T) {
	for _, scenario := range []string{"replacement", "accepted", "retained"} {
		t.Run(scenario, func(t *testing.T) {
			m := &changedWalkMap{prefixMap: prefixMap{load: 1}}
			h, walks, canal := changedWalkHandler(t, m, scenario == "accepted")
			clear := walks.MappedWalkProvider
			post := reviewPost(t, h, 1, reserveMedia)
			search := prefixSearch
			if scenario == "replacement" {
				search = strings.Replace(search, "164", "80", 1)
			}
			first := post("/recommendations", search, 200)
			const path = "/recommendations/review"
			edit := func(rev int, action string, status int) liveReviewReport {
				t.Helper()
				return post(path, fmt.Sprintf(`{"token":%q,"revision":%d,"route":0,%s}`, first.Review.Token, rev, action), status)
			}
			next := edit(0, `"action":"reject","zone":7`, 200)
			if scenario == "accepted" {
				next = edit(1, `"action":"accept","zone":8`, 200)
			}
			zones := next.RouteInfo[0].Map.Zones
			if len(zones) != 1 || zones[0].ID != 8 || zones[0].Walk == nil || !next.Review.CanUndo ||
				(scenario == "replacement" && next.Review.Suggested != 8) || (scenario == "retained" && len(first.RouteInfo[0].Map.Zones) != 2) {
				t.Fatalf("expected Garden walk after %s, got %+v, suggestion %d", scenario, zones, next.Review.Suggested)
			}
			rev := next.Review.Revision
			const undo = `"action":"undo"`
			m.barred = true
			edit(rev, undo, http.StatusGone)
			m.barred = false
			// A canal crosses only Gate to Garden, beyond the near capture.
			if scenario == "retained" {
				// The outgoing Garden visit passes. Change clearance when Undo
				// restores Gate, before it replays the retained Garden walk.
				walks.afterGate = canal
			} else {
				walks.MappedWalkProvider = canal
			}
			edit(rev, undo, http.StatusGone)
			if !walks.blocked {
				t.Fatal("did not detect canal on Garden walk")
			}
			edit(rev, `"action":"reject","zone":8`, http.StatusGone)
			walks.MappedWalkProvider = clear
			restored := edit(rev, undo, 200)
			if restored.Review.Revision != rev+1 || restored.Review.CanUndo {
				t.Fatal("refusal consumed revision or undo")
			}
			if scenario == "accepted" {
				if len(restored.RouteInfo[0].Map.Zones) != 0 {
					t.Fatal("undo retained accepted walk")
				}
			} else if !reflect.DeepEqual(restored.RouteInfo, first.RouteInfo) {
				t.Fatal("undo changed original route")
			}
			edit(rev, undo, http.StatusConflict)
		})
	}
}
