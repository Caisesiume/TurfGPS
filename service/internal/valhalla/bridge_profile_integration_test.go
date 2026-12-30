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

// Synthetic field observations, including both sub-metre endpoint joins.
// Only the deck rises. Neither the route nor OSM establishes these facts.
func bridgeEvidence(t *testing.T, site planner.GroundSite, path []planner.WalkSpan) (*elevation.Survey, elevation.Clearance) {
	load := site.Load
	data := fmt.Sprintf("ground-grade-v1\t%d\t%s\tfixture\n", load.ID, load.SHA256)
	direction := func(source string) elevation.Direction {
		return elevation.Direction{Source: source, Connected: true, AreasClear: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Steps: make([]elevation.Step, len(path))}
	}
	c := elevation.Clearance{Site: site, Drivable: true, Outbound: direction("fixture-out"), Return: direction("fixture-back")}
	height := 0
	for i, s := range path {
		surface := "paving_stones"
		start := height
		if s.WayID == 44500665 {
			surface = "wood"
			height++
		}
		data += fmt.Sprintf("%d\t%v\t%v\t%v\t%v\t%d\t%d\tfixture-%d\n", s.WayID, s.From.Latitude, s.From.Longitude, s.To.Latitude, s.To.Longitude, start, height, i)
		c.Outbound.Steps[i] = elevation.Step{Span: s, Surface: surface}
		s.From, s.To = s.To, s.From
		c.Return.Steps[len(path)-1-i] = elevation.Step{Span: s, Surface: surface}
	}
	file := filepath.Join(t.TempDir(), "fixture.tsv")
	bridgeMust(t, os.WriteFile(file, []byte(data), 0600))
	grades, err := elevation.OpenSurvey(file, fmt.Sprintf("%x", sha256.Sum256([]byte(data))), load)
	bridgeMust(t, err)
	return grades, c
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
		Kind: planner.MappedParking, OSMType: "w", OSMID: fixtureRoad, Restriction: planner.NoRestrictionRecorded, SiteChecked: true,
	}}
	site := planner.GroundSite{Load: load, ZoneID: 1, Stop: pos, Target: to}
	base := bridgeBase(t, site, bridgeReplay{trip}, store)
	path := []planner.WalkSpan{{WayID: core[0].WayID, From: from, To: core[0].From}}
	path = append(path, core...)
	path = append(path, planner.WalkSpan{WayID: core[2].WayID, From: core[2].To, To: to})
	grades, c := bridgeEvidence(t, site, path)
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
	for _, tc := range []struct {
		name string
		want planner.AccessClass
	}{
		{"controlled profile", planner.AccessParkAndWalk},
		{"no clearance record", planner.AccessExcluded},
		{"no survey", planner.AccessUncertain},
		{"missing return structure clearance", planner.AccessUncertain},
		{"contradictory levels", planner.AccessExcluded},
		{"unaccounted gaps", planner.AccessExcluded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			survey, records := grades, []elevation.Clearance{c}
			switch tc.name {
			case "no clearance record":
				records = nil
			case "no survey":
				survey = nil
			case "missing return structure clearance":
				records[0].Return.Structures = 0
			case "contradictory levels":
				records[0].Return.Structures = planner.LevelsSeparated
			}
			terrain, err := elevation.NewTerrain(load, survey, records)
			bridgeMust(t, err)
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
		terrain, err := elevation.NewTerrain(load, grades, []elevation.Clearance{c})
		bridgeMust(t, err)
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
