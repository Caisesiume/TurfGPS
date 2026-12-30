package obstacleinventory

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

const extractPath = "../../internal/valhalla/testdata/goteborg-inom-vallgraven.osm.pbf"

type rejectDigest struct{}

func (rejectDigest) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("pbf_sha256")) {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestRun(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{
		nil, {extractPath, extractPath}, {"-unknown", extractPath},
		{"-max-refs"}, {"-max-refs=bad", extractPath}, {"-max-refs=0", extractPath},
		{"-max-refs=1", extractPath},
	} {
		if err := Run(args, &out); err == nil || out.Len() != 0 {
			t.Fatalf("Run(%q) wrote %d bytes, error %v", args, out.Len(), err)
		}
	}
	if err := Run([]string{"-max-refs", "100000", extractPath}, &out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out.Bytes(), fmt.Appendf(nil, "{\"pbf_sha256\":\"%x\"}\n", sha256.Sum256(data))) {
		t.Fatal("missing final digest")
	}
	if err := Run([]string{extractPath}, rejectDigest{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("final write error = %v", err)
	}
}

func TestExtract(t *testing.T) {
	data, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := inventory(bytes.NewReader(data), &out, 100000); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"way","id":"44500665"`, `"bridge":`, fmt.Sprintf(`"pbf_sha256":"%x"`, sha256.Sum256(data))} {
		if !bytes.Contains(out.Bytes(), []byte(part)) {
			t.Errorf("missing %s", part)
		}
	}
	out.Reset()
	if err := inventory(bytes.NewReader(data), &out, 1); err == nil || out.Len() != 0 {
		t.Fatal("expected dependency limit before output")
	}
	if err := inventory(bytes.NewReader(data[:len(data)-1]), &out, 100000); err == nil {
		t.Fatal("accepted truncated input")
	}
}

func TestWaterMembersAndGaps(t *testing.T) {
	var out bytes.Buffer
	s := newScan(&out, 6)
	// An untagged outer, a missing hole, and a node with the same ID as the hole.
	for s.phase = collectMembers; s.phase <= emit; s.phase++ {
		for _, err := range []error{
			s.Node(osmpbf.Node{ID: 5, Latitude: 57, Longitude: 11}),
			s.Node(osmpbf.Node{ID: 99}),
			s.Way(osmpbf.Way{ID: 2, Nodes: []int64{5, 9007199254740993, 5}}),
			s.Relation(osmpbf.Relation{ID: 3, Tags: map[string]string{"natural": "water", "type": "multipolygon"}, Members: []osmpbf.Member{
				{Type: osmpbf.MemberWay, Ref: 2, Role: "outer"},
				{Type: osmpbf.MemberWay, Ref: 5, Role: "inner"},
				{Type: osmpbf.MemberRelation, Ref: 7, Role: ""},
			}}),
			s.Relation(osmpbf.Relation{ID: 8, ConflictingTags: true}),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.finish("test"); err != nil {
		t.Fatal(err)
	}
	const want = `{"kind":"node","id":"5","tags":null,"lat_lon":[57,11]}
{"kind":"way","id":"2","tags":null,"nodes":["5","9007199254740993","5"]}
{"kind":"relation","id":"3","tags":{"natural":"water","type":"multipolygon"},"members":[{"kind":"way","id":"2","role":"outer"},{"kind":"way","id":"5","role":"inner"},{"kind":"relation","id":"7","role":""}],"gap":"nested_relation_unresolved"}
{"kind":"relation","id":"8","tags":null,"conflicting_tags":true,"gap":"no_members"}
{"id":"9007199254740993","missing":"node"}
{"id":"5","missing":"way"}
{"id":"7","missing":"relation"}
{"pbf_sha256":"test"}
`
	if out.String() != want {
		t.Fatalf("unexpected inventory:\n%s", out.String())
	}
}

func TestCandidates(t *testing.T) {
	for k, v := range map[string]string{
		"waterway": "stream", "natural": "water", "landuse": "reservoir", "barrier": "wall", "railway": "rail",
		"bridge:structure": "arch", "layer": "-1", "tunnel": "yes", "level": "2", "highway": "crossing", "crossing:signals": "yes", "ford": "yes",
	} {
		if !candidate(map[string]string{k: v}) {
			t.Errorf("missed %s=%s", k, v)
		}
	}
	if candidate(map[string]string{"highway": "service", "name": "bridge"}) {
		t.Error("unrelated road selected")
	}
}
