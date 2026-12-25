package planner

import "context"

// PedestrianPath is one direction of an unverified walking candidate.
// Edges retain the actual correlated endpoints. Requested positions cannot
// bridge a gap. Access, return, terrain and elevation remain unverified.
type PedestrianPath struct {
	RequestedFrom, RequestedTo Point
	Edges                      []Edge
}

// PedestrianRouter supplies raw geometry only, never a driving Route or
// a validated walking connection. Request the return path independently.
type PedestrianRouter interface {
	PedestrianPath(context.Context, Point, Point) (PedestrianPath, error)
}
