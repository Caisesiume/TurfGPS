package planner

import (
	"context"
	"math/big"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

func admittedRoad(_ context.Context, pos StoppingPosition) (StoppingRoad, error) {
	return StoppingRoad{WayID: pos.Feature.OSMID, ClassAdmitted: true, EstablishedLimitKPH: strings.TrimSpace(maxStoppingSpeed)}, nil
}

func roadFixture(t *testing.T) (StoppingRoadPolicy, string) {
	t.Helper()
	maximum := strings.TrimSpace(maxStoppingSpeed)
	policy, err := ParseStoppingRoadPolicy(maximum, "fixture")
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
				p := Promotion{Zones: []corridor.Zone{{ID: 7}}}
				checks := fixtureChecks(t, map[int32]AccessClass{7: class})
				checks.RoadPolicy = policy
				checks.Road = func(context.Context, StoppingPosition) (StoppingRoad, error) {
					return StoppingRoad{WayID: 1, ClassAdmitted: tc.class, EstablishedLimitKPH: tc.limit}, nil
				}
				retried := false
				checks.WalkingPosition = func(context.Context, corridor.Zone, StoppingPosition) (StopFeature, *Point, error) {
					retried = true
					return StopFeature{}, nil, nil
				}
				checks.Price = func(context.Context, corridor.Zone, StoppingPosition, AccessClass) (Stop, error) {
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
		checks.RoadPolicy = policy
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
		checks.Road = func(_ context.Context, pos StoppingPosition) (StoppingRoad, error) {
			calls++
			id := pos.Feature.OSMID
			if sameRoad {
				id = 1
			}
			return StoppingRoad{WayID: id, ClassAdmitted: pos.Feature.OSMID == 2, EstablishedLimitKPH: max}, nil
		}
		p := Promotion{Zones: []corridor.Zone{{ID: 7}}}
		got, err := p.ClassifyAccess(t.Context(), checks)
		if err != nil || len(got) != 1 || calls != 2 {
			t.Fatalf("checks %d, err %v", calls, err)
		}
		pos, ok := got[0].Position()
		if sameRoad {
			if ok || got[0].Class() != AccessUncertain {
				t.Fatal("refused road reentered")
			}
		} else if !ok || pos.At != shops || got[0].Class() != AccessParkAndWalk {
			t.Fatal("missed alternative stop")
		}
	}
}

func testRoadPolicy(t *testing.T) StoppingRoadPolicy { p, _ := roadFixture(t); return p }
func noWalkAlternative(context.Context, corridor.Zone, StoppingPosition) (StopFeature, *Point, error) {
	return StopFeature{}, nil, nil
}
func TestStoppingPolicyMatchesSpecification(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(doc), "## The maximum speed limit for a stopping road")
	section, _, _ = strings.Cut(section, "\n## ")
	match := regexp.MustCompile(`The constant is \*\*([0-9.]+) km/h\*\*`).FindStringSubmatch(section)
	if !ok || len(match) != 2 || match[1] != strings.TrimSpace(maxStoppingSpeed) {
		t.Fatal("regenerate road.max from the calculation specification")
	}
}
