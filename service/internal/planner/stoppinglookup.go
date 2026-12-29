package planner

import (
	"context"
	"fmt"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// ParkingNode is an actual parking member of this way in the same publication.
type ParkingNode struct {
	ID                             int64
	At                             Point
	Restriction                    StopRestriction
	SiteChecked, NamedByMarkedSite bool
}

type parkingSites interface {
	ParkingSite(context.Context, AccessLoad, string, int64) (bool, error)
}

// StoppingWayEvidence keeps the service-road restriction check tied to
// the same publication as the raw way. Zero means it was not checked.
type StoppingWayEvidence struct {
	osmpbf.Way
	ServiceRestriction StopRestriction
	ParkingNodes       []ParkingNode // nil for legacy publications
	// Only a publication retaining every osmpbf.LevelTag family can
	// establish that no such tag was present on a service way.
	LevelTagsComplete bool
}

// Only an unqualified service way can establish a generic stop (#403).
// Subtypes, amenities and parking rules need their own interpretation.
func (w StoppingWayEvidence) genericService() StopRestriction {
	if w.Tags["highway"] != "service" {
		return 0
	}
	if w.ServiceRestriction != NoRestrictionRecorded {
		return w.ServiceRestriction
	}
	for k := range w.Tags {
		family, _, _ := strings.Cut(k, ":")
		switch family {
		case "service", "amenity", "parking", "stopping":
			return 0
		}
	}
	return NoRestrictionRecorded
}

// The access store that checked the journey must also supply its ways.
type stoppingWays interface {
	StoppingWay(context.Context, AccessLoad, int64) (StoppingWayEvidence, error)
}

// Cache way-level evidence for one classification pass on this publication.
// Every position still has its own restrictions, connection and manoeuvre.
func publishedRoad(source stoppingWays, load AccessLoad) func(context.Context, StoppingPosition) (StoppingRoad, error) {
	seen := make(map[int64]StoppingRoad)
	return func(ctx context.Context, pos StoppingPosition) (StoppingRoad, error) {
		if err := ctx.Err(); err != nil {
			return StoppingRoad{}, err
		}
		id := pos.DrivingWayID
		if id <= 0 {
			return StoppingRoad{}, fmt.Errorf("%w: unresolved stopping way", ErrAccessUnchecked)
		}
		if road, ok := seen[id]; ok {
			return road, nil
		}
		way, err := source.StoppingWay(ctx, load, id)
		if err != nil {
			return StoppingRoad{}, fmt.Errorf("%w: reading stopping way: %w", ErrAccessUnchecked, err)
		}
		if way.ID != id {
			return StoppingRoad{}, fmt.Errorf("%w: different stopping way returned", ErrAccessUnchecked)
		}
		road := StoppingRoadFromWay(way.Way, 0)
		road.service = way.genericService()
		road.parkingNodes = way.ParkingNodes
		road.untaggedLevel = way.LevelTagsComplete && untaggedLevel(way.Tags)
		seen[id] = road
		return road, nil
	}
}
