package main

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/ownership"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// recommendationInputs belongs to one search. The server resolves the
// player's preferences and binds all evidence to the planner's publication.
// A nil Player represents an unknown rank under the planner's takeover model.
type recommendationInputs struct {
	Planner         *planner.Planner
	Choose          planner.SelectCandidates
	Checks          planner.AccessChecks
	Ground          planner.CheckGround
	Walks           planner.MappedWalkProvider
	Between         planner.ValidateBetween
	CheckedPrefixes bool
	Timings         planner.StopTimings
	Player          *ownership.Player
	RegionLord      bool
	Ranking         planner.AttributeRanking
	Notices         planner.RecommendationView
}

func openRecommendations(load func(context.Context, planner.Request) (recommendationInputs, error)) httpapi.OpenRecommendations {
	return func(ctx context.Context, req planner.Request) (httpapi.RecommendationSession, error) {
		if load == nil {
			return httpapi.RecommendationSession{}, errors.New("missing recommendation provider")
		}
		in, err := load(ctx, req)
		if err != nil {
			return httpapi.RecommendationSession{}, err
		}
		if err := ctx.Err(); err != nil {
			return httpapi.RecommendationSession{}, err
		}
		if in.Planner == nil || in.Choose == nil || !in.Ranking.Valid() || in.Ground == nil || in.Walks == nil || in.Checks.Excluded == nil || in.Timings == nil {
			return httpapi.RecommendationSession{}, errors.New("incomplete recommendation inputs")
		}
		walk := in.Checks.Walking
		if !(walk.ConfiguredMPS > 0) || math.IsInf(walk.ConfiguredMPS, 0) || walk.SegmentMPS == nil || walk.Threshold == (planner.GradientThreshold{}) {
			return httpapi.RecommendationSession{}, errors.New("incomplete walking model")
		}
		supported, uncertain := strings.TrimSpace(in.Checks.Labels.Supported), strings.TrimSpace(in.Checks.Labels.Uncertain)
		if supported == "" || uncertain == "" || supported == uncertain {
			return httpapi.RecommendationSession{}, errors.New("missing distinct confidence labels")
		}
		checks := in.Checks.WithRouteServiceStops(in.Ground).WithMappedApproaches(in.Walks)
		var evaluate planner.EvaluatePromoted
		switch {
		case in.CheckedPrefixes && in.Between == nil:
			evaluate = planner.CheckedPrefixRecommendations(checks, in.Timings, in.Player, in.RegionLord)
		case !in.CheckedPrefixes && in.Between != nil:
			evaluate = planner.WalkingRecommendations(checks, in.Between, in.Timings, in.Player, in.RegionLord)
		default:
			return httpapi.RecommendationSession{}, errors.New("expected exactly one walking strategy")
		}
		return httpapi.RecommendationSession{
			Planner: in.Planner, Choose: in.Choose, Ranking: in.Ranking, Notices: in.Notices,
			Evaluate: evaluate,
		}, nil
	}
}
