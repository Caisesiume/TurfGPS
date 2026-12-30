package obstacleinventory

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/peterstace/simplefeatures/geom"
)

type link struct {
	source, kind string
	id           int64
	shape        geom.Geometry
}

type rings struct {
	outer   []int64
	inner   []int64
	problem string
}

type audit struct {
	phase, remaining int
	links            []link
	nodes            map[int64]*geom.XY
	ways             map[int64][]int64
	relations        map[int64]*rings
}

func newAudit(limit int) *audit {
	return &audit{remaining: limit, nodes: make(map[int64]*geom.XY), ways: make(map[int64][]int64), relations: make(map[int64]*rings)}
}

func readAudit(path, pin string, load int64, expected string, limit int) (*audit, error) {
	if path == "" || pin == "" || load <= 0 || expected == "" {
		return nil, fmt.Errorf("review requires -review, -review-sha256, -load-id and -expected-sha256")
	}
	if _, err := elevation.OpenObstacles(path, pin, planner.AccessLoad{ID: load, SHA256: expected}); err != nil {
		return nil, err
	}
	// The reader keeps its features private. Re-pin the bounded second read
	// before relying on its validated fields.
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != pin {
		return nil, fmt.Errorf("review changed during audit")
	}
	a := newAudit(limit)
	_, body, _ := strings.Cut(strings.TrimSuffix(string(data), "\n"), "\n")
	for line := range strings.SplitSeq(body, "\n") {
		fields := strings.SplitN(line, "\t", 3)
		source := fields[1]
		if !strings.HasPrefix(strings.ToLower(source), "osm:") {
			a.links = append(a.links, link{source: source})
			continue
		}
		if fields[0] == "crossing" {
			return nil, fmt.Errorf("unsupported crossing review link %s", source)
		}
		if err := a.link(source, fields[2]); err != nil {
			return nil, err
		}
	}
	if len(a.nodes)+len(a.ways)+len(a.relations) == 0 {
		return nil, fmt.Errorf("no linked review geometry")
	}
	return a, nil
}

func (a *audit) link(source, wkt string) error {
	prefix, rest, _ := strings.Cut(source, ":")
	kind, num, _ := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(num, 10, 64)
	if prefix != "osm" || err != nil || id <= 0 || decimal(id) != num {
		return fmt.Errorf("invalid typed source %s", source)
	}
	switch kind {
	case "node":
		a.nodes[id] = nil
	case "way":
		a.ways[id] = nil
	case "relation":
		a.relations[id] = nil
	default:
		return fmt.Errorf("unsupported typed source %s", source)
	}
	shape, err := geom.UnmarshalWKT(wkt)
	if err != nil {
		return err
	}
	a.links = append(a.links, link{source, kind, id, shape})
	return nil
}

func (a *audit) Node(n osmpbf.Node) error {
	if a.phase != emit {
		return nil
	}
	if xy, ok := a.nodes[n.ID]; ok {
		if xy != nil {
			return fmt.Errorf("ambiguous node %d", n.ID)
		}
		a.nodes[n.ID] = &geom.XY{X: n.Longitude, Y: n.Latitude}
	}
	return nil
}

func (a *audit) Way(w osmpbf.Way) error {
	if a.phase != collectNodes {
		return nil
	}
	refs, ok := a.ways[w.ID]
	if !ok {
		return nil
	}
	if refs != nil {
		return fmt.Errorf("ambiguous way %d", w.ID)
	}
	if len(w.Nodes) > a.remaining {
		return fmt.Errorf("review reference limit exceeded at way %d", w.ID)
	}
	a.remaining -= len(w.Nodes)
	a.ways[w.ID] = append([]int64{}, w.Nodes...)
	for _, id := range w.Nodes {
		a.nodes[id] = nil
	}
	return nil
}

func (a *audit) Relation(r osmpbf.Relation) error {
	if a.phase != collectMembers {
		return nil
	}
	prev, ok := a.relations[r.ID]
	if !ok {
		return nil
	}
	if prev != nil {
		return fmt.Errorf("ambiguous relation %d", r.ID)
	}
	if len(r.Members) > a.remaining {
		return fmt.Errorf("review reference limit exceeded at relation %d", r.ID)
	}
	a.remaining -= len(r.Members)
	group := &rings{}
	a.relations[r.ID] = group
	if r.ConflictingTags || r.Tags["type"] != "multipolygon" {
		group.problem = "conflicting or unsupported relation"
		return nil
	}
	seen := make(map[int64]bool)
	for _, m := range r.Members {
		if m.Type != osmpbf.MemberWay || m.Ref <= 0 || seen[m.Ref] {
			group.problem = fmt.Sprintf("unsupported or repeated member %s %d", kinds[m.Type], m.Ref)
			return nil
		}
		seen[m.Ref] = true
		switch m.Role {
		case "outer":
			group.outer = append(group.outer, m.Ref)
		case "inner":
			group.inner = append(group.inner, m.Ref)
		default:
			group.problem = "unsupported member role"
			return nil
		}
		a.ways[m.Ref] = nil
	}
	if len(group.outer) == 0 {
		group.problem = "missing outer member"
	}
	return nil
}

