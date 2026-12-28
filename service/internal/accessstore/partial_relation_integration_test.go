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

// #310 AC2. Move case 1's private marking from its closed car park way to
// a multipolygon with a second, missing outer. Only the access loader sees
// the variant. All nodes and roads stay identical to the existing tiles.
func TestPartialRelationKeepsLegOffClosedRing(t *testing.T) {
	fx := setUp(t)
	ac := areaCase{c: 1, name: "private car park", tags: map[string]string{"access": "private"}, detour: true}
	fx.areaPremise(t, ac, true)
	ctx := t.Context()
	raw, err := fx.routing.Route(ctx, ac.from(), ac.to(), nil)
	if err != nil || !slices.Contains(wayIDs(raw.Edges), ac.inside()) {
		t.Fatalf("want quickest route through %d, got %v (%v)", ac.inside(), wayIDs(raw.Edges), err)
	}

	_, ring := ac.feature()
	rel, missing := areaRel(ac.c), areaWay(ac.c, 19)
	if _, exists := fx.opl.ways[missing]; exists {
		t.Fatalf("expected way %d to be absent", missing)
	}
	if _, exists := fx.opl.relations[rel]; exists {
		t.Fatalf("relation %d already exists", rel)
	}
	path := partialRelationPBF(t, ring, rel, missing)
	t.Cleanup(func() { fx.load(t) })
	margin := accessload.SkipMargin{Count: 1, Origin: "test: one extra relation missing a way"}
	rec, err := accessload.LoadFile(ctx, fx.pool, path, &margin, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rec.AreasSkipped[accessload.SkipMissingWay] == 0 {
		t.Error("load did not report a missing member way")
	}
	crossings, err := fx.store.Crossings(ctx, raw.Edges)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range crossings {
		if c.Kind != "area" || c.OSMType != "r" || c.OSMID != rel {
			t.Fatalf("shortcut also blocked by another marking: %v", c)
		}
	}
	if len(crossings) == 0 {
		t.Errorf("shortcut misses the retained area of relation %d", rel)
	}

	// Supply the variant's digest to the test planner for this load only.
	variant := *fx
	variant.tiles = rec.SHA256
	p, _ := variant.avoiding(t)
	j, err := p.Plan(ctx, planner.Request{Origin: ac.from(), Destination: ac.to()})
	if err != nil || len(j.Legs) != 1 {
		t.Fatalf("want one checked leg, got %d (%v)", len(j.Legs), err)
	}
	leg := j.Legs[0]
	ids := wayIDs(leg.Edges)
	want := []int64{areaWay(ac.c, 1), areaWay(ac.c, 6), areaWay(ac.c, 7), areaWay(ac.c, 8), areaWay(ac.c, 5)}
	if leg.Warned || !slices.Equal(slices.Compact(slices.Clone(ids)), want) {
		t.Fatalf("want public bypass, got %v, warned=%v", ids, leg.Warned)
	}
	if cs, err := fx.store.Crossings(ctx, leg.Edges); err != nil || len(cs) != 0 {
		t.Fatalf("bypass crosses %v (%v)", cs, err)
	}
}

func partialRelationPBF(t *testing.T, ring, rel, missing int64) string {
	t.Helper()
	data, err := os.ReadFile(input(t, envOPL))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	prefix := fmt.Sprintf("w%d ", ring)
	i := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, prefix) })
	if i < 0 {
		t.Fatalf("missing ring way %d", ring)
	}
	_, refs, ok := strings.Cut(lines[i], " N")
	if !ok {
		t.Fatalf("missing node list for way %d", ring)
	}
	lines[i] = prefix + "N" + refs
	lines = append(lines, fmt.Sprintf("r%d Ttype=multipolygon,access=private Mw%d@outer,w%d@outer\n", rel, ring, missing))
	path := filepath.Join(t.TempDir(), "partial.osm.pbf")
	cmd := exec.CommandContext(t.Context(), "osmium", "cat", "-F", "opl", "-", "-o", path)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("osmium cat: %v: %s", err, out)
	}
	return path
}
