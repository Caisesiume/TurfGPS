//go:build valhalla

package valhalla

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Synthetic driving context for DetourBase. No parking, road or junction
// at the bridge endpoint is asserted to exist in Gothenburg.
const fixtureRoad = 99000000533

type bridgeDrive struct{ planner.PedestrianRouter }

func (bridgeDrive) Route(_ context.Context, a, b planner.Point, _ []planner.Point) (planner.Route, error) {
	return planner.Route{Duration: time.Minute, Edges: []planner.Edge{{WayID: fixtureRoad, Shape: []planner.Point{a, b}}}}, nil
}
func (bridgeDrive) ResolveDrivingStop(_ context.Context, pos planner.StoppingPosition) (*planner.DrivingStop, error) {
	return &planner.DrivingStop{At: pos.At, WayID: fixtureRoad, NodeID: fixtureRoad, JoinedWays: []int64{fixtureRoad, 1179958576}}, nil
}

type bridgeZones struct {
	heldCopy
	target planner.Point
}

func (z bridgeZones) ZonesInCorridor(context.Context, []corridor.Point, float64) ([]corridor.Zone, error) {
	return []corridor.Zone{{ID: 1, Latitude: z.target.Latitude, Longitude: z.target.Longitude}}, nil
}

type bridgeWalkingStore interface {
	planner.PedestrianWaySource
	CurrentLoad(context.Context) (planner.AccessLoad, error)
	StoppingWay(context.Context, planner.AccessLoad, int64) (planner.StoppingWayEvidence, error)
	WalkingDistances(context.Context, planner.AccessLoad, []planner.WalkSpan) ([]float64, error)
}
type bridgeStore struct {
	clearAccess
	bridgeWalkingStore
	load planner.AccessLoad
}

func (s bridgeStore) CurrentLoad(ctx context.Context) (planner.AccessLoad, error) {
	return s.bridgeWalkingStore.CurrentLoad(ctx)
}
func (s bridgeStore) ExtractSHA256(context.Context) (string, error) { return s.load.SHA256, nil }
func (s bridgeStore) StoppingWay(ctx context.Context, load planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	if id != fixtureRoad {
		return s.bridgeWalkingStore.StoppingWay(ctx, load, id)
	}
	return planner.StoppingWayEvidence{Way: osmpbf.Way{ID: id, Tags: map[string]string{"highway": "residential", "maxspeed": "30"}}}, nil
}

func bridgeMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func bridgeBase(t *testing.T, site planner.GroundSite, router planner.PedestrianRouter, store bridgeWalkingStore) planner.DetourBase {
	t.Helper()
	spec, err := os.ReadFile("../../../docs/CalculationSpecification.md")
	bridgeMust(t, err)
	policy, err := planner.ParseStoppingRoadPolicy("30", "fixture", string(spec))
	bridgeMust(t, err)
	direct, err := planner.ParseDirectTolerance("0", "fixture")
	bridgeMust(t, err)
	width, err := planner.ParseCorridor("1", "2", "1", "fixture")
	bridgeMust(t, err)
	limit, err := planner.ParseTimeLimit("120")
	bridgeMust(t, err)
	s := bridgeStore{bridgeWalkingStore: store, load: site.Load}
	p, err := planner.New(bridgeDrive{router}, bridgeZones{target: site.Target}, s, s,
		planner.EndsWithin(1), planner.WithPromotionCap(1, "fixture"),
		planner.WithStoppingRoadPolicy(policy), planner.WithDirectTolerance(direct), planner.WithCorridor(width))
	bridgeMust(t, err)
	origin := site.Stop.At
	origin.Longitude -= 0.001
	bases, err := p.DetourBases(t.Context(), planner.Request{Origin: origin, Destination: site.Stop.At, AdditionalTimeLimit: limit}, nil)
	bridgeMust(t, err)
	if len(bases) != 1 {
		t.Fatalf("expected one fixture base, got %d", len(bases))
	}
	return bases[0]
}

