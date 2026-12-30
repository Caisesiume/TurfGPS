// Package obstacleinventory lists source observations for offline human review.
package obstacleinventory

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

// Run writes JSON lines ending with the source digest. Discard output on error.
func Run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("obstacle-inventory", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	regional := flags.Bool("regional-gaps", false, "trace regional inventory gaps to candidate parents")
	limit := flags.Int("max-refs", 5000000, "maximum distinct typed dependencies")
	var review, pin, loadID, plan string
	for name, target := range map[string]*string{"bridge-plan": &plan, "review": &review, "review-sha256": &pin, "load-id": &loadID} {
		flags.Func(name, "review publication parameter", func(value string) error {
			if value == "" || *target != "" {
				return fmt.Errorf("supply -%s once with a nonempty value", name)
			}
			*target = value
			return nil
		})
	}
	var expected string
	flags.Func("expected-sha256", "lowercase SHA-256 of the complete PBF", func(value string) error {
		if expected != "" {
			return fmt.Errorf("supply the expected digest only once")
		}
		if len(value) != 2*sha256.Size || strings.ToLower(value) != value {
			return fmt.Errorf("expected 64 lowercase hexadecimal digits")
		}
		if _, err := hex.DecodeString(value); err != nil {
			return err
		}
		expected = value
		return nil
	})
	const usage = "usage: turfgps obstacle-inventory [-regional-gaps] [-max-refs N] [-expected-sha256 HEX] [(-review TSV -review-sha256 HEX | -bridge-plan TSV) -load-id N] extract.osm.pbf"
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w: %s", err, usage)
	}
	if flags.NArg() != 1 || *limit < 1 {
		return fmt.Errorf("%s", usage)
	}
	f, err := os.Open(flags.Arg(0))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	buf := bufio.NewWriter(out)
	s := newScan(buf, *limit)
	if *regional {
		s.region = newRegion(*limit)
	}
	if plan != "" && (*regional || review != "" || pin != "") {
		return fmt.Errorf("-bridge-plan requires a separate scan")
	}
	if plan != "" || review != "" || pin != "" || loadID != "" {
		load, parseErr := strconv.ParseInt(loadID, 10, 64)
		if parseErr != nil || load <= 0 || decimal(load) != loadID {
			return fmt.Errorf("audit requires a canonical positive -load-id")
		}
		if plan != "" {
			s.audit = newAudit(*limit)
			s.bridge, err = readBridgePlan(plan, load, expected, s.audit)
		} else {
			s.audit, err = readAudit(review, pin, load, expected, *limit)
		}
		if err != nil {
			return err
		}
	}
	err = s.run(f, expected)
	if flushErr := buf.Flush(); flushErr != nil {
		return flushErr
	}
	return err
}

func candidate(tags map[string]string) bool {
	for key, value := range tags {
		if tagClass(key, value) != 0 {
			return true
		}
	}
	return false
}

func tagClass(key, value string) int {
	if osmpbf.LevelTag(key) {
		return contextTag
	}
	family, _, _ := strings.Cut(key, ":")
	switch family {
	case "water", "waterway", "wetland":
		return waterTag
	case "barrier", "railway":
		return obstacleTag
	case "crossing", "ford":
		return contextTag
	case "man_made":
		if oneOf(value, "dyke", "breakwater", "groyne", "embankment", "bridge", "pier") {
			return obstacleTag
		}
	case "natural":
		if oneOf(value, "water", "coastline", "wetland", "bay", "strait") {
			return waterTag
		}
		if oneOf(value, "cliff") {
			return obstacleTag
		}
	case "landuse":
		if oneOf(value, "reservoir", "basin", "salt_pond") {
			return waterTag
		}
	case "highway":
		if oneOf(value, "crossing", "ford") {
			return contextTag
		}
	case "type":
		if value == "waterway" {
			return waterTag
		}
	}
	return 0
}

func oneOf(value string, choices ...string) bool {
	for _, part := range strings.Split(value, ";") {
		if slices.Contains(choices, strings.TrimSpace(part)) {
			return true
		}
	}
	return false
}

const (
	collectMembers = iota
	collectNodes
	emit
	traceGaps
)

var kinds = [...]string{"node", "way", "relation"}

type scan struct {
	bridge    *bridgeWalk
	region    *region
	audit     *audit
	phase     int
	remaining int
	refs      [3]map[int64]bool
	out       *json.Encoder
}

func newScan(w io.Writer, limit int) *scan {
	s := &scan{remaining: limit, out: json.NewEncoder(w)}
	for i := range s.refs {
		s.refs[i] = make(map[int64]bool)
	}
	return s
}

// Re-read instead of retaining the extract or assuming nodes precede ways.
// Only the emit pass writes objects. The digest trailer commits to all reads.
func inventory(f io.ReadSeeker, w io.Writer, limit int, expected string) error {
	return newScan(w, limit).run(f, expected)
}

