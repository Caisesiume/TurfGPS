//go:build valhalla

package accessstore_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/accessload"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #303 AC1–3 and AC9. Move #253's customers marking off the car park.
// Only the access loader sees the variants. The roads and every node stay
// identical to the ones in the CI tiles.
func TestSiteAccessOnCarParkShortcut(t *testing.T) {
	fx := setUp(t)
	ac := ac1Area
	fx.areaPremise(t, ac, true)
	ctx := t.Context()
	_, ring := ac.feature()
	site, aisle, node := areaRel(ac.c), ac.inside(), areaNode(ac.c, 4)
	if _, exists := fx.opl.relations[site]; exists {
		t.Fatalf("relation %d already exists", site)
	}
	// The next ID is already the private spur in access-area-runs.osm.
	// Choose a free way in the actual combined extract for the split ring.
	second := ring + 1
	for {
		if _, exists := fx.opl.ways[second]; !exists {
			break
		}
		second++
	}
	if !slices.Contains(fx.opl.ways[aisle].nodes, node) {
		t.Fatalf("node %d is not on aisle %d", node, aisle)
	}
	onlyKeys(t, "node", node, fx.opl.nodes[node])
	raw, err := fx.routing.Route(ctx, ac.from(), ac.to(), nil)
	if err != nil || !slices.Contains(wayIDs(raw.Edges), aisle) {
		t.Fatalf("want quickest route through %d, got %v (%v)", aisle, wayIDs(raw.Edges), err)
	}

	t.Cleanup(func() { fx.load(t) })
	for _, tc := range []struct {
		name, access, members string
		split                 bool
		kind                  string
		id                    int64
	}{
		{"AC1 perimeter", "customers", fmt.Sprintf("w%d@perimeter", ring), false, "area", ring},
		{"AC2 member aisle", "customers", fmt.Sprintf("w%d@", aisle), false, "way", aisle},
		{"AC3 permissive site", "yes", fmt.Sprintf("w%d@perimeter,w%d@", ring, aisle), false, "", 0},
		{"AC3 node only", "customers", fmt.Sprintf("n%d@", node), false, "", 0},
		{"AC9 no hull", "customers", fmt.Sprintf("w%d@,w%d@", ring, second), true, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			rel := fmt.Sprintf("r%d Ttype=site,site=parking,access=%s M%s", site, tc.access, tc.members)
			path := sitePBF(t, ring, second, fx.opl.ways[ring].nodes, tc.split, "", rel)
			rec, err := accessload.LoadFile(ctx, fx.pool, path, &sameFile, nil)
			if err != nil {
				t.Fatal(err)
			}
			variant := *fx
			variant.tiles = rec.SHA256
			hits, err := fx.store.Crossings(ctx, raw.Edges)
			if err != nil {
				t.Fatal(err)
			}
			if tc.kind == "" {
				if len(hits) != 0 {
					t.Fatalf("unexpected shortcut crossings %v", hits)
				}
				// Neither open half is an area. Require both to be marked
				// so ignoring the entire site cannot pass the no-hull case.
				wantWays := 0
				if tc.split {
					wantWays = 2
				}
				var ways, markedHalves, areas, barriers, members int
				err := fx.pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM public.access_way WHERE way_id = ANY($1)),
       (SELECT count(*) FROM public.access_way WHERE way_id = ANY($1) AND way_id <> $4 AND marked),
       (SELECT count(*) FROM public.access_area WHERE (osm_type='w' AND osm_id = ANY($1)) OR (osm_type='r' AND osm_id=$2)),
       (SELECT count(*) FROM public.access_barrier WHERE node_id=$3),
       (SELECT count(*) FROM public.access_site_member WHERE site_id=$2)`,
					[]int64{ring, second, aisle}, site, node, aisle).Scan(&ways, &markedHalves, &areas, &barriers, &members)
				if err != nil {
					t.Fatal(err)
				}
				if ways != wantWays || markedHalves != wantWays || areas != 0 || barriers != 0 || (tc.access == "yes" && members != 0) {
					t.Errorf("got ways=%d marked halves=%d areas=%d barriers=%d memberships=%d, want only %d member ways and their site evidence", ways, markedHalves, areas, barriers, members, wantWays)
				}
				variant.driven(t, ac.from(), ac.to(), aisle)
				return
			}

			if len(hits) == 0 {
				t.Fatalf("shortcut misses site %d's %s %d", site, tc.kind, tc.id)
			}
			for _, hit := range hits {
				if hit.Kind != tc.kind || hit.OSMType != "w" || hit.OSMID != tc.id {
					t.Fatalf("shortcut also blocked by another marking %v", hit)
				}
			}
			p, _ := variant.avoiding(t)
			j, err := p.Plan(ctx, planner.Request{Origin: ac.from(), Destination: ac.to()})
			if err != nil || len(j.Legs) != 1 {
				t.Fatalf("want one checked leg, got %d (%v)", len(j.Legs), err)
			}
			leg := j.Legs[0]
			want := []int64{areaWay(ac.c, 1), areaWay(ac.c, 6), areaWay(ac.c, 7), areaWay(ac.c, 8), areaWay(ac.c, 5)}
			if ids := wayIDs(leg.Edges); leg.Warned || !slices.Equal(slices.Compact(slices.Clone(ids)), want) {
				t.Fatalf("want public bypass %v, got %v, warned=%v", want, ids, leg.Warned)
			}
			if cs, err := fx.store.Crossings(ctx, leg.Edges); err != nil || len(cs) != 0 {
				t.Fatalf("bypass crosses %v (%v)", cs, err)
			}
		})
	}
}

func sitePBF(t *testing.T, ring, second int64, nodes []int64, split bool, tags, relation string) string {
	t.Helper()
	data, err := os.ReadFile(input(t, envOPL))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	prefix := fmt.Sprintf("w%d ", ring)
	i := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, prefix) })
	if i < 0 || len(nodes) != 5 {
		t.Fatalf("expected a four-sided car park way %d, got %v", ring, nodes)
	}
	refs := make([]string, len(nodes))
	for i, n := range nodes {
		refs[i] = fmt.Sprintf("n%d", n)
	}
	lines[i] = prefix + tags + "N" + strings.Join(refs, ",")
	if split {
		lines[i] = prefix + tags + "N" + strings.Join(refs[:3], ",") +
			fmt.Sprintf("\nw%d N%s", second, strings.Join(refs[2:], ","))
	}
	lines = append(lines, relation+"\n")
	path := filepath.Join(t.TempDir(), "site.osm.pbf")
	cmd := exec.CommandContext(t.Context(), "osmium", "cat", "-F", "opl", "-", "-o", path)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("osmium cat: %v: %s", err, out)
	}
	return path
}
