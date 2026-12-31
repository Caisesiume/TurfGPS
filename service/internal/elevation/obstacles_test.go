package elevation_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const (
	extent   = "POLYGON((10.999 56.999,11.001 56.999,11.001 57.001,10.999 57.001,10.999 56.999))"
	coverage = "coverage\tsurvey-A\t" + extent
	canal    = "barrier\tcanal\tPOLYGON((11.00004 56.9999,11.00006 56.9999,11.00006 57.0001,11.00004 57.0001,11.00004 56.9999))"
	bridge   = "crossing\treview-1\tcanal\t42\t57\t11\t57\t11.0001"
)

func obstacleSite() planner.GroundSite {
	return planner.GroundSite{
		Load:   planner.AccessLoad{ID: 8, SHA256: strings.Repeat("a", 64)},
		Stop:   planner.StoppingPosition{DrivingWayID: 25, At: planner.Point{Latitude: 57, Longitude: 11}},
		ZoneID: 3, Target: planner.Point{Latitude: 57, Longitude: 11.0001},
	}
}

func obstacleData(rows ...string) string {
	load := obstacleSite().Load
	return fmt.Sprintf("obstacles-v1\t%d\t%s\t%d\n%s\n", load.ID, load.SHA256, len(rows), strings.Join(rows, "\n"))
}

func obstacleFile(t *testing.T, data string) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "obstacles.tsv")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path, fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

func openObstacles(t *testing.T, rows ...string) *elevation.Obstacles {
	t.Helper()
	path, digest := obstacleFile(t, obstacleData(rows...))
	o, err := elevation.OpenObstacles(path, digest, obstacleSite().Load)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// Model a prior review that would allow the connection without the vector check.
type reviewedWalk struct{ planner.MappedWalkProvider }

func (reviewedWalk) CheckWalkTerrain(_ context.Context, site planner.GroundSite, spans []planner.WalkSpan) (planner.WalkTerrain, error) {
	w := planner.WalkTerrain{Site: site, Drivable: true, Connected: true, AreasClear: true,
		Structures: planner.StructuresClear, Barriers: planner.BarriersClear, KnownSurface: true, CompleteProfile: true}
	for _, s := range spans {
		w.Samples = append(w.Samples, planner.WalkSample{Span: s, Surface: "stone"})
	}
	return w, nil
}

func reviewedGround(_ context.Context, site planner.GroundSite) (planner.GroundEvidence, error) {
	return planner.GroundEvidence{Site: site, Drivable: true, Structures: planner.StructuresClear,
		Barriers: planner.BarriersClear, ConflictsClear: true, CompleteProfile: true, CompatibleTerrain: true}, nil
}

func checkObstacles(t *testing.T, o *elevation.Obstacles, site planner.GroundSite, way int64, direct, walk planner.BarrierResult) {
	t.Helper()
	g, err := o.CheckGround(reviewedGround)(t.Context(), site)
	if err != nil || g.Barriers != direct || (direct != 0 && (g.Site != site || !g.Drivable || g.Structures != planner.StructuresClear)) {
		t.Errorf("ground want barriers %d, got %+v, err %v", direct, g, err)
	}
	span := planner.WalkSpan{WayID: way, From: site.Stop.At, To: site.Target}
	w, err := o.CheckWalks(reviewedWalk{}).CheckWalkTerrain(t.Context(), site, []planner.WalkSpan{span})
	if err != nil || w.Barriers != walk || (walk == planner.BarriersClear && (w.Site != site || len(w.Samples) != 1 || w.Samples[0].Span != span)) {
		t.Errorf("walk want barriers %d, got %+v, err %v", walk, w, err)
	}
}

func TestObstaclesFixedConnection(t *testing.T) {
	// Both endpoints are inside the outer ring. Only the small hole cuts the link.
	hole := strings.TrimSuffix(extent, ")") + ",(11.00004 56.99999,11.00004 57.00001,11.00006 57.00001,11.00006 56.99999,11.00004 56.99999))"
	island := strings.TrimSuffix(extent, ")") + ",(10.9999 56.9999,10.9999 57.0001,11.0002 57.0001,11.0002 56.9999,10.9999 56.9999))"
	for _, tc := range []struct {
		name, area, feature string
		want                planner.BarrierResult
	}{
		{"same bank", coverage, strings.ReplaceAll(canal, "11.0000", "11.0001"), planner.BarriersClear},
		{"opposite bank", coverage, canal, planner.BarrierBetween},
		{"island inside lake hole", coverage, "barrier\tlake\t" + island, planner.BarriersClear},
		{"stream", coverage, "barrier\tstream\tLINESTRING(11.00005 56.99999,11.00005 57.00001)", planner.BarrierBetween},
		{"gate at target", coverage, "barrier\tgate\tPOINT(11.0001 57)", planner.BarrierBetween},
		{"unresolved gate", coverage, "unknown\tgate\tPOINT(11.00005 57)", 0},
		{"unrelated unknown", coverage, "unknown\tgate\tPOINT(11.00005 57.00001)", planner.BarriersClear},
		{"interior coverage gap", "coverage\tpartial\t" + hole, "", 0},
		{"stop on boundary", "coverage\tpartial\t" + strings.ReplaceAll(extent, "10.999", "11"), "", 0},
		{"outside coverage", "coverage\tremote\t" + strings.ReplaceAll(extent, "11.001", "10.9999"), "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := []string{tc.area}
			if tc.feature != "" {
				rows = append(rows, tc.feature)
			}
			checkObstacles(t, openObstacles(t, rows...), obstacleSite(), 42, tc.want, tc.want)
		})
	}
}

