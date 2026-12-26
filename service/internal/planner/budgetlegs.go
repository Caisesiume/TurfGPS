package planner

import (
	"fmt"
	"time"
)

// budgetLegs indexes stops in the complete checked selection, before any
// filtering can remove the intervening visits that establish their order.
func budgetLegs(j Journey, stops []Stop) (durations []time.Duration, stopLegs []int, err error) {
	if len(j.Legs) == 0 || len(j.Locations) != len(j.Legs)+1 {
		return nil, nil, ErrNotCorresponding
	}
	if j.placed != nil && (len(j.placed) != len(j.Locations) || j.placed[0] || j.placed[len(j.placed)-1]) {
		return nil, nil, ErrPlacement
	}
	if _, err := j.checkedDrivingTime(); err != nil {
		return nil, nil, err
	}

	stopLegs = make([]int, len(stops))
	next, offset := 0, 0
	for i, leg := range j.Legs {
		if !j.LocationEnd(i).UserStop {
			durations = append(durations, 0)
		}
		mandatory := len(durations) - 1
		durations[mandatory] += leg.Duration

		// Follow checkOnRoute's forward walk, allowing shared captures.
		// Discovery counts every vertex, including both copies of a waypoint.
		for v, point := range leg.Shape {
			if next == len(stops) {
				break
			}
			for next < len(stops) && stops[next].At == point {
				s := stops[next]
				if s.routeVertex != nil && *s.routeVertex != offset+v {
					break
				}
				if s.network != nil && !s.network.onRoute(j, i, v) {
					break
				}
				stopLegs[next] = mandatory
				next++
			}
		}
		offset += len(leg.Shape)
	}
	if next != len(stops) {
		return nil, nil, fmt.Errorf("%w at stop %d", ErrStopNotOnRoute, next)
	}
	return durations, stopLegs, nil
}
