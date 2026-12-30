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
	"strings"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/elevation"
	"github.com/Caisesiume/TurfGPS/service/internal/osmpbf"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// Synthetic driving context for DetourBase. No parking, road or junction
// at the inset endpoint is asserted to exist in Gothenburg.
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
	return planner.PedestrianPath{}, errors.New("unexpected inset request")
}

func checkBridgeProfile(t *testing.T, load planner.AccessLoad, trip planner.WalkTrace, store bridgeWalkingStore, core []planner.WalkSpan) {
	t.Helper()
	from, to := trip.Outbound.RequestedFrom, trip.Outbound.RequestedTo
	if len(core) != 3 || core[0].From == from || core[2].To == to {
		t.Fatalf("expected both inset gaps: %v to %v via %v", from, to, core)
	}
	pos := planner.StoppingPosition{At: from, DrivingWayID: fixtureRoad, Feature: planner.StopFeature{
		Kind: planner.MappedParking, OSMType: "n", OSMID: fixtureRoad, Restriction: planner.NoRestrictionRecorded, SiteChecked: true,
	}}
	site := planner.GroundSite{Load: load, ZoneID: 1, Stop: pos, Target: to}
	base := bridgeBase(t, site, bridgeReplay{trip}, store)
	path := []planner.WalkSpan{{WayID: core[0].WayID, From: from, To: core[0].From}}
	path = append(path, core...)
	path = append(path, planner.WalkSpan{WayID: core[2].WayID, From: core[2].To, To: to})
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
	siteRow, _, _ := strings.Cut(fixtureClearance, "\n")
	out, back, _ := strings.Cut(fixtureClearance, "back\t")
	back = "back\t" + back
	withoutGrade := func(label string) string {
		var kept strings.Builder
		for row := range strings.SplitSeq(fixtureGrades, "\n") {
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
		{"controlled profile", fixtureGrades, fixtureClearance, planner.AccessParkAndWalk},
		{"no clearance record", fixtureGrades, "", planner.AccessExcluded},
		{"no survey", "", fixtureClearance, planner.AccessUncertain},
		{"missing near approach grade", withoutGrade("near"), fixtureClearance, planner.AccessUncertain},
		{"missing far approach grade", withoutGrade("far"), fixtureClearance, planner.AccessUncertain},
		{"missing target join grade", withoutGrade("target"), fixtureClearance, planner.AccessUncertain},
		{"missing return clearance", fixtureGrades, out + "back\tunknown\n", planner.AccessExcluded},
		{"missing outbound clearance", fixtureGrades, siteRow + "\nout\tunknown\n" + back, planner.AccessExcluded},
		{"missing return deck surface", fixtureGrades, out + strings.Replace(back, "\twood", "\tunknown", 1), planner.AccessUncertain},
		{"missing return structure clearance", fixtureGrades, out + strings.Replace(back, "\tclear", "\tunknown", 1), planner.AccessUncertain},
		{"contradictory levels", fixtureGrades, out + strings.Replace(back, "\tclear", "\tseparated", 1), planner.AccessExcluded},
		{"far approach on deck way", fixtureGrades, strings.ReplaceAll(fixtureClearance, "139212861\t", "44500665\t"), planner.AccessExcluded},
		{"unaccounted gaps", fixtureGrades, fixtureClearance, planner.AccessExcluded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terrain := bridgeTerrain(t, load, tc.grades, tc.clearance)
			input := checks.WithMappedApproaches(terrain)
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
			lengths, err := store.WalkingDistances(t.Context(), load, path)
			bridgeMust(t, err)
			if len(lengths) != 5 {
				t.Fatalf("expected five distances, got %v", lengths)
			}
			var metres float64
			for _, d := range lengths {
				if !(d > 0) || math.IsInf(d, 0) {
					t.Fatalf("invalid distance %v", d)
				}
				metres += d
			}
			// At 1 m/s except for half speed climbing the deck, the
			// outbound climb costs one extra deck length in seconds.
			seconds := 2*metres + lengths[2]
			if walk.OutboundMetres != metres || walk.GainMetres != 1 || walk.MaxGradient != 1/lengths[2] ||
				math.Abs(walk.RoundTrip.Seconds()-seconds) > 2e-9 || estimate.Stop().Time != time.Minute+walk.RoundTrip {
				t.Fatalf("fixture walk %+v, stop %v, lengths %v; expected %.9f s", walk, estimate.Stop().Time, lengths, seconds)
			}
			t.Logf("synthetic clearance, grades and speeds: %v m outbound, round trip %v", lengths, walk.RoundTrip)
		})
	}
	t.Run("missing inset return", func(t *testing.T) {
		missing := errors.New("no inset return")
		b := bridgeBase(t, site, outboundOnlyBridge{trip.Outbound, missing}, store)
		terrain := bridgeTerrain(t, load, fixtureGrades, fixtureClearance)
		got, err := b.ClassifyAccess(t.Context(), checks.WithMappedApproaches(terrain))
		if !errors.Is(err, planner.ErrAccessUnchecked) || !errors.Is(err, missing) || len(got) != 0 {
			t.Fatalf("got %d candidates, %v", len(got), err)
		}
	})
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
func (offlineBridge) WalkingDistances(context.Context, planner.AccessLoad, []planner.WalkSpan) ([]float64, error) {
	return []float64{0.05, 1, 13, 2, 0.03}, nil
}

func TestBrunnsparksbronProfileFixture(t *testing.T) {
	all, sha, ways := readBrunnsparksbron(t)
	core := all[2:5]
	from, to := core[0].From, core[2].To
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
