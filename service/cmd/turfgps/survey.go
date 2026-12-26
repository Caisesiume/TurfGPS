package main

import (
	"github.com/Caisesiume/TurfGPS/service/internal/config"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// openGroundSurvey verifies the reviewed file against this exact map publication.
func openGroundSurvey(cfg *config.GroundSurvey, load planner.AccessLoad) (*elevation.Survey, error) {
	if cfg == nil {
		return nil, nil
	}
	return elevation.OpenSurvey(cfg.Path, cfg.SHA256, load)
}
