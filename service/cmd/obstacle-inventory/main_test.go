package obstacleinventory

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

func TestInvalidExpectedSHA256(t *testing.T) {
	valid := strings.Repeat("a", 64)
	for _, value := range []string{"", "abc", valid + "0", valid[:63] + "g", strings.ToUpper(valid), " " + valid} {
		var out bytes.Buffer
		if err := Run([]string{"-expected-sha256=" + value, extractPath}, &out); err == nil || out.Len() != 0 {
			t.Errorf("digest %q wrote %d bytes, error %v", value, out.Len(), err)
		}
	}
}

func TestExpectedSHA256(t *testing.T) {
	data, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	// The last BlobHeader starts with a four-byte length and the type field.
	end := bytes.LastIndex(data, []byte("\x0a\x07OSMData")) - 4
	if end <= 0 {
		t.Fatal("missing data block")
	}
	path := filepath.Join(t.TempDir(), "prefix.osm.pbf")
	if err := os.WriteFile(path, data[:end], 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Run([]string{path}, &out); err != nil || !bytes.HasSuffix(out.Bytes(), fmt.Appendf(nil, "{\"pbf_sha256\":\"%x\"}\n", sha256.Sum256(data[:end]))) {
		t.Fatalf("expected a readable prefix with its own trailer, error %v", err)
	}
	full := fmt.Sprintf("%x", sha256.Sum256(data))
	out.Reset()
	if err := Run([]string{"-expected-sha256", full, path}, &out); err == nil || !strings.Contains(err.Error(), "mismatch") || out.Len() != 0 {
		t.Fatalf("prefix wrote %d bytes, error %v", out.Len(), err)
	}
	out.Reset()
	if err := Run([]string{"-expected-sha256", full, "-expected-sha256", full, extractPath}, &out); err == nil || out.Len() != 0 {
		t.Fatal("accepted duplicate digest")
	}
	if err := Run([]string{"-max-refs=100000", "-expected-sha256=" + full, extractPath}, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out.Bytes(), fmt.Appendf(nil, "{\"pbf_sha256\":\"%s\"}\n", full)) {
		t.Fatal("missing verified trailer")
	}
}

func TestExtract(t *testing.T) {
	data, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := newScan(&out, 100000).run(bytes.NewReader(data), ""); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"way","id":"44500665"`, `"bridge":`, fmt.Sprintf(`"pbf_sha256":"%x"`, sha256.Sum256(data))} {
		if !bytes.Contains(out.Bytes(), []byte(part)) {
			t.Errorf("missing %s", part)
		}
	}
	out.Reset()
	if err := newScan(&out, 1).run(bytes.NewReader(data), ""); err == nil || out.Len() != 0 {
		t.Fatal("expected dependency limit before output")
	}
	if err := newScan(&out, 100000).run(bytes.NewReader(data[:len(data)-1]), ""); err == nil {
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
