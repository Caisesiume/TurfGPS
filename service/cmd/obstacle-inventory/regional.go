package obstacleinventory

import (
	"fmt"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// Ordering chooses one reproducible tag example, never an access decision.
const (
	contextTag = iota + 1
	obstacleTag
	waterTag
)

type parent struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Type  string `json:"relation_type,omitempty"`
	Class string `json:"class"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
}

func evidence(kind string, id int64, tags map[string]string, conflict bool) parent {
	p := parent{Kind: kind, ID: decimal(id)}
	if conflict {
		p.Class = "conflict"
		return p
	}
	if kind == "relation" {
		p.Type = tags["type"]
	}
	best := 0
	for k, v := range tags {
		c := tagClass(k, v)
		if c > best || c == best && c != 0 && k < p.Key {
			best, p.Key, p.Value = c, k, v
		}
	}
	p.Class = [...]string{"", "context", "obstacle", "water"}[best]
	return p
}

type membership struct {
	Parent *parent `json:"parent"`
	Role   string  `json:"role"`
}

type target struct {
	kind string
	id   int64
}

type region struct {
	Missing      map[string]int `json:"distinct_missing"`
	classes      map[target]string
	Counts       map[string]int `json:"regional_gaps"`
	Coverage     string         `json:"coverage"`
	remaining    int
	ways         map[int64][]membership
	waterParents map[int64][]membership
	pathsLeft    int
}

func newRegion(limit int) *region {
	return &region{
		Missing:      map[string]int{"water": 0, "obstacle": 0, "context": 0, "conflict": 0, "shared": 0},
		classes:      make(map[target]string),
		Counts:       map[string]int{"water": 0, "obstacle": 0, "context": 0, "conflict": 0},
		Coverage:     "unknown",
		remaining:    limit,
		ways:         make(map[int64][]membership),
		waterParents: make(map[int64][]membership),
		pathsLeft:    limit,
	}
}

// Preserve all direct relation paths, including shared untagged ring ways.
func (g *region) remember(r osmpbf.Relation) error {
	p := evidence("relation", r.ID, r.Tags, r.ConflictingTags)
	p.Type = strings.Clone(p.Type)
	p.Key, p.Value = strings.Clone(p.Key), strings.Clone(p.Value)
	for _, m := range r.Members {
		index := g.ways
		if m.Type == osmpbf.MemberRelation && p.Class == "water" {
			index = g.waterParents
		} else if m.Type != osmpbf.MemberWay {
			continue
		}
		if g.remaining == 0 {
			return fmt.Errorf("regional membership limit exceeded at relation %d", r.ID)
		}
		g.remaining--
		index[m.Ref] = append(index[m.Ref], membership{&p, strings.Clone(m.Role)})
	}
	return nil
}

type observation struct {
	membership
	Reason string `json:"regional_gap"`
	Kind   string `json:"target_kind"`
	ID     string `json:"target_id"`
	Via    string `json:"via_way,omitempty"`
}

func (s *scan) record(m membership, reason, kind string, id int64, via string) error {
	g, class := s.region, m.Parent.Class
	g.Counts[class]++
	if reason == "missing" {
		key := target{kind, id}
		prev := g.classes[key]
		switch {
		case prev == "":
			g.classes[key] = class
			g.Missing[class]++
		case prev != class && prev != "shared":
			g.classes[key] = "shared"
			g.Missing[prev]--
			g.Missing["shared"]++
		}
	}
	return s.out.Encode(observation{m, reason, kind, decimal(id), via})
}

// The final pass can distinguish absence from a forward reference, even
// when ways come before nodes. Do not retain node-to-way edges.
func (s *scan) traceWay(w osmpbf.Way) error {
	parents := s.region.ways[w.ID]
	if len(parents) == 0 && !candidate(w.Tags) {
		return nil
	}
	report := func(reason, kind string, id int64) error {
		p := evidence("way", w.ID, w.Tags, false)
		if p.Class != "" {
			if err := s.record(membership{Parent: &p}, reason, kind, id, ""); err != nil {
				return err
			}
		}
		for _, m := range parents {
			if err := s.record(m, reason, kind, id, decimal(w.ID)); err != nil {
				return err
			}
		}
		return nil
	}
	if len(w.Nodes) < 2 {
		if err := report("too_few_nodes", "way", w.ID); err != nil {
			return err
		}
	}
	for _, id := range w.Nodes {
		if !s.refs[osmpbf.MemberNode][id] {
			if err := report("missing", "node", id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *scan) traceRelation(r osmpbf.Relation) error {
	// Even an untagged child can carry dependencies for a water parent.
	if err := s.traceWaterMembers(r); err != nil {
		return err
	}
	p := evidence("relation", r.ID, r.Tags, r.ConflictingTags)
	if p.Class == "" {
		return nil
	}
	if r.ConflictingTags {
		if err := s.record(membership{Parent: &p}, "conflicting_tags", "relation", r.ID, ""); err != nil {
			return err
		}
	}
	if len(r.Members) == 0 {
		return s.record(membership{Parent: &p}, "no_members", "relation", r.ID, "")
	}
	for _, m := range r.Members {
		reason := ""
		if !s.refs[m.Type][m.Ref] {
			reason = "missing"
		} else if m.Type == osmpbf.MemberRelation {
			reason = "nested_relation_unresolved"
		}
		if reason != "" {
			if err := s.record(membership{&p, m.Role}, reason, kinds[m.Type], m.Ref, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// Report one more edge without recursively expanding cycles or changing
// direct gap counts. Only dependencies indexed before emit have known presence.
func (s *scan) traceWaterMembers(r osmpbf.Relation) error {
	g := s.region
	for _, path := range g.waterParents[r.ID] {
		if len(r.Members) > g.pathsLeft {
			return fmt.Errorf("regional nested path limit exceeded at relation %d", r.ID)
		}
		g.pathsLeft -= len(r.Members)
		for _, m := range r.Members {
			status := "untracked"
			if seen, tracked := s.refs[m.Type][m.Ref]; tracked {
				status = "missing"
				if seen {
					status = "present"
				}
			}
			row := struct {
				membership
				Via         string `json:"via_relation"`
				RoleInChild string `json:"member_role"`
				Kind        string `json:"target_kind"`
				ID          string `json:"target_id"`
				Status      string `json:"nested_dependency"`
			}{path, decimal(r.ID), m.Role, kinds[m.Type], decimal(m.Ref), status}
			if err := s.out.Encode(row); err != nil {
				return err
			}
		}
	}
	return nil
}
