package planner

import (
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestOSMStoppingClass(t *testing.T) {
	t.Parallel()
	policy, maximum := roadFixture(t)
	check := func(tags map[string]string, want bool) {
		t.Helper()
		tags["maxspeed"] = maximum
		road := StoppingRoadFromWay(osmpbf.Way{ID: 1, Tags: tags}, ParkingOrRest)
		if road.ClassAdmitted != want || policy.admits(road) != want {
			t.Errorf("%v at speed ceiling: got %+v, want class %v", tags, road, want)
		}
	}
	for _, class := range []string{"", "road", "unknown", "construction", "footway", "service;trunk", "motorway", "motorway_link", "trunk", "trunk_link", "motorroad", "expressway"} {
		check(map[string]string{"highway": class}, false)
	}
	check(map[string]string{}, false)
	check(map[string]string{"highway": "service", "highway:conditional": "trunk @ (wet)"}, false)
	check(map[string]string{"highway": "primary", "motorroad": "no", "expressway": "yes"}, false)
	for _, class := range []string{"primary", "secondary", "tertiary", "residential", "living_street", "service", "unclassified"} {
		check(map[string]string{"highway": class}, true)
	}
	for _, flag := range []string{"motorroad", "expressway"} {
		for _, value := range []string{"yes", "true", "1", "", "unknown", "no;yes"} {
			check(map[string]string{"highway": "service", flag: value}, false)
		}
		check(map[string]string{"highway": "service", flag: "no"}, true)
		check(map[string]string{"highway": "service", flag: "no", flag + ":forward": "yes"}, false)
	}
}
