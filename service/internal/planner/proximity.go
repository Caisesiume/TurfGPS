package planner

import (
	"context"
	"errors"
	"math"
)

// routeProximity measures metres for candidate selection only, never detour cost.
// Use the same spherical scale as endDistance and WalkingNeighbours.
func routeProximity(ctx context.Context, route Journey, target Point) (float64, error) {
	q := spherePoint(target)
	best := math.Inf(1)
	for _, leg := range route.Legs {
		var a proximityVector
		for i, p := range leg.Shape {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			b := spherePoint(p)
			best = min(best, math.Atan2(q.cross(b).length(), q.dot(b)))
			if i > 0 {
				best = min(best, arcInteriorAngle(a, b, q))
			}
			a = b
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if math.IsInf(best, 1) {
		return 0, errors.New("route proximity requires a shape point")
	}
	return best * wgs84PolarRadiusOfCurvatureMetres, nil
}

// arcInteriorAngle returns +Inf when endpoints alone determine the minimum.
func arcInteriorAngle(a, b, q proximityVector) float64 {
	// Cross with the difference to retain precision on short road segments.
	n := a.cross(proximityVector{b.x - a.x, b.y - a.y, b.z - a.z})
	// At roundoff scale, coincident or antipodal endpoints define no unique arc.
	if n.length() < 1e-15 {
		return math.Inf(1)
	}
	// The nearest projection lies on the minor arc only when the target
	// is forward of the start tangent and behind the end tangent.
	if q.dot(n.cross(a)) <= 0 || q.dot(n.cross(b)) >= 0 {
		return math.Inf(1)
	}
	return math.Atan2(math.Abs(q.dot(n)), q.cross(n).length())
}

type proximityVector struct{ x, y, z float64 }

func spherePoint(p Point) proximityVector {
	const radians = math.Pi / 180
	s, c := math.Sincos(p.Latitude * radians)
	sinLon, cosLon := math.Sincos(p.Longitude * radians)
	return proximityVector{c * cosLon, c * sinLon, s}
}

func (v proximityVector) cross(w proximityVector) proximityVector {
	return proximityVector{v.y*w.z - v.z*w.y, v.z*w.x - v.x*w.z, v.x*w.y - v.y*w.x}
}

func (v proximityVector) dot(w proximityVector) float64 {
	return v.x*w.x + v.y*w.y + v.z*w.z
}

func (v proximityVector) length() float64 { return math.Sqrt(v.dot(v)) }
