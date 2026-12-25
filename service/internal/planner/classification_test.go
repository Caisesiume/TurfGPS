package planner

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func TestClassifyAccessOnlyPromotedZones(t *testing.T) {
	t.Parallel()
	kind := int16(9)
	zones := []corridor.Zone{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5, Name: "Fifth", TypeID: &kind}}
	p, req := promotionFixture(t, zones, zones[:1], nil)
	setTestCap(t, p, 4)
	p.stopping = testRoadPolicy(t)
	p.direct = testDirectTolerance(t)
	roads, err := p.Promote(t.Context(), req, func(context.Context, Journey, []corridor.Zone, int) ([]int32, error) {
		return []int32{5, 1, 4, 2}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := roads[0].ClassifyAccess(t.Context(), fixtureChecks(t, map[int32]AccessClass{
		1: AccessParkAndWalk,
		2: AccessExcluded,
		3: AccessDirectRoad, // outside the promotion
		4: AccessUncertain,
		5: AccessDirectRoad,
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := []AccessClass{AccessDirectRoad, AccessParkAndWalk, AccessUncertain, AccessExcluded}
	if len(got) != len(want) {
		t.Fatalf("got %d candidates, want %d", len(got), len(want))
	}
	for i, candidate := range got {
		if !reflect.DeepEqual(candidate.Zone(), roads[0].Zones[i]) || candidate.Class() != want[i] {
			t.Fatalf("candidate %d: got %+v, want zone %+v with class %v", i, candidate, roads[0].Zones[i], want[i])
		}
	}

	*got[0].Zone().TypeID = 0
	if *roads[0].Zones[0].TypeID != 9 {
		t.Error("classified zone changed the promotion's type metadata")
	}

	// The same zone on another road has no result for that road.
	other, err := roads[1].ClassifyAccess(t.Context(), fixtureChecks(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 1 || other[0].Zone() != zones[0] || other[0].Class() != AccessUncertain {
		t.Errorf("missing result on second road: %+v", other)
	}
	if empty, err := roads[2].ClassifyAccess(t.Context(), fixtureChecks(t, nil)); err != nil || len(empty) != 0 {
		t.Errorf("empty promotion produced %+v", empty)
	}
}

func TestClassifyAccessMissingOrInvalid(t *testing.T) {
	t.Parallel()
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 1}, {ID: 2}}}
	// Exercise the entire uint8 range, including the zero value.
	for raw := range 256 {
		class := AccessClass(raw)
		got, err := p.ClassifyAccess(t.Context(), fixtureChecks(t, map[int32]AccessClass{2: class}))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].Zone() != p.Zones[0] || got[0].Class() != AccessUncertain {
			t.Fatalf("input %d: missing outcome must stay uncertain, got %+v", raw, got)
		}
		want := AccessUncertain
		switch class {
		case AccessDirectRoad, AccessParkAndWalk, AccessExcluded:
			want = class
		}
		if got[1].Zone() != p.Zones[1] || got[1].Class() != want {
			t.Errorf("input %d: got %+v, want zone 2 with class %v", raw, got[1], want)
		}
	}
}

func fixtureChecks(t *testing.T, classes map[int32]AccessClass) AccessChecks {
	t.Helper()
	validate := func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
		return supportedAccess(z, pos, classes[z.ID]), nil
	}
	return AccessChecks{
		Walking: fixtureWalking(t), Road: admittedRoad(t), WalkingPosition: noWalkAlternative,
		Labels: ConfidenceLabels{Supported: "deployment label", Uncertain: "review"},
		Identify: func(_ context.Context, z corridor.Zone) (StopFeature, *Point, error) {
			at := Point{Latitude: z.Latitude, Longitude: z.Longitude}
			if classes[z.ID] == AccessParkAndWalk {
				at = shops
			}
			return StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 42, Restriction: NoRestrictionRecorded}, &at, nil
		},
		Excluded: func(context.Context, corridor.Zone, StoppingPosition) (bool, error) { return false, nil },
		Direct:   validate, Walk: singleWalk(validate),
		BasePrice: func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, _ AccessClass) (Stop, error) {
			return Stop{Zone: z.ID, At: pos.At, Time: time.Minute}, nil
		},
	}
}

