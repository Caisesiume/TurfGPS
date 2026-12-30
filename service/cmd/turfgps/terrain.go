package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// reportProvider supplies the remaining server-owned inputs for this publication.
// The service always sets the planner, terrain and gradient threshold itself.
type reportProvider func(context.Context, planner.Request, planner.AccessLoad, *elevation.Stops) (recommendationInputs, error)

type mapEvidence struct {
	terrain   *elevation.Terrain
	stops     *elevation.Stops
	obstacles *elevation.Obstacles
}

func newServiceHandler(lookup config.LookupFunc, plans *planner.Planner, stops *config.EvidenceFile, provider reportProvider) (http.Handler, error) {
	survey, err := config.LoadGroundSurvey(lookup)
	if err != nil {
		return nil, err
	}
	clearance, err := config.LoadWalkClearance(lookup)
	if err != nil {
		return nil, err
	}
	var obstacles *config.EvidenceFile
	if stops != nil {
		obstacles, err = config.LoadObstacles(lookup)
		if err != nil {
			return nil, err
		}
		if obstacles == nil {
			return nil, errors.New("live recommendations require TURFGPS_OBSTACLES_FILE and TURFGPS_OBSTACLES_SHA256")
		}
	}
	if plans == nil || provider == nil || (survey == nil && clearance == nil && stops == nil) {
		return newHandler(lookup, httpapi.WithPlanner(plans))
	}
	raw, _ := lookup(config.EnvGradient)
	origin, _ := lookup(config.EnvGradientOrigin)
	threshold, err := planner.ParseGradientThreshold(strings.TrimSpace(raw), origin)
	if err != nil {
		return nil, err
	}

	cache := newEvidenceCache(func(load planner.AccessLoad) (*mapEvidence, error) {
		var snapshot mapEvidence
		if stops != nil {
			reviews, err := elevation.OpenStops(stops.Path, stops.SHA256, load)
			if err != nil {
				return nil, err
			}
			snapshot.stops = reviews
			snapshot.obstacles, err = elevation.OpenObstacles(obstacles.Path, obstacles.SHA256, load)
			if err != nil {
				return nil, err
			}
		}
		grades, err := openGroundSurvey(survey, load)
		if err != nil {
			return nil, err
		}
		if clearance == nil {
			snapshot.terrain, err = elevation.NewTerrain(load, grades, nil)
		} else {
			snapshot.terrain, err = elevation.OpenClearance(clearance.Path, clearance.SHA256, load, grades)
		}
		if err != nil {
			return nil, err
		}
		return &snapshot, nil
	})
	open := openRecommendations(func(ctx context.Context, req planner.Request) (recommendationInputs, error) {
		if stops != nil && len(req.AttributeOrder) == 0 {
			return recommendationInputs{}, httpapi.ErrOrderRequired
		}
		pinned, load, err := plans.PinPublication(ctx)
		if err != nil {
			return recommendationInputs{}, err
		}
		snapshot, err := cache.open(ctx, load, func(ctx context.Context) error {
			_, _, err := pinned.PinPublication(ctx)
			return err
		})
		if err != nil {
			return recommendationInputs{}, err
		}
		in, err := provider(ctx, req, load, snapshot.stops)
		if err != nil {
			return recommendationInputs{}, err
		}
		in.Planner = pinned
		in.Walks = snapshot.terrain
		if stops != nil {
			in.Ground = snapshot.obstacles.CheckGround(in.Ground)
			in.Walks = snapshot.obstacles.CheckWalks(in.Walks)
		}
		in.Checks.Walking.Threshold = threshold
		return in, nil
	})
	idle, err := reviewIdleTimeout(lookup)
	if err != nil {
		return nil, err
	}
	bound, err := config.LoadReserveBound(lookup)
	if err != nil {
		return nil, err
	}
	return newHandler(lookup, httpapi.WithPlanner(plans), httpapi.WithRecommendations(open),
		httpapi.WithReviewLifetime(idle), httpapi.WithReserveBound(bound))
}

func reviewIdleTimeout(lookup config.LookupFunc) (time.Duration, error) {
	raw, configured := lookup("TURFGPS_REVIEW_IDLE_TIMEOUT")
	if !configured {
		return 30 * time.Minute, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || d <= 0 {
		return 0, errors.New("TURFGPS_REVIEW_IDLE_TIMEOUT requires a positive duration")
	}
	return d, nil
}

// Cache one immutable publication. Only file loading and the subsequent
// identity check hold the slot. Planning and the initial store read do not.
type evidenceCache struct {
	slot  chan struct{}
	read  func(planner.AccessLoad) (*mapEvidence, error)
	load  planner.AccessLoad
	value *mapEvidence
}

func newEvidenceCache(read func(planner.AccessLoad) (*mapEvidence, error)) *evidenceCache {
	return &evidenceCache{slot: make(chan struct{}, 1), read: read}
}

func (c *evidenceCache) open(ctx context.Context, load planner.AccessLoad, verify func(context.Context) error) (*mapEvidence, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case c.slot <- struct{}{}:
	}
	defer func() { <-c.slot }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.value != nil && c.load == load {
		return c.value, nil
	}
	next, err := c.read(load)
	if err != nil {
		return nil, err
	}
	if err := verify(ctx); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.load, c.value = load, next
	return next, nil
}
