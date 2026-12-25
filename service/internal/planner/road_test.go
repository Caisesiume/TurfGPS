package planner

import (
	"context"
	"math/big"
	"os"

	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func admittedRoad(t *testing.T) func(context.Context, StoppingPosition) (StoppingRoad, error) {
	_, max := roadFixture(t)
	return func(_ context.Context, pos StoppingPosition) (StoppingRoad, error) {
		return StoppingRoad{WayID: pos.DrivingWayID, ClassAdmitted: true, EstablishedLimitKPH: max}, nil
	}
}

func roadFixture(t *testing.T) (StoppingRoadPolicy, string) {
	t.Helper()
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	maximum := stoppingBound(string(spec))
	policy, err := ParseStoppingRoadPolicy(maximum, "fixture", string(spec))
	if err != nil {
		t.Fatal(err)
	}
	return policy, maximum
}

func TestStoppingRoadRefusals(t *testing.T) {
	t.Parallel()
	policy, max := roadFixture(t)
	above := new(big.Rat).Add(positiveDecimal(max), big.NewRat(1, 1)).FloatString(len(max))
	for _, tc := range []struct {
		name  string
		class bool
		limit string
	}{
		{"class at maximum", false, max}, {"too fast", true, above}, {"unknown", true, ""}, {"unresolved", true, "?"},
	} {
		for _, class := range []AccessClass{AccessParkAndWalk, AccessDirectRoad} {
			t.Run(tc.name, func(t *testing.T) {
				p := Promotion{resolve: fixtureDrive, stopping: policy, direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
				checks := fixtureChecks(t, map[int32]AccessClass{7: class})

				checks.road = func(context.Context, StoppingPosition) (StoppingRoad, error) {
					return StoppingRoad{WayID: 1, ClassAdmitted: tc.class, EstablishedLimitKPH: tc.limit}, nil
				}
				retried := false
				checks.WalkingPosition = func(context.Context, corridor.Zone, StoppingPosition) (StopFeature, *Point, error) {
					retried = true
					return StopFeature{}, nil, nil
				}
				checks.BasePrice = func(context.Context, corridor.Zone, StoppingPosition, StoppingRoad, AccessClass) (Stop, error) {
					t.Fatal("priced refused road")
					return Stop{}, nil
				}
				got, err := p.ClassifyAccess(t.Context(), checks)
				if err != nil || len(got) != 1 || got[0].Class() != AccessUncertain || retried != (class == AccessDirectRoad) {
					t.Fatalf("class %v, retry %t: %+v %v", class, retried, got, err)
				}
			})
		}
	}
}

func TestStoppingRoadFallbackRechecksPosition(t *testing.T) {
	t.Parallel()
	policy, max := roadFixture(t)
	for _, sameRoad := range []bool{false, true} {
		checks := fixtureChecks(t, map[int32]AccessClass{7: AccessParkAndWalk})
		price := checks.BasePrice
		priced := false
		checks.BasePrice = func(ctx context.Context, z corridor.Zone, pos StoppingPosition, road StoppingRoad, class AccessClass) (Stop, error) {
			if sameRoad || priced || road.WayID != 2 || pos.DrivingWayID != road.WayID || class != AccessParkAndWalk || !policy.admits(road) {
				t.Fatalf("wrong replacement evidence %+v on %+v", road, pos)
			}
			priced = true
			return price(ctx, z, pos, road, class)
		}

		checks.Identify = func(context.Context, corridor.Zone) (StopFeature, *Point, error) {
			return StopFeature{Kind: MappedLayBy, OSMType: "n", OSMID: 1, Restriction: NoRestrictionRecorded}, &Point{}, nil
		}
		checks.WalkingPosition = func(_ context.Context, _ corridor.Zone, prev StoppingPosition) (StopFeature, *Point, error) {
			if prev.Feature.OSMID != 1 {
				t.Fatal("lost rejected position")
			}
			at := shops
			return StopFeature{Kind: MappedParking, OSMType: "w", OSMID: 2, Restriction: NoRestrictionRecorded}, &at, nil
		}
		calls := 0
		checks.road = func(_ context.Context, pos StoppingPosition) (StoppingRoad, error) {
			calls++
			id := pos.Feature.OSMID
			if sameRoad {
				id = 1
			}
			class := "trunk_link"
			if pos.Feature.OSMID == 2 {
				class = "service"
			}
			return StoppingRoadFromWay(osmpbf.Way{ID: id, Tags: map[string]string{"highway": class, "maxspeed": max}}, ParkingOrRest), nil
		}
		p := Promotion{resolve: fixtureDrive, stopping: policy, direct: testDirectTolerance(t), Zones: []corridor.Zone{{ID: 7}}}
		got, err := p.ClassifyAccess(t.Context(), checks)
		if err != nil || len(got) != 1 || calls != 2 {
			t.Fatalf("checks %d, err %v", calls, err)
		}
		pos, ok := got[0].Position()
		if sameRoad {
			if ok || got[0].Class() != AccessUncertain {
				t.Fatal("refused road reentered")
			}
		} else if !priced || !ok || pos.At != shops || got[0].Class() != AccessParkAndWalk {
			t.Fatal("missed alternative stop")
		}
	}
}

func testRoadPolicy(t *testing.T) StoppingRoadPolicy { p, _ := roadFixture(t); return p }
func noWalkAlternative(context.Context, corridor.Zone, StoppingPosition) (StopFeature, *Point, error) {
	return StopFeature{}, nil, nil
}
func TestStoppingPolicyRequiresUniqueBound(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	spec := string(doc)
	max := stoppingBound(spec)
	for _, bad := range []string{"", spec + spec, strings.ReplaceAll(spec, "The constant is", "Unknown")} {
		if _, err := ParseStoppingRoadPolicy(max, "fixture", bad); err == nil {
			t.Fatal("missing or ambiguous policy accepted")
		}
	}
}

func TestStoppingMaximumBindsPromotion(t *testing.T) {
	t.Parallel()
	full, limit := roadFixture(t)
	doc, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	tighter := new(big.Rat).Quo(positiveDecimal(limit), big.NewRat(2, 1)).FloatString(len(limit) + 1)
	tight, err := ParseStoppingRoadPolicy(tighter, "decision", string(doc))
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range []AccessClass{AccessDirectRoad, AccessParkAndWalk} {
		for _, tc := range []struct {
			policy StoppingRoadPolicy
			limit  string
			want   AccessClass
		}{{full, limit, class}, {tight, limit, AccessUncertain}, {tight, tighter, class}, {StoppingRoadPolicy{}, limit, AccessUncertain}} {
			zones := []corridor.Zone{{ID: 7}}
			p, req := promotionFixture(t, zones, nil, nil)
			p.direct = testDirectTolerance(t)
			setTestCap(t, p, len(zones))
			if tc.policy.maximum != nil {
				if err := WithStoppingRoadPolicy(tc.policy)(p); err != nil {
					t.Fatal(err)
				}
			}
			batch, err := p.Promote(t.Context(), req, nil)
			if err != nil {
				t.Fatal(err)
			}
			checks := fixtureChecks(t, map[int32]AccessClass{7: class})
			checks.road = func(_ context.Context, pos StoppingPosition) (StoppingRoad, error) {
				return StoppingRoad{WayID: pos.Feature.OSMID, ClassAdmitted: true, EstablishedLimitKPH: tc.limit}, nil
			}
			got, err := batch[0].ClassifyAccess(t.Context(), checks)
			if tc.policy.maximum == nil {
				if err == nil || got != nil {
					t.Fatal("classified without deployment policy")
				}
				continue
			}
			if err != nil || len(got) != 1 || got[0].Class() != tc.want {
				t.Fatalf("branch %v expected %v, got %v %v", class, tc.want, got, err)
			}
		}
	}
}