// Fixed independently of the replay. The outer vertices are PBF nodes
// 10959273409 and 1916846205. Interior vertices are polyline6. The two
// joins, parking, materials, heights and clearance are fictional controls.
const fixtureClearance = `site	1	57.7070498	11.9688921	99000000533	57.7069146	11.9689662	parking	n	99000000533	none	yes
out	fixture-out	yes	yes	clear	clear	5
1179958576	57.7069146	11.9689662	57.706915	11.968966	paving_stones
1179958576	57.706915	11.968966	57.706924	11.968963	paving_stones
44500665	57.706924	11.968963	57.707034	11.9689	wood
139212861	57.707034	11.9689	57.70705	11.968892	paving_stones
139212861	57.70705	11.968892	57.7070498	11.9688921	paving_stones
back	fixture-back	yes	yes	clear	clear	5
139212861	57.7070498	11.9688921	57.70705	11.968892	paving_stones
139212861	57.70705	11.968892	57.707034	11.9689	paving_stones
44500665	57.707034	11.9689	57.706924	11.968963	wood
1179958576	57.706924	11.968963	57.706915	11.968966	paving_stones
1179958576	57.706915	11.968966	57.7069146	11.9689662	paving_stones
`

const fixtureGrades = `1179958576	57.7069146	11.9689662	57.706915	11.968966	0	0	fixture-car
1179958576	57.706915	11.968966	57.706924	11.968963	0	0	fixture-near
44500665	57.706924	11.968963	57.707034	11.9689	0	1	fixture-deck
139212861	57.707034	11.9689	57.70705	11.968892	1	1	fixture-far
139212861	57.70705	11.968892	57.7070498	11.9688921	1	1	fixture-target
`

func bridgePublication(t *testing.T, data string) (string, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "fixture.tsv")
	bridgeMust(t, os.WriteFile(file, []byte(data), 0600))
	return file, fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

func bridgeTerrain(t *testing.T, load planner.AccessLoad, grades, clearance string) *elevation.Terrain {
	t.Helper()
	var survey *elevation.Survey
	var err error
	if grades != "" {
		file, digest := bridgePublication(t, fmt.Sprintf("ground-grade-v1\t%d\t%s\tfixture\n", load.ID, load.SHA256)+grades)
		survey, err = elevation.OpenSurvey(file, digest, load)
		bridgeMust(t, err)
	}
	if clearance == "" {
		terrain, err := elevation.NewTerrain(load, survey, nil)
		bridgeMust(t, err)
		return terrain
	}
	file, digest := bridgePublication(t, fmt.Sprintf("terrain-clearance-v1\t%d\t%s\n", load.ID, load.SHA256)+clearance)
	terrain, err := elevation.OpenClearance(file, digest, load, survey)
	bridgeMust(t, err)
	return terrain
}

// Replay both independent responses unchanged through DetourBase, which
// runs TraceWalk again and checks the extended path against the same ways.
type bridgeReplay struct{ planner.WalkTrace }

func (b bridgeReplay) PedestrianPath(_ context.Context, from, to planner.Point) (planner.PedestrianPath, error) {
	for _, p := range []planner.PedestrianPath{b.Outbound, b.Return} {
		if p.RequestedFrom == from && p.RequestedTo == to {
			return p, nil
		}
	}
	return planner.PedestrianPath{}, errors.New("unexpected bridge request")
}

