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

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
	"github.com/peterstace/simplefeatures/geom"
)

const bridgePlan = `walk	1	%s
site	3	57.7070653	11.9688825	123	57.7067467	11.968826	parking	n	124	unknown
1179958576	57.7067467	11.968826	57.7068477	11.9689099
1179958576	57.7068477	11.9689099	57.7069146	11.9689662
1179958576	57.7069146	11.9689662	57.706924	11.9689626
44500665	57.706924	11.9689626	57.707034	11.9689003
139212861	57.707034	11.9689003	57.7070498	11.9688921
139212861	57.7070498	11.9688921	57.7070653	11.9688825
`

func TestBridgePlan(t *testing.T) {
	data, err := os.ReadFile(extractPath)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	plan := fmt.Sprintf(bridgePlan, digest)
	path := filepath.Join(t.TempDir(), "walk.tsv")
	run := func(plan string) (string, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(plan), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := Run([]string{"-bridge-plan", path, "-load-id", "1", "-expected-sha256", digest, extractPath}, &out)
		return out.String(), err
	}
	out, err := run(plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1179958576", "565429970", "44500665", "1552927795", "139212861", "topology_match", `"load_id":"1"`, fmt.Sprintf(`"plan_sha256":"%x"`, sha256.Sum256([]byte(plan))), fmt.Sprintf(`"pbf_sha256":"%s"`, digest)} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	for name, bad := range map[string]string{
		"missing way": strings.Replace(plan, "44500665", "1", 1),
		"gap":         strings.Replace(plan, "57.706924", "57.706925", 1),
		"skip node":   strings.Replace(plan, "57.7068477\t11.9689099\n1179958576\t57.7068477\t11.9689099\t", "", 1),
		"wrong load":  strings.Replace(plan, "walk\t1", "walk\t2", 1),
	} {
		if out, err := run(bad); err == nil || out != "" {
			t.Errorf("%s: %v %s", name, err, out)
		}
	}
}

func TestBridgeTopology(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"connected", ""},
		{"explicit no", ""},
		{"empty entry", "unsupported bridge tag"},
		{"empty exit", "unsupported bridge tag"},
		{"coincident", "disconnected nodes"},
		{"missing node", "missing node"},
		{"negative bridge", "missing complete"},
		{"missing approach", "missing bridge approach"},
		{"partial deck", "missing complete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAudit(20)
			a.ways[10] = []int64{1, 2}
			a.ways[20] = []int64{4, 3, 2}
			a.ways[30] = []int64{4, 5}
			b := bridgeWalk{tags: map[int64]map[string]string{20: {"bridge": "yes"}}}
			for i, way := range []int64{10, 20, 20, 30} {
				b.spans = append(b.spans, planner.WalkSpan{WayID: way, From: planner.Point{Longitude: float64(i + 1)}, To: planner.Point{Longitude: float64(i + 2)}})
			}
			for id := int64(1); id <= 6; id++ {
				a.nodes[id] = &geom.XY{X: float64(id)}
			}
			switch tc.name {
			case "explicit no":
				b.tags[10] = map[string]string{"bridge": "no"}
			case "empty entry":
				b.tags[10] = map[string]string{"bridge": ""}
			case "empty exit":
				b.tags[30] = map[string]string{"bridge": ""}
			case "coincident":
				a.nodes[6] = a.nodes[2]
				a.ways[10][1] = 6
			case "missing node":
				delete(a.nodes, 3)
			case "negative bridge":
				b.tags[20]["bridge"] = "no"
			case "missing approach":
				b.spans = b.spans[1:]
			case "partial deck":
				a.ways[20] = append(a.ways[20], 6)
			}
			var out bytes.Buffer
			err := b.report(a, json.NewEncoder(&out))
			if tc.want == "" {
				if err != nil || out.Len() == 0 {
					t.Fatalf("expected match, got %v %s", err, out.String())
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
				t.Fatalf("expected %q, got %v %s", tc.want, err, out.String())
			}
		})
	}
}
