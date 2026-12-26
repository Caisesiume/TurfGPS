package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Keep /journeys independent when reports are unconfigured. Settings are
// operator-owned and read once. Never open a second pool or query it at startup.
func newLiveHandler(lookup config.LookupFunc, cfg *planning, plans *planner.Planner) (http.Handler, error) {
	var policy *planner.StoppingRoadPolicy
	if cfg != nil {
		policy = cfg.stopping
	}
	timing, err := config.LoadRecommendationTiming(lookup, policy)
	if err != nil {
		return nil, err
	}
	weights, err := config.LoadRanking(lookup)
	if err != nil {
		return nil, err
	}
	file, err := config.LoadStopEvidence(lookup)
	if err != nil {
		return nil, err
	}
	if file == nil && weights == nil && timing == nil {
		return newServiceHandler(lookup, plans, nil, nil)
	}
	if file == nil || weights == nil || timing == nil {
		return nil, errors.New("live recommendations require reviewed stops, timing inputs and ranking weights together")
	}
	if plans == nil || cfg == nil || cfg.engine == nil || cfg.engine.TileIdentityFile == "" || cfg.ends == nil || cfg.access == nil || cfg.direct == nil || cfg.promotion == nil || cfg.ceiling == nil || cfg.corridor == nil {
		return nil, errors.New("live recommendations require a store, routing engine, tile identity and complete planning settings")
	}
	return newServiceHandler(lookup, plans, file, func(ctx context.Context, req planner.Request, _ planner.AccessLoad, stops *elevation.Stops) (recommendationInputs, error) {
		if err := ctx.Err(); err != nil {
			return recommendationInputs{}, err
		}
		ranking, err := weights.For(req.AttributeOrder)
		if err != nil {
			return recommendationInputs{}, err
		}
		if stops == nil {
			return recommendationInputs{}, errors.New("missing stop evidence")
		}
		return recommendationInputs{
			Ranking: ranking, Choose: selectForReport,
			Ground: stops.CheckGround, Timings: timing.Timings,
			Checks: planner.AccessChecks{
				Excluded: stops.Excluded, Manoeuvre: stops.Manoeuvre,
				Walking: timing.Walking,
				Labels:  planner.ConfidenceLabels{Supported: "supported", Uncertain: "uncertain"},
			},
			Between: independentWalks,
			Notices: planner.RecommendationView{
				CandidateLimitNotice:    "The search reached its candidate limit. Some nearby zones were not checked.",
				UnmappedApproachNotice:  "The walking approach is uncertain because it is not mapped.",
				IncompleteProfileNotice: "The walking estimate is uncertain because elevation data is incomplete.",
			},
		}, nil
	})
}

// FR-078. Reviewed walks from the car do not establish a connection
// between zones. Keep each stop independent without a verified link.
func independentWalks(ctx context.Context, _, _ corridor.Zone) (planner.WalkingLeg, error) {
	return planner.WalkingLeg{}, ctx.Err()
}

// #74 leaves pre-evaluation ranking open. Only called for over-cap roads.
func selectForReport(context.Context, planner.Journey, []corridor.Zone, int) ([]int32, error) {
	return nil, httpapi.ErrSelectionUnavailable
}