// Independent directed records for the five polyline movements and
// the north approach. Only the exact PBF request needs the south join.
func fullBridgeFixture(southGap bool) (grades, clearance string) {
	const outbound = `1179958576	57.706747	11.968826	57.706848	11.96891	paving_stones
1179958576	57.706848	11.96891	57.706915	11.968966	paving_stones
1179958576	57.706915	11.968966	57.706924	11.968963	paving_stones
44500665	57.706924	11.968963	57.707034	11.9689	wood
139212861	57.707034	11.9689	57.70705	11.968892	paving_stones
139212861	57.70705	11.968892	57.7070653	11.9688825	paving_stones
`
	const back = `139212861	57.7070653	11.9688825	57.70705	11.968892	paving_stones
139212861	57.70705	11.968892	57.707034	11.9689	paving_stones
44500665	57.707034	11.9689	57.706924	11.968963	wood
1179958576	57.706924	11.968963	57.706915	11.968966	paving_stones
1179958576	57.706915	11.968966	57.706848	11.96891	paving_stones
1179958576	57.706848	11.96891	57.706747	11.968826	paving_stones
`
	grades = `1179958576	57.706747	11.968826	57.706848	11.96891	0	0	fixture-south
1179958576	57.706848	11.96891	57.706915	11.968966	0	0	fixture-middle
1179958576	57.706915	11.968966	57.706924	11.968963	0	0	fixture-near
44500665	57.706924	11.968963	57.707034	11.9689	0	1	fixture-deck
139212861	57.707034	11.9689	57.70705	11.968892	1	1	fixture-far
139212861	57.70705	11.968892	57.7070653	11.9688825	1	1	fixture-target
`
	south, count := "57.706747", 6
	var start, end string
	if southGap {
		south, count = "57.7067467", 7
		start = "1179958576\t57.7067467\t11.968826\t57.706747\t11.968826\tpaving_stones\n"
		end = "1179958576\t57.706747\t11.968826\t57.7067467\t11.968826\tpaving_stones\n"
		grades = "1179958576\t57.7067467\t11.968826\t57.706747\t11.968826\t0\t0\tfixture-car\n" + grades
	}
	clearance = fmt.Sprintf(`site	1	57.7070653	11.9688825	99000000533	%s	11.968826	parking	n	99000000533	none	yes
out	fixture-out	yes	yes	clear	clear	%d
%s%sback	fixture-back	yes	yes	clear	clear	%d
%s%s`, south, count, start, outbound, count, back, end)
	return grades, clearance
}