func supportedAccess(z corridor.Zone, pos StoppingPosition, class AccessClass) AccessValidation {
	to := Point{Latitude: z.Latitude, Longitude: z.Longitude}
	link := &AccessConnection{From: pos, To: to}
	if class == AccessParkAndWalk {
		link.Ways = []PedestrianWay{{WayID: pos.DrivingWayID, Checked: true}}
		link.WalkStart = &pos.At
		link.WalkEnd = &to
		link.Profile = []WalkSegment{{Metres: endDistance(pos.At, shops) + endDistance(shops, to), RiseMetres: new(float64)}}
	}
	return AccessValidation{Class: class, Drivable: true, DirectWayID: pos.DrivingWayID, LevelsCompatible: true, BarrierFree: true, Connection: link, Terrain: fullTerrain()}
}

func TestClassifyAccessIdentifiesBeforeChecks(t *testing.T) {
	t.Parallel()
	for _, kind := range []StopFeatureKind{MappedParking, MappedLayBy, MappedRestArea, MappedServiceRoad, MappedPermission} {
		for _, class := range []AccessClass{AccessDirectRoad, AccessParkAndWalk} {
			p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
			if class == AccessDirectRoad {
				p.Zones[0].Latitude = shops.Latitude
				p.Zones[0].Longitude = shops.Longitude
			}
			feature := StopFeature{Kind: kind, OSMType: "n", OSMID: 42, Restriction: NoRestrictionRecorded}
			source := shops
			want := StoppingPosition{DrivingWayID: 42, At: shops, Feature: feature}
			order := ""
			validate := func(_ context.Context, z corridor.Zone, pos StoppingPosition) (AccessValidation, error) {
				if pos != want {
					t.Fatal("validated a proxy")
				}
				order += "V"
				return supportedAccess(z, pos, class), nil
			}
			checks := AccessChecks{
				Walking: fixtureWalking(t), Road: admittedRoad(t), WalkingPosition: noWalkAlternative,
				Labels: ConfidenceLabels{Supported: "deployment label", Uncertain: "review"},
				Direct: validate, Walk: singleWalk(validate),
				Identify: func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
					order += "I"
					return feature, &source, nil
				},
				Excluded: func(_ context.Context, _ corridor.Zone, pos StoppingPosition) (bool, error) {
					expected := want
					if order == "I" {
						expected.DrivingWayID = 0
					}
					if pos != expected {
						t.Fatal("checked a proxy")
					}
					order += "X"
					source = home
					return false, nil
				},
				BasePrice: func(_ context.Context, z corridor.Zone, pos StoppingPosition, _ StoppingRoad, gotClass AccessClass) (Stop, error) {
					if pos != want || gotClass != class {
						t.Fatal("priced another position or class")
					}
					order += "E"
					return Stop{At: pos.At, Zone: z.ID, Time: takeoverTime(nil, false)}, nil
				},
			}
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 || order != "IXXVE" {
				t.Fatalf("order %q, err %v", order, err)
			}
			pos, ok := got[0].Position()
			e, priced := got[0].Estimate()
			if got[0].Class() != class || !ok || pos != want || !priced || e.Stop().Zone != 7 || e.Stop().At != pos.At || e.Confidence() != "deployment label" {
				t.Fatalf("class %v, candidate %+v", class, got[0])
			}
		}
	}
}

