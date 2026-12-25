package planner

import (
	"context"
	"errors"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// GroundSite identifies the complete link. Publication identity includes
// the load ID even when the same extract was republished.
type GroundSite struct {
	Load   AccessLoad
	Stop   StoppingPosition
	ZoneID int32
	Target Point
}

// CheckGround must return the identity actually examined. Report an
// unavailable store as an error and inconclusive evidence as zero values.
type CheckGround func(context.Context, GroundSite) (GroundEvidence, error)

type StructureResult uint8

const (
	// Includes surrounding crossings, not just tags on the driving way.
	StructuresClear StructureResult = iota + 1
	// Requires positive proof the stop and target do not meet. A bridge
	// or tunnel tag on its own cannot establish this.
	LevelsSeparated
)

type BarrierResult uint8

const (
	BarriersClear BarrierResult = iota + 1
	BarrierBetween
)

// GroundEvidence describes one site on the checked publication. The mapped
// surface must be one continuous ground feature covering the entire link.
// A surface material tag alone cannot identify such a feature.
type GroundEvidence struct {
	Site                   GroundSite
	Drivable, KnownSurface bool
	Structures             StructureResult
	Barriers               BarrierResult
	Surface                GroundSurface
	// CoversLink requires complete, valid geometry covering the entire
	// link without a gap or hole. ConflictsClear requires a separate
	// check for conflicting features. Neither follows from selection.
	CoversLink, ConflictsClear bool
	ParkingDetail              *ParkingDetail
	// Independent terrain evidence across the link. A single shared coarse
	// raster cell, endpoint proximity or an incomplete profile is insufficient.
	CompleteProfile, CompatibleTerrain bool
	SharedCellOnly                     bool
}

// RD-101 covers ways without structure or vertical tags. Even a blank
// value or a direction-specific tag needs a separate interpretation.
func untaggedLevel(tags map[string]string) bool {
	for k := range tags {
		if osmpbf.LevelTag(k) {
			return false
		}
	}
	return true
}

func (checks AccessChecks) directEvidence(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad) (AccessValidation, error) {
	if !checks.routeServices {
		if checks.Direct == nil {
			return AccessValidation{}, errors.New("missing direct validator")
		}
		return checks.Direct(ctx, z, pos)
	}
	if checks.ground == nil || checks.load.ID == 0 || checks.load.SHA256 == "" {
		return AccessValidation{}, errors.New("missing published ground validator")
	}
	site := GroundSite{Load: checks.load, Stop: pos, ZoneID: z.ID, Target: Point{Latitude: z.Latitude, Longitude: z.Longitude}}
	e, err := checks.ground(ctx, site)
	if err != nil {
		return AccessValidation{}, err
	}
	if err := ctx.Err(); err != nil {
		return AccessValidation{}, err
	}
	if e.Site != site || !e.Drivable {
		return AccessValidation{}, nil
	}
	v := AccessValidation{
		Drivable: true, DirectWayID: pos.DrivingWayID,
		Connection: &AccessConnection{From: pos, To: site.Target},
	}
	// FR-071. Only a *resolved* relationship may switch to walking.
	if e.Structures == LevelsSeparated {
		v.Terrain.KnownLevels, v.Terrain.ClearStructures = true, true
		return v, nil
	}
	// FR-072. A barrier alone cannot settle an unresolved level.
	if !road.untaggedLevel || e.Structures != StructuresClear || !e.continuousSurface() ||
		!e.CompleteProfile || !e.CompatibleTerrain || e.SharedCellOnly {
		return v, nil
	}
	v.Class = AccessDirectRoad
	v.LevelsCompatible = true
	v.BarrierFree = e.Barriers == BarriersClear
	v.Terrain = TerrainEvidence{
		MappedTerrain: true, KnownSurface: e.KnownSurface, KnownLevels: true, ClearStructures: true,
		KnownBarriers: v.BarrierFree || e.Barriers == BarrierBetween,
	}
	return v, nil
}
