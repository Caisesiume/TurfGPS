package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/httpapi"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// reportProvider supplies the remaining server-owned inputs for this publication.
// The service always sets the planner, terrain and gradient threshold itself.
type reportProvider func(context.Context, planner.Request, planner.AccessLoad) (recommendationInputs, error)

func newServiceHandler(lookup config.LookupFunc, plans *planner.Planner, provider reportProvider) (http.Handler, error) {
	survey, err := config.LoadGroundSurvey(lookup)
	if err != nil {
		return nil, err
	}
	clearance, err := config.LoadWalkClearance(lookup)
	if err != nil {
		return nil, err
	}
	if plans == nil || provider == nil || (survey == nil && clearance == nil) {
		return newHandler(lookup, httpapi.WithPlanner(plans))
	}
	raw, _ := lookup(config.EnvGradient)
	origin, _ := lookup(config.EnvGradientOrigin)
	threshold, err := planner.ParseGradientThreshold(strings.TrimSpace(raw), origin)
	if err != nil {
		return nil, err
	}

	cache := newTerrainCache(func(load planner.AccessLoad) (*elevation.Terrain, error) {
		grades, err := openGroundSurvey(survey, load)
		if err != nil {
			return nil, err
		}
		if clearance == nil {
			return elevation.NewTerrain(load, grades, nil)
		}
		return elevation.OpenClearance(clearance.Path, clearance.SHA256, load, grades)
	})
	open := openRecommendations(func(ctx context.Context, req planner.Request) (recommendationInputs, error) {
		pinned, load, err := plans.PinPublication(ctx)
		if err != nil {
			return recommendationInputs{}, err
		}
		terrain, err := cache.open(ctx, load, func(ctx context.Context) error {
			_, _, err := pinned.PinPublication(ctx)
			return err
		})
		if err != nil {
			return recommendationInputs{}, err
		}
		in, err := provider(ctx, req, load)
		if err != nil {
			return recommendationInputs{}, err
		}
		in.Planner = pinned
		in.Walks = terrain
		in.Checks.Walking.Threshold = threshold
		return in, nil
	})
	return newHandler(lookup, httpapi.WithPlanner(plans), httpapi.WithRecommendations(open))
}

// Cache one immutable publication. Only file loading and the subsequent
// identity check hold the slot. Planning and the initial store read do not.
type terrainCache struct {
	slot    chan struct{}
	read    func(planner.AccessLoad) (*elevation.Terrain, error)
	load    planner.AccessLoad
	terrain *elevation.Terrain
}

func newTerrainCache(read func(planner.AccessLoad) (*elevation.Terrain, error)) *terrainCache {
	return &terrainCache{slot: make(chan struct{}, 1), read: read}
}

func (c *terrainCache) open(ctx context.Context, load planner.AccessLoad, verify func(context.Context) error) (*elevation.Terrain, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case c.slot <- struct{}{}:
	}
	defer func() { <-c.slot }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.terrain != nil && c.load == load {
		return c.terrain, nil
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
	c.load, c.terrain = load, next
	return next, nil
}