func TestObstaclesCrossing(t *testing.T) {
	o := openObstacles(t, coverage, canal, bridge)
	site := obstacleSite()
	checkObstacles(t, o, site, 42, planner.BarrierBetween, planner.BarriersClear)
	reverse := site
	reverse.Stop.At, reverse.Target = site.Target, site.Stop.At
	checkObstacles(t, o, reverse, 42, planner.BarrierBetween, planner.BarriersClear)
	checkObstacles(t, o, site, 43, planner.BarrierBetween, planner.BarrierBetween)
	short := site
	short.Target.Longitude = 11.0000999
	checkObstacles(t, o, short, 42, planner.BarrierBetween, planner.BarrierBetween)
	fenced := openObstacles(t, coverage, canal, bridge, "barrier\tfence\tLINESTRING(11.00008 56.99999,11.00008 57.00001)")
	checkObstacles(t, fenced, site, 42, planner.BarrierBetween, planner.BarrierBetween)
}

func TestObstaclesRoutedWalk(t *testing.T) {
	site := obstacleSite()
	a, b := site.Stop.At, site.Target
	a.Latitude, b.Latitude = 57.00001, 57.00001
	spans := []planner.WalkSpan{
		{WayID: 41, From: site.Stop.At, To: a},
		{WayID: 42, From: a, To: b},
		{WayID: 43, From: b, To: site.Target},
	}
	for _, tc := range []struct {
		name, feature string
		want          planner.BarrierResult
	}{
		{"around wall", "barrier\twall\tLINESTRING(11.00005 56.99999,11.00005 57.000005)", planner.BarriersClear},
		{"first gap", "barrier\tgate\tPOINT(11 57.000005)", planner.BarrierBetween},
		{"middle", "barrier\trail\tLINESTRING(11.00005 57.000005,11.00005 57.000015)", planner.BarrierBetween},
		{"last gap", "unknown\tgate\tPOINT(11.0001 57.000005)", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := openObstacles(t, coverage, tc.feature)
			w, err := o.CheckWalks(reviewedWalk{}).CheckWalkTerrain(t.Context(), site, spans)
			if err != nil || w.Barriers != tc.want || (tc.want == planner.BarriersClear && !w.CompleteProfile) {
				t.Fatalf("want barriers %d, got %+v, err %v", tc.want, w, err)
			}
		})
	}
}

func TestObstaclesStaleLookup(t *testing.T) {
	o := openObstacles(t, coverage)
	site := obstacleSite()
	site.Load.ID++
	if g, err := o.CheckGround(reviewedGround)(t.Context(), site); err == nil && g.Barriers == planner.BarriersClear {
		t.Error("stale publication cleared direct link")
	}
	spans := []planner.WalkSpan{{WayID: 42, From: site.Stop.At, To: site.Target}}
	if w, err := o.CheckWalks(reviewedWalk{}).CheckWalkTerrain(t.Context(), site, spans); err == nil && w.Barriers == planner.BarriersClear {
		t.Error("stale publication cleared walk")
	}
}