func (s *scan) run(f io.ReadSeeker, expected string) error {
	var digest string
	last := emit
	if s.region != nil {
		last = traceGaps
	}
	for s.phase = collectMembers; s.phase <= last; s.phase++ {
		if s.audit != nil {
			s.audit.phase = s.phase
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		hash := sha256.New()
		if err := osmpbf.Read(io.TeeReader(f, hash), s); err != nil {
			return fmt.Errorf("pass %d: %w", s.phase+1, err)
		}
		current := fmt.Sprintf("%x", hash.Sum(nil))
		if s.phase == collectMembers && expected != "" && current != expected {
			return fmt.Errorf("PBF SHA-256 mismatch: expected %s, got %s", expected, current)
		}
		if digest != "" && current != digest {
			return fmt.Errorf("PBF changed during scan")
		}
		digest = current
	}
	return s.finish(digest)
}

func (s *scan) require(kind osmpbf.MemberType, id int64) error {
	if _, exists := s.refs[kind][id]; !exists {
		if s.remaining == 0 {
			return fmt.Errorf("dependency limit exceeded at %s %d", kinds[kind], id)
		}
		s.remaining--
		s.refs[kind][id] = false
	}
	return nil
}

func (s *scan) finish(digest string) error {
	for i, refs := range s.refs {
		var missing []int64
		for id, seen := range refs {
			if !seen {
				missing = append(missing, id)
			}
		}
		slices.Sort(missing)
		for _, id := range missing {
			if err := s.out.Encode(map[string]string{"missing": kinds[i], "id": decimal(id)}); err != nil {
				return err
			}
		}
	}
	if s.region != nil {
		if err := s.out.Encode(s.region); err != nil {
			return err
		}
	}
	if s.audit != nil {
		if s.bridge != nil {
			if err := s.bridge.report(s.audit, s.out); err != nil {
				return err
			}
		} else if err := s.audit.report(s.out); err != nil {
			return err
		}
	}
	return s.out.Encode(map[string]string{"pbf_sha256": digest})
}

type member struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Role string `json:"role"`
}

type object struct {
	Kind     string            `json:"kind"`
	ID       string            `json:"id"`
	Tags     map[string]string `json:"tags"`
	LatLon   *[2]float64       `json:"lat_lon,omitempty"`
	Nodes    []string          `json:"nodes,omitempty"`
	Members  []member          `json:"members,omitempty"`
	Conflict bool              `json:"conflicting_tags,omitempty"`
	Gap      string            `json:"gap,omitempty"`
}

func decimal(id int64) string { return strconv.FormatInt(id, 10) }

func (s *scan) selected(kind osmpbf.MemberType, id int64, tags map[string]string) bool {
	if _, needed := s.refs[kind][id]; needed {
		if s.phase == emit {
			s.refs[kind][id] = true
		}
		return true
	}
	return candidate(tags)
}

func (*scan) Header(osmpbf.Header) error { return nil }

func (s *scan) Node(n osmpbf.Node) error {
	if s.phase == traceGaps {
		return nil
	}
	if s.audit != nil {
		if s.phase == emit {
			s.selected(osmpbf.MemberNode, n.ID, nil)
		}
		return s.audit.Node(n)
	}
	if s.phase != emit || !s.selected(osmpbf.MemberNode, n.ID, n.Tags) {
		return nil
	}
	return s.out.Encode(object{Kind: "node", ID: decimal(n.ID), Tags: n.Tags, LatLon: &[2]float64{n.Latitude, n.Longitude}})
}

func (s *scan) Way(w osmpbf.Way) error {
	if s.phase == traceGaps {
		return s.traceWay(w)
	}
	if s.audit != nil {
		if s.bridge != nil {
			if _, wanted := s.audit.ways[w.ID]; wanted && s.phase == collectNodes {
				s.bridge.tags[w.ID] = w.Tags
			}
			return s.audit.Way(w)
		}
		if err := s.audit.Way(w); err != nil {
			return err
		}
	}
	if s.phase == collectMembers || !s.selected(osmpbf.MemberWay, w.ID, w.Tags) {
		return nil
	}
	if s.phase == collectNodes {
		for _, id := range w.Nodes {
			if err := s.require(osmpbf.MemberNode, id); err != nil {
				return err
			}
		}
		return nil
	}
	if s.audit != nil {
		return nil
	}
	row := object{Kind: "way", ID: decimal(w.ID), Tags: w.Tags, Nodes: make([]string, len(w.Nodes))}
	if len(w.Nodes) < 2 {
		row.Gap = "too_few_nodes"
	}
	for i, id := range w.Nodes {
		row.Nodes[i] = decimal(id)
	}
	return s.out.Encode(row)
}

func (s *scan) Relation(r osmpbf.Relation) error {
	if s.phase == traceGaps {
		return s.traceRelation(r)
	}
	if s.audit != nil {
		if s.bridge != nil {
			return nil
		}
		if err := s.audit.Relation(r); err != nil {
			return err
		}
	}
	if s.phase == collectNodes {
		return nil
	}
	if s.phase == collectMembers {
		if !r.ConflictingTags && !candidate(r.Tags) {
			return nil
		}
		if s.region != nil {
			if err := s.region.remember(r); err != nil {
				return err
			}
		}
		for _, m := range r.Members {
			if err := s.require(m.Type, m.Ref); err != nil {
				return err
			}
		}
		return nil
	}
	if !s.selected(osmpbf.MemberRelation, r.ID, r.Tags) && !r.ConflictingTags {
		return nil
	}
	if s.audit != nil {
		return nil
	}
	row := object{Kind: "relation", ID: decimal(r.ID), Tags: r.Tags, Conflict: r.ConflictingTags, Members: make([]member, len(r.Members))}
	if len(r.Members) == 0 {
		row.Gap = "no_members"
	}
	for i, m := range r.Members {
		row.Members[i] = member{kinds[m.Type], decimal(m.Ref), m.Role}
		if m.Type == osmpbf.MemberRelation {
			row.Gap = "nested_relation_unresolved"
		}
	}
	return s.out.Encode(row)
}