func checkBridgeProfile(t *testing.T, load planner.AccessLoad, trip planner.WalkTrace, store bridgeWalkingStore, core []planner.WalkSpan) {
	t.Helper()
	from, to := trip.Outbound.RequestedFrom, trip.Outbound.RequestedTo
	grades, clearance := fixtureGrades, fixtureClearance
	if len(core) == 5 {
		grades, clearance = fullBridgeFixture(from != core[0].From)
	} else if len(core) != 3 || from == core[0].From {
		t.Fatalf("unexpected bridge core %v", core)
	}
	last := core[len(core)-1]
	if last.To == to {
		t.Fatal("expected a north gap")
	}
	pos := planner.StoppingPosition{At: from, DrivingWayID: fixtureRoad, Feature: planner.StopFeature{
		Kind: planner.MappedParking, OSMType: "n", OSMID: fixtureRoad, Restriction: planner.NoRestrictionRecorded, SiteChecked: true,
	}}
	site := planner.GroundSite{Load: load, ZoneID: 1, Stop: pos, Target: to}
	base := bridgeBase(t, site, bridgeReplay{trip}, store)
	var path []planner.WalkSpan
	if from != core[0].From {
		path = append(path, planner.WalkSpan{WayID: core[0].WayID, From: from, To: core[0].From})
	}
	path = append(path, core...)
	path = append(path, planner.WalkSpan{WayID: last.WayID, From: last.To, To: to})
	threshold, err := planner.ParseGradientThreshold("1", "fixture")
	bridgeMust(t, err)
	checks := planner.AccessChecks{
		Walking: planner.WalkingModel{Threshold: threshold, ConfiguredMPS: 1, SegmentMPS: func(speed, grade float64, surface string) float64 {
			if surface == "wood" && grade > 0 {
				return speed / 2
			}
			return speed
		}},
		Labels: planner.ConfidenceLabels{Supported: "fixture", Uncertain: "unknown"},
		Identify: func(context.Context, corridor.Zone) (planner.StopFeature, *planner.Point, error) {
			return pos.Feature, &from, nil
		},
		Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) { return false, nil },
		WalkingPosition: func(context.Context, corridor.Zone, planner.StoppingPosition) (planner.StopFeature, *planner.Point, error) {
			return planner.StopFeature{}, nil, nil
		},
		BasePrice: func(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.Stop, error) {
			return planner.Stop{Zone: 1, At: from, Time: time.Minute}, nil
		},
	}
	siteRow, _, _ := strings.Cut(clearance, "\n")
	out, back, _ := strings.Cut(clearance, "back\t")
	back = "back\t" + back
	// Synthetic gate at the north join touches both adjacent movements. Pin
	// both crossings independently of the clearance and grade records under test.
	vectors := fmt.Sprintf("obstacles-v1\t%d\t%s\t4\n"+
		"coverage\tfixture-area\tPOLYGON ((11.96 57.70,11.97 57.70,11.97 57.71,11.96 57.71,11.96 57.70))\n"+
		"barrier\tfixture-gate\tPOINT (11.968892 57.70705)\n"+
		"crossing\tfixture-far\tfixture-gate\t139212861\t57.707034\t11.9689\t57.70705\t11.968892\n"+
		"crossing\tfixture-crossing\tfixture-gate\t139212861\t57.70705\t11.968892\t%v\t%v\n",
		load.ID, load.SHA256, to.Latitude, to.Longitude)
	file, digest := bridgePublication(t, vectors)
	obstacles, err := elevation.OpenObstacles(file, digest, load)
	bridgeMust(t, err)

	// Change only the extra north movement, leaving the routed core intact.
	north := strings.LastIndex(out, "139212861\t57.70705\t")
	if north < 0 {
		t.Fatal("missing north extension in bridge fixture")
	}
	wrongJoin := out[:north] + strings.Replace(out[north:], "139212861", "44500665", 1) +
		strings.Replace(back, "139212861", "44500665", 1)
	wrongGrades := strings.Replace(grades, "139212861\t57.70705\t", "44500665\t57.70705\t", 1)
	withoutGrade := func(label string) string {
		var kept strings.Builder
		for row := range strings.SplitSeq(grades, "\n") {
			if row != "" && !strings.HasSuffix(row, "\tfixture-"+label) {
				kept.WriteString(row + "\n")
			}
		}
		return kept.String()
	}
	for _, tc := range []struct {
		name, grades, clearance string
		want                    planner.AccessClass
	}{
		{"controlled profile", grades, clearance, planner.AccessParkAndWalk},
		{"north crossing on another way", grades, wrongJoin, planner.AccessExcluded},
		{"north crossing conflicts with clearance and grade", wrongGrades, wrongJoin, planner.AccessExcluded},
		{"no clearance record", grades, "", planner.AccessExcluded},
		{"no survey", "", clearance, planner.AccessUncertain},
		{"missing near approach grade", withoutGrade("near"), clearance, planner.AccessUncertain},
		{"missing far approach grade", withoutGrade("far"), clearance, planner.AccessUncertain},
		{"missing target join grade", withoutGrade("target"), clearance, planner.AccessUncertain},
		{"missing return clearance", grades, out + "back\tunknown\n", planner.AccessExcluded},
		{"missing outbound clearance", grades, siteRow + "\nout\tunknown\n" + back, planner.AccessExcluded},
		{"missing return deck surface", grades, out + strings.Replace(back, "\twood", "\tunknown", 1), planner.AccessUncertain},
		{"missing return structure clearance", grades, out + strings.Replace(back, "\tclear", "\tunknown", 1), planner.AccessUncertain},
		{"contradictory outbound levels", grades, strings.Replace(out, "\tclear", "\tseparated", 1) + back, planner.AccessExcluded},
		{"contradictory return levels", grades, out + strings.Replace(back, "\tclear", "\tseparated", 1), planner.AccessExcluded},
		{"far approach on deck way", grades, strings.ReplaceAll(clearance, "139212861\t", "44500665\t"), planner.AccessExcluded},
		{"unaccounted gaps", grades, clearance, planner.AccessExcluded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terrain := bridgeTerrain(t, load, tc.grades, tc.clearance)
			input := checks.WithMappedApproaches(obstacles.CheckWalks(terrain))
			if tc.name == "unaccounted gaps" {
				input = checks.WithWalkTerrain(terrain.CheckWalkTerrain)
			}
			got, err := base.ClassifyAccess(t.Context(), input)
			bridgeMust(t, err)
			if len(got) != 1 {
				t.Fatalf("got %d candidates", len(got))
			}
			candidate := got[0].Candidate()
			walk, measured := candidate.MeasuredWalk()
			estimate, priced := candidate.Estimate()
			wantPrice := tc.want == planner.AccessParkAndWalk
			if candidate.Class() != tc.want || measured != wantPrice || priced != wantPrice {
				t.Fatalf("class %v, walk %+v, priced %v; want class %v", candidate.Class(), walk, priced, tc.want)
			}
			if !wantPrice {
				if _, fallback := candidate.FallbackWalk(); fallback {
					t.Fatal("unexpected fallback walk")
				}
				return
			}
			checkBridgePrice(t, store, terrain, site, path, walk, estimate.Stop().Time)
		})
	}
	t.Run("stale publication", func(t *testing.T) {
		stale := load
		stale.ID++
		terrain := bridgeTerrain(t, stale, grades, clearance)
		got, err := base.ClassifyAccess(t.Context(), checks.WithMappedApproaches(terrain))
		if !errors.Is(err, planner.ErrAccessUnchecked) || len(got) != 0 {
			t.Fatalf("stale evidence: got %d candidates, %v", len(got), err)
		}
	})
	for _, direction := range []string{"outbound", "return"} {
		t.Run("missing bridge "+direction, func(t *testing.T) {
			missing := errors.New("no bridge " + direction)
			available := trip.Outbound
			if direction == "outbound" {
				available = trip.Return
			}
			b := bridgeBase(t, site, oneWayBridge{available, missing}, store)
			terrain := bridgeTerrain(t, load, grades, clearance)
			got, err := b.ClassifyAccess(t.Context(), checks.WithMappedApproaches(terrain))
			if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, missing) || len(got) != 0 {
				t.Fatalf("got %d candidates, %v", len(got), err)
			}
		})
		t.Run("stale "+direction+" route", func(t *testing.T) {
			// A trace for the shorter target cannot stand in for this request.
			stale := trip
			if direction == "outbound" {
				stale.Outbound.RequestedTo = last.To
			} else {
				stale.Return.RequestedFrom = last.To
			}
			b := bridgeBase(t, site, bridgeReplay{stale}, store)
			terrain := bridgeTerrain(t, load, grades, clearance)
			got, err := b.ClassifyAccess(t.Context(), checks.WithMappedApproaches(terrain))
			if !errors.Is(err, planner.ErrAccessUnchecked) || len(got) != 0 {
				t.Fatalf("stale route: got %d candidates, %v", len(got), err)
			}
		})
		t.Run("wrong north way "+direction, func(t *testing.T) {
			// A single inconsistent directed join must fail at publication.
			bad := out + strings.Replace(back, "139212861", "44500665", 1)
			if direction == "outbound" {
				i := strings.LastIndex(out, "139212861")
				bad = out[:i] + strings.Replace(out[i:], "139212861", "44500665", 1) + back
			}
			file, digest := bridgePublication(t, fmt.Sprintf("terrain-clearance-v1\t%d\t%s\n", load.ID, load.SHA256)+bad)
			if _, err := elevation.OpenClearance(file, digest, load, nil); err == nil {
				t.Fatal("accepted inconsistent north join")
			}
		})
	}
}

