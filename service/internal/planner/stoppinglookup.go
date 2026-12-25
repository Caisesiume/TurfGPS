package planner

import (
	"context"
	"fmt"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// The access store that checked the journey must also supply its ways.
type stoppingWays interface {
	StoppingWay(context.Context, AccessLoad, int64) (osmpbf.Way, error)
}

// Cache only class and speed for one classification pass on this publication.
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
		road := StoppingRoadFromWay(way, 0)
		seen[id] = road
		return road, nil
	}
}