func (a *audit) report(out *json.Encoder) error {
	failures := 0
	for _, l := range a.links {
		result := a.compare(l)
		if result != "match" && result != "unlinked" {
			failures++
		}
		status, detail, _ := strings.Cut(result, " ")
		if err := out.Encode(map[string]string{"source": l.source, "status": status, "detail": detail}); err != nil {
			return err
		}
	}
	if failures > 0 {
		return fmt.Errorf("%d unresolved or mismatched review links", failures)
	}
	return nil
}

func (a *audit) compare(l link) string {
	g := l.shape
	switch l.kind {
	case "":
		return "unlinked"
	case "node":
		xy := a.nodes[l.id]
		if xy == nil {
			return "unresolved missing node"
		}
		if !g.IsPoint() {
			return "mismatch expected POINT"
		}
		if g.DumpCoordinates().GetXY(0) != *xy {
			return "mismatch vertex 1"
		}
	case "way":
		if !g.IsLineString() && !g.IsPolygon() {
			return "mismatch expected LINESTRING or POLYGON"
		}
		if g.IsPolygon() && g.MustAsPolygon().NumInteriorRings() != 0 {
			return "mismatch way cannot supply holes"
		}
		return a.checkWay(l.id, "", g.DumpCoordinates(), g.IsPolygon())
	case "relation":
		group := a.relations[l.id]
		if group == nil {
			return "unresolved missing relation"
		}
		if group.problem != "" {
			return "unresolved " + group.problem
		}
		if !g.IsPolygon() {
			return "mismatch expected POLYGON"
		}
		p := g.MustAsPolygon()
		if result := a.checkOuter(group.outer, p.ExteriorRing().Coordinates()); result != "match" {
			return result
		}
		for i, id := range group.inner {
			if a.ways[id] == nil {
				return fmt.Sprintf("unresolved missing inner way %d", id)
			}
			if i >= p.NumInteriorRings() {
				return fmt.Sprintf("mismatch missing hole for inner way %d", id)
			}
			if result := a.checkWay(id, "inner ", p.InteriorRingN(i).Coordinates(), true); result != "match" {
				return result
			}
		}
		if p.NumInteriorRings() != len(group.inner) {
			return "mismatch hole count"
		}
	}
	return "match"
}

func (a *audit) checkWay(id int64, role string, seq geom.Sequence, ring bool) string {
	refs := a.ways[id]
	if refs == nil {
		return fmt.Sprintf("unresolved missing %sway %d", role, id)
	}
	if len(refs) < 2 || ring && (len(refs) < 4 || refs[0] != refs[len(refs)-1]) {
		return fmt.Sprintf("unresolved incomplete %sway %d", role, id)
	}
	if len(refs) != seq.Length() {
		return fmt.Sprintf("mismatch vertex count on %sway %d", role, id)
	}
	for i, node := range refs {
		xy := a.nodes[node]
		if xy == nil {
			return fmt.Sprintf("unresolved missing node %d on %sway %d", node, role, id)
		}
		if *xy != seq.GetXY(i) {
			return fmt.Sprintf("mismatch vertex %d on %sway %d", i+1, role, id)
		}
	}
	return "match"
}

// checkOuter verifies a single simple cycle against the validated polygon.
// Each source edge must occupy one distinct slot in the review ring. A
// vertex can bind only one node ID, even across member boundaries.
func (a *audit) checkOuter(ids []int64, seq geom.Sequence) string {
	if len(ids) == 1 {
		return a.checkWay(ids[0], "outer ", seq, true)
	}
	n := seq.Length() - 1
	if n < 3 || seq.GetXY(0) != seq.GetXY(n) {
		return "mismatch incomplete review ring"
	}
	positions := make(map[geom.XY]int, n)
	for i := range n {
		xy := seq.GetXY(i)
		if _, repeated := positions[xy]; repeated {
			return "unresolved repeated outer vertex"
		}
		positions[xy] = i
	}
	bound := make([]int64, n)
	used := make([]bool, n)
	edges := 0
	for _, id := range ids {
		refs := a.ways[id]
		if refs == nil {
			return fmt.Sprintf("unresolved missing outer way %d", id)
		}
		if len(refs) < 2 || refs[0] == refs[len(refs)-1] {
			return fmt.Sprintf("unresolved invalid split outer way %d", id)
		}
		var prev int
		for i, node := range refs {
			xy := a.nodes[node]
			if node <= 0 || xy == nil {
				return fmt.Sprintf("unresolved missing node %d on outer way %d", node, id)
			}
			pos, ok := positions[*xy]
			if !ok {
				return fmt.Sprintf("mismatch node %d on outer way %d", node, id)
			}
			if bound[pos] != 0 && bound[pos] != node {
				return fmt.Sprintf("unresolved conflicting outer node IDs at vertex %d", pos+1)
			}
			bound[pos] = node
			if i > 0 {
				slot := prev
				if (pos+1)%n == prev {
					slot = pos
				} else if (prev+1)%n != pos {
					return fmt.Sprintf("mismatch edge on outer way %d", id)
				}
				if used[slot] {
					return fmt.Sprintf("unresolved repeated edge on outer way %d", id)
				}
				used[slot] = true
				edges++
			}
			prev = pos
		}
	}
	if edges != n {
		return "mismatch incomplete outer ring"
	}
	return "match"
}