func TestClassifyAccessNoEstablishment(t *testing.T) {
	t.Parallel()
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
	at := shops
	feature := StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 42, Restriction: NoRestrictionRecorded}
	for _, tc := range []struct {
		name        string
		kind        StopFeatureKind
		point       *Point
		restriction StopRestriction
		excluded    bool
		want        AccessClass
	}{
		{"nearest drivable way alone", 0, &at, NoRestrictionRecorded, false, AccessUncertain},
		{"unknown feature", 255, &at, NoRestrictionRecorded, false, AccessUncertain},
		{"no point", MappedParking, nil, NoRestrictionRecorded, false, AccessUncertain},
		{"invalid point", MappedParking, &Point{Latitude: 91}, NoRestrictionRecorded, false, AccessUncertain},
		{"restricted", MappedParking, &at, RestrictionRecorded, false, AccessUncertain},
		{"unknown restriction value", MappedServiceRoad, &at, 255, false, AccessUncertain},
		{"restriction unchecked", MappedParking, &at, 0, false, AccessUncertain},
		{"independent exclusion", MappedLayBy, &at, NoRestrictionRecorded, true, AccessExcluded},
		{"restriction and exclusion", MappedParking, &at, RestrictionRecorded, true, AccessExcluded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := feature
			f.Kind = tc.kind
			f.Restriction = tc.restriction
			checks := AccessChecks{
				Walking: fixtureWalking(t), Road: admittedRoad(t), WalkingPosition: noWalkAlternative,
				Labels:   ConfidenceLabels{Supported: "deployment label", Uncertain: "review"},
				Identify: func(context.Context, corridor.Zone) (StopFeature, *Point, error) { return f, tc.point, nil },
				Excluded: func(context.Context, corridor.Zone, StoppingPosition) (bool, error) {
					if tc.kind == 0 || tc.kind == 255 || tc.point == nil || !validPoint(*tc.point) {
						t.Fatal("checked unestablished proxy")
					}
					return tc.excluded, nil
				},
				BasePrice: func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
					t.Fatal("priced an unestablished stop")
					return Stop{}, nil
				},
			}
			got, err := p.ClassifyAccess(t.Context(), checks)
			if err != nil || len(got) != 1 || got[0].Class() != tc.want {
				t.Fatalf("%+v %v", got, err)
			}
			if got[0].Restricted() != (tc.restriction == RestrictionRecorded) {
				t.Fatal("lost restriction evidence")
			}
			if _, ok := got[0].Estimate(); ok {
				t.Fatal("leaked estimate")
			}
			if _, ok := got[0].Position(); ok {
				t.Fatal("claimed position")
			}
		})
	}
}

func TestClassifyAccessRejectsMismatchedEstimates(t *testing.T) {
	t.Parallel()
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}, {ID: 8}}}
	for _, s := range []Stop{{}, {Zone: 7, At: Point{}, Time: time.Minute}, {Zone: 8, At: home, Time: time.Minute}} {
		checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad, 8: AccessDirectRoad})
		original := checks.BasePrice
		checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
			if z.ID == 7 {
				return original(ctx, z, pos, road, class)
			}
			return s, nil
		}
		if got, err := p.ClassifyAccess(t.Context(), checks); err == nil || got != nil {
			t.Fatalf("completed with mismatched estimate: %+v %v", got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := p.ClassifyAccess(ctx, fixtureChecks(t, nil)); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %+v %v", got, err)
	}
}

func TestClassifyAccessRequiresIdentifiedObject(t *testing.T) {
	t.Parallel()
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
	for _, f := range []StopFeature{
		{Kind: MappedParking, OSMType: "w", Restriction: NoRestrictionRecorded},
		{Kind: MappedLayBy, OSMType: "?", OSMID: 42, Restriction: NoRestrictionRecorded},
	} {
		checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad})
		checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) { at := shops; return f, &at, nil }
		got, err := p.ClassifyAccess(t.Context(), checks)
		if err != nil || len(got) != 1 || got[0].Class() != AccessUncertain {
			t.Fatalf("unidentified feature: %+v %v", got, err)
		}
	}
}

func TestClassifyAccessDoesNotPublishIncompleteEstimate(t *testing.T) {
	t.Parallel()
	p := Promotion{resolve: fixtureDrive, stopping: testRoadPolicy(t), direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}, {ID: 8}}}
	checks := fixtureChecks(t, map[int32]AccessClass{7: AccessDirectRoad, 8: AccessParkAndWalk})
	failure := errors.New("source unavailable")
	original := checks.BasePrice
	checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
		if z.ID == 8 {
			return Stop{}, failure
		}
		return original(ctx, z, pos, road, class)
	}
	if got, err := p.ClassifyAccess(t.Context(), checks); got != nil || !errors.Is(err, failure) {
		t.Fatalf("partial results: %+v %v", got, err)
	}
	checks.BasePrice = original
	checks.Labels.Supported = ""
	if got, err := p.ClassifyAccess(t.Context(), checks); got != nil || err == nil {
		t.Fatalf("missing label: %+v %v", got, err)
	}
}

func singleWalk(f ValidateAccess) ValidateWalk {
	return func(ctx context.Context, z corridor.Zone, pos StoppingPosition) ([]AccessValidation, error) {
		v, err := f(ctx, z, pos)
		return []AccessValidation{v}, err
	}
}
