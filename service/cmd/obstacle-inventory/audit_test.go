package obstacleinventory

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
)

func TestReviewGeometryAudit(t *testing.T) {
	a := newAudit(20)
	for id, wkt := range map[string]string{
		"osm:node:5":     "POINT (11 57)",
		"osm:way:2":      "LINESTRING (11 57, 13 57, 11 58, 11 57)",
		"osm:relation:2": "POLYGON ((11 57, 12 57, 11 58, 11 57))",
	} {
		if err := a.link(id, wkt); err != nil {
			t.Fatal(err)
		}
	}
	for a.phase = collectMembers; a.phase <= emit; a.phase++ {
		for _, err := range []error{
			a.Node(osmpbf.Node{ID: 5, Longitude: 11, Latitude: 57}),
			a.Node(osmpbf.Node{ID: 6, Longitude: 12, Latitude: 57}),
			a.Node(osmpbf.Node{ID: 7, Longitude: 11, Latitude: 58}),
			a.Way(osmpbf.Way{ID: 2, Nodes: []int64{5, 6, 7, 5}}),
			a.Relation(osmpbf.Relation{ID: 2, Tags: map[string]string{"natural": "water", "type": "multipolygon"}, Members: []osmpbf.Member{
				{Type: osmpbf.MemberWay, Ref: 2, Role: "outer"},
				{Type: osmpbf.MemberWay, Ref: 5, Role: "inner"},
			}}),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	var out bytes.Buffer
	if err := a.report(json.NewEncoder(&out)); err == nil {
		t.Fatal("accepted incomplete review")
	}

	want := map[string]string{"osm:node:5": "match", "osm:way:2": "mismatch vertex 2 on way 2", "osm:relation:2": "unresolved missing inner way 5"}
	d := json.NewDecoder(&out)
	for range 3 {
		var row map[string]string
		if err := d.Decode(&row); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(row["status"]+" "+row["detail"]) != want[row["source"]] {
			t.Errorf("unexpected diagnostic %v", row)
		}
		delete(want, row["source"])
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestReviewCLI(t *testing.T) {
	for _, name := range []string{"-review", "-review-sha256", "-load-id"} {
		if err := Run([]string{name, "1", name, "2", extractPath}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "once") {
			t.Errorf("duplicate %s: %v", name, err)
		}
	}
	data, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	var inventoryOut bytes.Buffer
	if err := Run([]string{extractPath}, &inventoryOut); err != nil {
		t.Fatal(err)
	}
	var node object
	dec := json.NewDecoder(&inventoryOut)
	for node.LatLon == nil {
		if err := dec.Decode(&node); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "review.tsv")
	run := func(id, wkt, pin string) (string, error) {
		body := fmt.Sprintf("obstacles-v1\t8\t%s\t2\ncoverage\tsheet\tPOLYGON ((10 55,14 55,14 60,10 55))\nunknown\t%s\t%s\n", digest, id, wkt)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if pin == "" {
			pin = fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
		}
		var out bytes.Buffer
		err := Run([]string{"-review", path, "-review-sha256", pin, "-load-id", "8", "-expected-sha256", digest, extractPath}, &out)
		return out.String(), err
	}
	id := "osm:node:" + node.ID
	point := fmt.Sprintf("POINT (%v %v)", node.LatLon[1], node.LatLon[0])
	if out, err := run(id, point, ""); err != nil || !strings.Contains(out, digest) || !strings.Contains(out, `"status":"match"`) || !strings.Contains(out, `"status":"unlinked"`) {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := run(id, "POINT (1 2)", ""); err == nil || strings.Contains(out, digest) || !strings.Contains(out, `"status":"mismatch"`) {
		t.Fatalf("%v %s", err, out)
	}
	for _, bad := range []string{"sheet", "unlinked", "osm:5", "osm:node:05", "osm:way:9223372036854775808", "OSM:node:1"} {
		if out, err := run(bad, point, ""); err == nil || out != "" {
			t.Errorf("accepted %q", bad)
		}
	}
	if out, err := run(id, point, digest); err == nil || out != "" {
		t.Fatal("accepted wrong review digest")
	}
}

func TestReviewRings(t *testing.T) {
	const outer = "(0 0, 5 0, 0 5, 0 0)"
	const hole = "(1 1, 2 1, 1 2, 1 1)"
	a := newAudit(10)
	if err := a.link("osm:relation:1", "POLYGON ("+outer+", "+hole+")"); err != nil {
		t.Fatal(err)
	}
	r := osmpbf.Relation{ID: 1, Tags: map[string]string{"type": "multipolygon"}, Members: []osmpbf.Member{
		{Type: osmpbf.MemberWay, Ref: 1, Role: "outer"},
		{Type: osmpbf.MemberWay, Ref: 2, Role: "inner"},
	}}
	if err := a.Relation(r); err != nil {
		t.Fatal(err)
	}
	if err := a.Relation(r); err == nil {
		t.Fatal("duplicate relation")
	}
	a.phase = collectNodes
	for i, refs := range [][]int64{{1, 2, 3, 1}, {4, 5, 6, 4}} {
		w := osmpbf.Way{ID: int64(i + 1), Nodes: refs}
		if err := a.Way(w); err != nil {
			t.Fatal(err)
		}
		if err := a.Way(w); err == nil {
			t.Fatal("duplicate way")
		}
	}
	a.phase = emit
	for i, xy := range [][2]float64{{0, 0}, {5, 0}, {0, 5}, {1, 1}, {2, 1}, {1, 2}} {
		n := osmpbf.Node{ID: int64(i + 1), Longitude: xy[0], Latitude: xy[1]}
		if err := a.Node(n); err != nil {
			t.Fatal(err)
		}
		if err := a.Node(n); err == nil {
			t.Fatal("duplicate node")
		}
	}
	l := a.links[0]
	if got := a.compare(l); got != "match" {
		t.Fatal(got)
	}
	a.ways[2] = []int64{4, 6, 5, 4}
	if got := a.compare(l); got != "mismatch vertex 2 on inner way 2" {
		t.Fatal(got)
	}
	a.ways[2] = []int64{4, 5, 6, 3}
	if got := a.compare(l); got != "unresolved incomplete inner way 2" {
		t.Fatal(got)
	}
	a.ways[2] = []int64{4, 5, 6, 4}
	delete(a.nodes, 6)
	if got := a.compare(l); got != "unresolved missing node 6 on inner way 2" {
		t.Fatal(got)
	}
	b := newAudit(1)
	if err := b.link("osm:relation:1", "POLYGON ("+outer+")"); err != nil {
		t.Fatal(err)
	}
	if err := b.Relation(r); err == nil {
		t.Fatal("reference limit")
	}
	if got := a.compare(b.links[0]); got != "mismatch missing hole for inner way 2" {
		t.Fatal(got)
	}
}

func TestReviewKeepsInventoryGaps(t *testing.T) {
	var out bytes.Buffer
	s := newScan(&out, 2)
	s.audit = newAudit(2)
	if err := s.audit.link("osm:node:1", "POINT (1 2)"); err != nil {
		t.Fatal(err)
	}
	for s.phase = collectMembers; s.phase <= emit; s.phase++ {
		s.audit.phase = s.phase
		if err := s.Node(osmpbf.Node{ID: 1, Longitude: 1, Latitude: 2}); err != nil {
			t.Fatal(err)
		}
		if err := s.Way(osmpbf.Way{ID: 1, Nodes: []int64{1, 2}, Tags: map[string]string{"waterway": "stream"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.finish("test"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), `{"id":"2","missing":"node"}`) {
		t.Fatal(out.String())
	}
}
