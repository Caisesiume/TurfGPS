package obstacleinventory

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestRegionalGapsCLI(t *testing.T) {
	var out bytes.Buffer
	if err := Run([]string{"-regional-gaps", extractPath}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"regional_gaps"`) || !strings.Contains(out.String(), `"coverage":"unknown"`) {
		t.Fatal("missing regional report")
	}
}

func TestRegionalPaths(t *testing.T) {
	var out bytes.Buffer
	s := newScan(&out, 20)
	s.region = newRegion(20)
	s.audit = newAudit(20)
	if err := s.audit.link("osm:node:5", "POINT (1 2)"); err != nil {
		t.Fatal(err)
	}
	water := osmpbf.Relation{ID: 10, Tags: map[string]string{"natural": "water", "type": "multipolygon", "layer": "0", "water": "lake"}, Members: []osmpbf.Member{
		{Type: osmpbf.MemberWay, Ref: 2, Role: "outer"},
		{Type: osmpbf.MemberWay, Ref: 5, Role: "inner"},
		{Type: osmpbf.MemberRelation, Ref: 6, Role: "inner"},
		{Type: osmpbf.MemberRelation, Ref: 7, Role: "outer"},
	}}
	context := osmpbf.Relation{ID: 11, Tags: map[string]string{"level": "1"}, Members: []osmpbf.Member{{Type: osmpbf.MemberWay, Ref: 2}}}
	for s.phase = collectMembers; s.phase <= traceGaps; s.phase++ {
		s.audit.phase = s.phase
		for _, err := range []error{
			s.Way(osmpbf.Way{ID: 2, Nodes: []int64{5, 9, 5}}),
			s.Way(osmpbf.Way{ID: 3, Nodes: []int64{5}, Tags: map[string]string{"barrier": "wall"}}),
			s.Way(osmpbf.Way{ID: 4, Nodes: []int64{5, 99}}),
			s.Relation(water), s.Relation(context),
			s.Relation(osmpbf.Relation{ID: 6, Members: []osmpbf.Member{{Type: osmpbf.MemberWay, Ref: 98}}}),
			s.Node(osmpbf.Node{ID: 5, Longitude: 1, Latitude: 2}),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.finish("test"); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`"id":"10","relation_type":"multipolygon","class":"water","key":"natural","value":"water"},"role":"inner","regional_gap":"missing","target_kind":"way","target_id":"5"`,
		`"role":"outer","regional_gap":"missing","target_kind":"node","target_id":"9","via_way":"2"`,
		`"role":"inner","regional_gap":"nested_relation_unresolved","target_kind":"relation","target_id":"6"`,
		`"regional_gap":"missing","target_kind":"relation","target_id":"7"`,
		`"regional_gap":"too_few_nodes","target_kind":"way","target_id":"3"`,
		`"distinct_missing":{"conflict":0,"context":0,"obstacle":0,"shared":1,"water":2}`,
		`"regional_gaps":{"conflict":0,"context":1,"obstacle":1,"water":4}`,
		`"coverage":"unknown"`, `"status":"match"`,
	} {
		if !strings.Contains(out.String(), part) {
			t.Errorf("missing %s in %s", part, out.String())
		}
	}
	if err := newRegion(1).remember(water); err == nil {
		t.Fatal("unbounded memberships")
	}
}

func TestRegionalConflictsStayUnclassified(t *testing.T) {
	var out bytes.Buffer
	s := newScan(&out, 1)
	s.region = newRegion(1)
	r := osmpbf.Relation{ID: 1, Tags: map[string]string{"natural": "water"}, ConflictingTags: true}
	if err := s.traceRelation(r); err != nil {
		t.Fatal(err)
	}
	if s.region.Counts["conflict"] != 2 || strings.Contains(out.String(), "water") || !strings.Contains(out.String(), "no_members") || !strings.Contains(out.String(), "conflicting_tags") {
		t.Fatal(out.String())
	}
}