func checkBridgePrice(t *testing.T, store bridgeWalkingStore, terrain *elevation.Terrain, site planner.GroundSite, path []planner.WalkSpan, walk planner.WalkMeasurement, price time.Duration) {
	t.Helper()
	records, err := terrain.MappedApproaches(t.Context(), site)
	bridgeMust(t, err)
	back := make([]planner.WalkSpan, len(path))
	for i, span := range path {
		back[len(path)-1-i] = planner.WalkSpan{WayID: span.WayID, From: span.To, To: span.From}
	}
	if len(records) != 1 || !slices.Equal(records[0].Outbound, path) || !slices.Equal(records[0].Return, back) {
		t.Fatalf("expected directed paths %v and %v, got %+v", path, back, records)
	}
	var metres, deck float64
	var wantReturn []float64
	for _, spans := range [][]planner.WalkSpan{path, back} {
		lengths, err := store.WalkingDistances(t.Context(), site.Load, spans)
		bridgeMust(t, err)
		if len(lengths) != len(path) {
			t.Fatalf("expected %d distances, got %v", len(path), lengths)
		}
		if wantReturn == nil {
			wantReturn = slices.Clone(lengths)
			slices.Reverse(wantReturn)
		} else if !slices.Equal(wantReturn, lengths) {
			t.Fatalf("return distances %v, want %v", lengths, wantReturn)
		}
		var total float64
		for i, d := range lengths {
			if !(d > 0) || math.IsInf(d, 0) {
				t.Fatalf("invalid distance %v", d)
			}
			total += d
			if spans[i].WayID == 44500665 {
				deck = d
			}
		}
		if math.Abs(total-walk.OutboundMetres) > 1e-8 {
			t.Fatalf("walk %+v, distances %v", walk, lengths)
		}
		metres += total
		t.Logf("directed spans %v, metres %v", spans, lengths)
	}
	// The uphill deck takes twice as long at the fixture speed.
	seconds := metres + deck
	if walk.GainMetres != 1 || walk.MaxGradient != 1/deck || math.Abs(walk.RoundTrip.Seconds()-seconds) > 2e-9 || price != time.Minute+walk.RoundTrip {
		t.Fatalf("fixture walk %+v, stop %v, expected %.9f s", walk, price, seconds)
	}
	t.Logf("synthetic clearance, grades and speeds: %+v, stop %v", walk, price)
}

