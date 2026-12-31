package obstacleinventory

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestRegionalNestedWater(t *testing.T) {
	var out bytes.Buffer
	s := newScan(&out, 20)
	s.region = newRegion(20)
	child := osmpbf.Relation{ID: 6, Members: []osmpbf.Member{
		{Type: osmpbf.MemberWay, Ref: 98, Role: "outer"},
		{Type: osmpbf.MemberNode, Ref: 98, Role: "label"},
		{Type: osmpbf.MemberWay, Ref: 99, Role: "inner"},
		{Type: osmpbf.MemberRelation, Ref: 10, Role: "cycle"},
	}}
	water := osmpbf.Relation{ID: 10, Tags: map[string]string{"natural": "water"}, Members: []osmpbf.Member{
		{Type: osmpbf.MemberRelation, Ref: 6, Role: "inner"},
		{Type: osmpbf.MemberRelation, Ref: 6, Role: "outer"},
		{Type: osmpbf.MemberNode, Ref: 98},
		{Type: osmpbf.MemberWay, Ref: 99},
	}}
	for s.phase = collectMembers; s.phase <= traceGaps; s.phase++ {
		for _, err := range []error{s.Relation(child), s.Relation(water), s.Node(osmpbf.Node{ID: 98})} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.finish("fixture"); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`"role":"inner","via_relation":"6","member_role":"outer","target_kind":"way","target_id":"98","nested_dependency":"untracked"`,
		`"role":"outer","via_relation":"6","member_role":"label","target_kind":"node","target_id":"98","nested_dependency":"present"`,
		`"member_role":"inner","target_kind":"way","target_id":"99","nested_dependency":"missing"`,
		`"member_role":"cycle","target_kind":"relation","target_id":"10","nested_dependency":"untracked"`,
		`"coverage":"unknown"`,
	} {
		if !strings.Contains(out.String(), part) {
			t.Errorf("missing %s", part)
		}
	}
	if strings.Count(out.String(), `"nested_dependency":`) != 8 || strings.Count(out.String(), `"regional_gap":"nested_relation_unresolved"`) != 2 || s.region.Missing["water"] != 1 || s.region.Counts["water"] != 3 {
		t.Fatal(out.String())
	}
}

func TestRegionalNestedLimits(t *testing.T) {
	edge := osmpbf.Member{Type: osmpbf.MemberRelation, Ref: 6}
	water := osmpbf.Relation{ID: 10, Tags: map[string]string{"waterway": "river"}, Members: []osmpbf.Member{edge, edge}}
	if err := newRegion(1).remember(water); err == nil {
		t.Fatal("unbounded repeated water memberships")
	}
	var out bytes.Buffer
	s := newScan(&out, 2)
	s.region = newRegion(2)
	if err := s.region.remember(water); err != nil {
		t.Fatal(err)
	}
	child := osmpbf.Relation{ID: 6, Members: []osmpbf.Member{edge, edge}}
	if err := s.traceRelation(child); err == nil || !strings.Contains(err.Error(), "nested path limit") {
		t.Fatalf("expected path limit, got %v", err)
	}
	if strings.Count(out.String(), `"nested_dependency":`) != 2 {
		t.Fatal(out.String())
	}
}
