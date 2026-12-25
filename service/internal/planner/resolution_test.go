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
	resolve func(StoppingPosition) *DrivingStop
}

func (s splitEngine) ResolveDrivingStop(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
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
	for _, tc := range []string{"parallel footway", "junction", "refused junction", "hidden arrival", "hidden departure", "unknown limit", "unconnected ways", "wrong road", "missing connection", "steep connection", "disconnected footway", "different arrival", "different departure", "unresolved", "too far"} {
		t.Run(tc, func(t *testing.T) {
			refused := tc == "refused junction" || tc == "hidden arrival" || tc == "hidden departure"
			resolves, legs := 0, 0
			engine := splitEngine{resolve: func(pos StoppingPosition) *DrivingStop {
				resolves++
				if pos.At != input {
					t.Fatal("resolved another input")
				}
				if tc == "unresolved" {
					return nil
				}
				if tc == "too far" {
					return &DrivingStop{At: target, WayID: 42}
				}
				if tc == "junction" || refused || tc == "unknown limit" {
					return &DrivingStop{At: car, WayID: 42, NodeID: 8, JoinedWays: []int64{42, 2}}
				}
				if tc == "wrong road" {
					return &DrivingStop{At: car, WayID: 2}
				}
				return &DrivingStop{At: car, WayID: 42}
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
				way := int64(42)
				if tc == "junction" || refused || tc == "unknown limit" || tc == "unconnected ways" {
					way = 2
				}
				pad := Edge{WayID: 42, Shape: []Point{car, car}}
				switch tc {
				case "hidden arrival":
					if to == car {
						return Route{Edges: []Edge{{WayID: 2, Shape: []Point{from, car}}, pad}, Duration: time.Minute}, nil
					}
					way = 42
				case "hidden departure":
					if from == car {
						return Route{Edges: []Edge{pad, {WayID: 2, Shape: []Point{car, to}}}, Duration: time.Minute}, nil
					}
					way = 42
				}
				return Route{Edges: lineOf(from, to, []int64{way}), Duration: time.Minute}, nil
			})
			p, req := detourPlanner(t, engine)
			p.markings = &gapTable{}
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
			road := checks.Road
			checks.Road = func(ctx context.Context, pos StoppingPosition) (StoppingRoad, error) {
				r, err := road(ctx, pos)
				if tc == "wrong road" {
					r.WayID = 42
					return r, err
				}
				r.WayID = pos.DrivingWayID
				if r.WayID == 2 {
					if refused {
						r.ClassAdmitted = false
					}
					if tc == "unknown limit" {
						r.EstablishedLimitKPH = ""
					}
				}
				return r, err
			}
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
				v.Connection.Ways[0].WayID = 14
				v.Connection.Profile = []WalkSegment{path}
				if tc != "missing connection" {
					v.Connection.ToFootway = &FootwayConnection{FromWayID: 42, ToWayID: 14, From: car, To: foot, Profile: []WalkSegment{join}}
				}
				if tc == "disconnected footway" {
					v.Connection.WalkStart = &car
					v.Connection.ToFootway = nil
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
			if tc == "disconnected footway" || tc == "wrong road" || tc == "missing connection" || tc == "steep connection" || tc == "unresolved" || tc == "too far" {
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
			denied := refused || tc == "unknown limit"
			if denied || tc == "junction" {
				road := Journey{Legs: []Leg{{Shape: []Point{home, car, target}, Edges: []Edge{{WayID: 2, Shape: []Point{home, car, target}}}}}}
				err := checkOnRoute(road, []Stop{e.Stop()})
				if denied && !errors.Is(err, ErrStopNotOnRoute) || !denied && err != nil {
					t.Errorf("on-route road eligibility: %v", err)
				}
			}
			cost, err := bases[0].DetourCost(t.Context(), 0, candidates[0])
			if denied || tc == "unconnected ways" || tc == "different arrival" || tc == "different departure" {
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

func fixtureDrive(_ context.Context, pos StoppingPosition) (*DrivingStop, error) {
	return &DrivingStop{At: pos.At, WayID: pos.Feature.OSMID}, nil
}

func (routeBatch) ResolveDrivingStop(ctx context.Context, pos StoppingPosition) (*DrivingStop, error) {
	s, _ := fixtureDrive(ctx, pos)
	s.NodeID = 8
	s.JoinedWays = []int64{s.WayID, 1, 2, 3, 4}
	return s, nil
}

func TestStopAtCrossingNeedsSharedNode(t *testing.T) {
	t.Parallel()
	end := Point{Latitude: 57, Longitude: 11.2}
	edges := []Edge{{WayID: 42, Shape: []Point{home, shops}}, {WayID: 2, Shape: []Point{shops, end}}}
	road := Journey{Legs: []Leg{{Shape: []Point{home, shops, end}, Edges: edges}}}
	stop := Stop{At: shops, network: &DrivingStop{At: shops, WayID: 42, JoinedWays: []int64{42, 2}}}
	if err := checkOnRoute(road, []Stop{stop}); !errors.Is(err, ErrStopNotOnRoute) {
		t.Fatal("unconnected ways admitted")
	}
	stop.network.NodeID = 8
	stop.network.admitted = []int64{2}
	if err := checkOnRoute(road, []Stop{stop}); err != nil {
		t.Fatal(err)
	}
}

func TestRepeatedStopCoordinates(t *testing.T) {
	t.Parallel()
	end := Point{Latitude: 57, Longitude: 11.2}
	in := Edge{WayID: 2, Shape: []Point{home, shops}}
	pad := Edge{WayID: 42, Shape: []Point{shops, shops}}
	out := Edge{WayID: 2, Shape: []Point{shops, end}}
	leg := func(edges ...Edge) Leg {
		shape, err := joinEdges(edges)
		if err != nil {
			t.Fatal(err)
		}
		return Leg{Edges: edges, Shape: shape}
	}
	for name, legs := range map[string][]Leg{
		"one leg":                {leg(in, pad, pad, out)},
		"waypoint":               {leg(in, pad), leg(pad, out)},
		"stationary leg":         {leg(in, pad), leg(pad), leg(pad, out)},
		"arrival only refused":   {leg(in, pad), leg(Edge{WayID: 42, Shape: out.Shape})},
		"departure only refused": {leg(Edge{WayID: 42, Shape: in.Shape}), leg(pad, out)},
	} {
		t.Run(name, func(t *testing.T) {
			car := &DrivingStop{At: shops, WayID: 42, NodeID: 8, JoinedWays: []int64{42, 2}}
			stops := []Stop{{At: shops, network: car}}
			if err := checkOnRoute(Journey{Legs: legs}, stops); !errors.Is(err, ErrStopNotOnRoute) {
				t.Errorf("refused road hidden by repeated stop: %v", err)
			}
			car.admitted = []int64{2}
			if err := checkOnRoute(Journey{Legs: legs}, stops); err != nil {
				t.Errorf("admitted junction: %v", err)
			}
		})
	}
	car := &DrivingStop{At: shops, WayID: 42}
	still := leg(pad)
	if car.arrival(still) || car.departure(still) || car.onRoute(Journey{Legs: []Leg{still}}, 0, 0) {
		t.Error("stationary geometry cannot establish a driving road")
	}
}