// Offline companion uses PBF tags, polyline precision and invented lengths.
// Only TestBrunnsparksbronRoundTrip checks real routing and PostGIS distances.
type offlineBridge struct {
	ways map[int64]osmpbf.Way
	load planner.AccessLoad
}

func (b offlineBridge) CurrentLoad(context.Context) (planner.AccessLoad, error) { return b.load, nil }
func (b offlineBridge) StoppingWay(_ context.Context, _ planner.AccessLoad, id int64) (planner.StoppingWayEvidence, error) {
	return planner.StoppingWayEvidence{Way: b.ways[id]}, nil
}

func (b offlineBridge) PedestrianWays(context.Context, planner.AccessLoad, []int64) (planner.PedestrianWayBatch, error) {
	return planner.PedestrianWayBatch{Load: b.load, Ways: b.ways}, nil
}
func (offlineBridge) WalkingDistances(_ context.Context, _ planner.AccessLoad, spans []planner.WalkSpan) ([]float64, error) {
	lengths := []float64{0.05, 1, 13, 2, 0.03}
	if len(spans) >= 6 {
		lengths = []float64{12, 8, 1, 13, 2, 1.8}
	}
	if len(spans) == 7 {
		lengths = append([]float64{0.03}, lengths...)
	}
	// The fixture runs south to north even when a review misidentifies a way.
	if spans[0].From.Latitude > spans[len(spans)-1].To.Latitude {
		slices.Reverse(lengths)
	}
	return lengths, nil
}

func TestBrunnsparksbronProfileFixture(t *testing.T) {
	all, sha, ways := readBrunnsparksbron(t)
	t.Run("inset", func(t *testing.T) { offlineProfile(t, all[2:5], all[2].From, all[4].To, sha, ways) })
	t.Run("six spans", func(t *testing.T) {
		offlineProfile(t, all[:5], planner.Point{Latitude: 57.706747, Longitude: 11.968826}, all[5].To, sha, ways)
	})
	t.Run("full", func(t *testing.T) { offlineProfile(t, all[:5], all[0].From, all[5].To, sha, ways) })
}

func offlineProfile(t *testing.T, core []planner.WalkSpan, from, to planner.Point, sha string, ways map[int64]osmpbf.Way) {
	core = slices.Clone(core)
	points, err := decodeShape(encodeShape(bridgeVertices(core)))
	bridgeMust(t, err)
	b := planner.WalkTrace{Outbound: planner.PedestrianPath{RequestedFrom: from, RequestedTo: to}, Return: planner.PedestrianPath{RequestedFrom: to, RequestedTo: from}}
	for i := range core {
		core[i].From, core[i].To = points[i], points[i+1]
		b.Outbound.Edges = append(b.Outbound.Edges, planner.Edge{WayID: core[i].WayID, Shape: points[i : i+2]})
		j := len(core) - 1 - i
		b.Return.Edges = append(b.Return.Edges, planner.Edge{WayID: core[j].WayID, Shape: []planner.Point{points[j+1], points[j]}})
	}
	load := planner.AccessLoad{ID: 1, SHA256: sha}
	checkBridgeProfile(t, load, b, offlineBridge{ways, load}, core)
}
