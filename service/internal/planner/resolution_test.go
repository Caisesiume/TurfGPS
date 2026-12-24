package planner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// Test engine with different car and footway resolutions for one input.
// This fixture makes no claim about any particular routing engine.
type splitEngine struct {
	routeBatch
	resolve func(StoppingPosition) *Point
}

func (s splitEngine) ResolveDrivingStop(_ context.Context, pos StoppingPosition) (*Point, error) {
	return s.resolve(pos), nil
}

func TestBothCostsUseDrivingResolution(t *testing.T) {
	t.Parallel()
	tol := testDirectTolerance(t)
	input := northBy(tol.metres / 4)(shops)
	car := shops
	foot := northBy(tol.metres)(car)
	target := northBy(tol.metres * 4)(car)
	zone := corridor.Zone{ID: 7, Latitude: target.Latitude, Longitude: target.Longitude}
	for _, tc := range []string{"parallel footway", "missing connection", "steep connection", "different arrival", "different departure", "unresolved", "too far"} {
		t.Run(tc, func(t *testing.T) {
			resolves, legs := 0, 0
			engine := splitEngine{resolve: func(pos StoppingPosition) *Point {
				resolves++
				if pos.At != input {
					t.Fatal("resolved another input")
				}
				if tc == "unresolved" {
					return nil
				}
				if tc == "too far" {
					return &target
				}
				return &car
			}}
			engine.options = func(from, to Point) []Route {
				return []Route{{Edges: lineOf(from, to, []int64{1}), Duration: time.Minute}}
			}
			engine.RoutingProvider = detourRouter(func(from, to Point, avoid []Point) (Route, error) {
				if len(avoid) > 0 {
					return Route{}, ErrNoRoute
				}
				legs++
				if to == car {
					if tc == "different arrival" {
						to = input
					}
				} else if from == car {
					if tc == "different departure" {
						from = input
					}
				} else {
					t.Fatal("drive not routed to or from the resolved point")
				}
				return Route{Edges: lineOf(from, to, []int64{2}), Duration: time.Minute}, nil
			})
			p, req := detourPlanner(t, engine)
			p.direct = tol
			p.stopping = testRoadPolicy(t)
			if err := EndsWithin(tol.metres)(p); err != nil {
				t.Fatal(err)
			}
			p.zones = &promotionCopy{ZoneCopy: copyHeld, sets: [][]corridor.Zone{{zone}}}
			bases, err := p.DetourBases(t.Context(), req, nil)
			if err != nil || len(bases) != 1 {
				t.Fatal(err)
			}
			checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
			checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
				return StopFeature{Kind: MappedParking, OSMType: "n", OSMID: 42, Restriction: NoRestrictionRecorded}, &input, nil
			}
			join := WalkSegment{Metres: endDistance(car, foot), RiseMetres: new(float64)}
			path := WalkSegment{Metres: endDistance(foot, target), RiseMetres: new(float64)}
			checks.Walk = singleWalk(func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				if pos.At != car {
					t.Fatal("walk given a different origin")
				}
				v := supportedAccess(z, pos, AccessParkAndWalk)
				v.Connection.WalkStart = &foot
				v.Connection.Profile = []WalkSegment{path}
				if tc != "missing connection" {
					v.Connection.ToFootway = &FootwayConnection{From: car, To: foot, Profile: []WalkSegment{join}}
				}
				if tc == "steep connection" {
					v.Connection.ToFootway.Profile[0].RiseMetres = new(join.Metres + path.Metres)
				}
				return v, nil
			})
			candidates, err := bases[0].ClassifyAccess(t.Context(), checks)
			if err != nil || len(candidates) != 1 || resolves != 1 {
				t.Fatalf("resolutions %d, err %v", resolves, err)
			}
			c := candidates[0].Candidate()
			e, priced := c.Estimate()
			if tc == "missing connection" || tc == "steep connection" || tc == "unresolved" || tc == "too far" {
				if priced || c.Class() == AccessParkAndWalk {
					t.Fatal("priced a gap")
				}
				return
			}
			walk, measured := c.MeasuredWalk()
			want, _ := checks.Walking.roundTrip([]WalkSegment{join, path})
			if !priced || e.Stop().At != car || !measured || walk.RoundTrip != want || walk.OutboundMetres != join.Metres+path.Metres {
				t.Fatalf("did not measure from car: %+v", walk)
			}
			cost, err := bases[0].DetourCost(t.Context(), 0, candidates[0])
			if tc == "different arrival" || tc == "different departure" {
				if cost != 0 || !errors.Is(err, ErrNotCorresponding) {
					t.Fatalf("priced split stop: %v %v", cost, err)
				}
				return
			}
			if err != nil || cost != time.Minute || legs != 2 || resolves != 1 {
				t.Fatalf("detour %v err %v, legs %d, resolutions %d", cost, err, legs, resolves)
			}
		})
	}
}

func fixtureDrive(_ context.Context, pos StoppingPosition) (*Point, error) { return &pos.At, nil }

func (routeBatch) ResolveDrivingStop(ctx context.Context, pos StoppingPosition) (*Point, error) {
	return fixtureDrive(ctx, pos)
}