func TestObstaclesRejectInvalidPublication(t *testing.T) {
	valid := obstacleData(coverage, canal)
	for name, data := range map[string]string{
		"wrong version":     strings.Replace(valid, "v1", "v2", 1),
		"republished map":   strings.Replace(valid, "\t8\t", "\t9\t", 1),
		"changed extract":   strings.Replace(valid, strings.Repeat("a", 64), strings.Repeat("b", 64), 1),
		"truncated":         strings.TrimSuffix(valid, canal+"\n"),
		"extra record":      valid + bridge + "\n",
		"duplicate id":      obstacleData(coverage, canal, "unknown\tcanal\tPOINT(11 57)"),
		"invalid id":        obstacleData(coverage, "barrier\tbad id\tPOINT(11 57)"),
		"linear coverage":   obstacleData(coverage, "coverage\tmore\tLINESTRING(11 57,12 57)"),
		"bad WKT":           obstacleData(coverage, "unknown\tgap\tPOINT("),
		"self intersection": obstacleData(coverage, "barrier\tpond\tPOLYGON((11 57,12 58,11 58,12 57,11 57))"),
		"latitude":          obstacleData(coverage, "barrier\tgate\tPOINT(11 91)"),
		"dangling crossing": obstacleData(coverage, bridge),
		"not a barrier":     obstacleData(coverage, strings.Replace(canal, "barrier", "unknown", 1), bridge),
		"duplicate review":  obstacleData(coverage, canal, strings.Replace(bridge, "review-1", "survey-A", 1)),
		"invalid way":       obstacleData(coverage, canal, strings.Replace(bridge, "42", "0", 1)),
	} {
		t.Run(name, func(t *testing.T) {
			path, digest := obstacleFile(t, data)
			if _, err := elevation.OpenObstacles(path, digest, obstacleSite().Load); err == nil {
				t.Fatal("accepted invalid publication")
			}
		})
	}
	path, _ := obstacleFile(t, valid)
	for _, digest := range []string{"", strings.Repeat("0", 64)} {
		if _, err := elevation.OpenObstacles(path, digest, obstacleSite().Load); err == nil {
			t.Errorf("accepted digest %q", digest)
		}
	}
}

// Synthetic water fixtures. Each crossing intersects the mapped feature,
// but one endpoint lies outside the open coordinate domain of obstacles-v1.
func TestObstaclesRejectCrossingAtGeographicLimit(t *testing.T) {
	for _, tc := range []struct {
		name, shore, endpoints string
	}{
		{"east seam", "179.99995 64.9999,179.99995 65.0001", "65\t179.9999\t65\t180"},
		{"west seam", "-179.99995 64.9999,-179.99995 65.0001", "65\t-180\t65\t-179.9999"},
		{"north pole", "10 89.99995,12 89.99995", "90\t11\t89.9999\t11"},
		{"south pole", "10 -89.99995,12 -89.99995", "-89.9999\t11\t-90\t11"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shore := "barrier\tshore\tLINESTRING(" + tc.shore + ")"
			const review = "crossing\tvisit\tshore\t42\t"
			// Move only the boundary endpoint just inside the domain.
			// The span must still intersect the shore and load successfully.
			inside := strings.NewReplacer("180", "179.99999", "90", "89.99999").Replace(tc.endpoints)
			openObstacles(t, coverage, shore, review+inside)
			data := obstacleData(coverage, shore, review+tc.endpoints)
			path, digest := obstacleFile(t, data)
			if _, err := elevation.OpenObstacles(path, digest, obstacleSite().Load); err == nil {
				t.Fatal("accepted crossing at excluded geographic limit")
			}
		})
	}
}

// A synthetic lake just west of the antimeridian. The island is a hole
// in the water polygon, not a gap in the reviewed coverage.
func TestObstaclesIslandNearAntimeridian(t *testing.T) {
	const area = "coverage\tsheet\tPOLYGON((179.998 64.999,179.99999 64.999,179.99999 65.001,179.998 65.001,179.998 64.999))"
	const lake = "barrier\tlake\tPOLYGON((179.999 64.9998,179.9998 64.9998,179.9998 65.0002,179.999 65.0002,179.999 64.9998)," +
		"(179.9993 64.9999,179.9993 65.0001,179.9996 65.0001,179.9996 64.9999,179.9993 64.9999))"
	o := openObstacles(t, area, lake)
	for _, tc := range []struct {
		name     string
		from, to float64
		want     planner.BarrierResult
	}{
		{"same island", 179.99935, 179.99955, planner.BarriersClear},
		{"island to shore", 179.99955, 179.9999, planner.BarrierBetween},
		{"opposite banks", 179.9989, 179.9999, planner.BarrierBetween},
		{"wrapped link", 179.9999, -179.9999, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := obstacleSite()
			site.Stop.At = planner.Point{Latitude: 65, Longitude: tc.from}
			site.Target = planner.Point{Latitude: 65, Longitude: tc.to}
			checkObstacles(t, o, site, 42, tc.want, tc.want)
			site.Stop.At, site.Target = site.Target, site.Stop.At
			checkObstacles(t, o, site, 42, tc.want, tc.want)
		})
	}
}
