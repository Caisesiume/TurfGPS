package elevation

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func TestClearanceMaterialSeams(t *testing.T) {
	t.Parallel()
	for _, lat := range []float64{0, -90, 90} {
		a, b, c := planner.Point{Latitude: lat, Longitude: 180}, planner.Point{Latitude: lat / 2, Longitude: 179.999}, planner.Point{Latitude: lat, Longitude: -180}
		if lat != 0 {
			c.Longitude = 23
		}
		ab := planner.WalkSpan{WayID: 42, From: a, To: b}
		bc := planner.WalkSpan{WayID: 42, From: b, To: c}
		record := Clearance{Drivable: true,
			Outbound: Direction{Connected: true, AreasClear: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Steps: []Step{{ab, "stone"}, {bc, "sand"}}},
			Return:   Direction{Connected: true, AreasClear: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Steps: []Step{{planner.WalkSpan{WayID: 42, From: c, To: b}, "sand"}, {planner.WalkSpan{WayID: 42, From: b, To: a}, "stone"}}}}
		h := 0.0
		g := &planner.GroundGrade{StartMetres: &h, EndMetres: &h}
		got := planner.WalkTerrain{Samples: []planner.WalkSample{{Span: ab, Ground: g}, {Span: bc, Ground: g}}}
		record.apply(&got)
		if got.KnownSurface || got.CompleteProfile {
			t.Errorf("accepted conflicting material at %v", a)
		}
	}
}

func TestClearanceRepeatAndReturnOnly(t *testing.T) {
	t.Parallel()
	a, b := planner.Point{Latitude: 1}, planner.Point{Latitude: 2}
	ab := planner.WalkSpan{WayID: 1, From: a, To: b}
	ba := planner.WalkSpan{WayID: 1, From: b, To: a}
	site := planner.GroundSite{Load: surveyLoad, ZoneID: 3, Stop: planner.StoppingPosition{At: a, DrivingWayID: 1}, Target: b}
	steps := []Step{{ba, "sand"}, {ab, "sand"}, {ba, "sand"}}
	c := Clearance{Site: site, Return: Direction{Source: "field", Barriers: planner.BarrierBetween, Steps: steps}}
	tr, err := NewTerrain(surveyLoad, nil, []Clearance{c})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range [][]planner.WalkSpan{{ab}, {ab, ba, ab}} {
		got, err := tr.CheckWalkTerrain(t.Context(), site, path)
		if err != nil || got.CompleteProfile || (got.Barriers == planner.BarrierBetween) != (len(path) == 3) {
			t.Fatal(got, err)
		}
	}
	c.Outbound = Direction{Source: "out", Steps: []Step{{ab, "stone"}, {ba, "sand"}, {ab, "sand"}}}
	c.Return.Steps[2].Surface = "stone"
	tr, err = NewTerrain(surveyLoad, nil, []Clearance{c})
	if err != nil {
		t.Fatal(err)
	}
	got, err := tr.CheckWalkTerrain(t.Context(), site, []planner.WalkSpan{ab, ba, ab})
	if err != nil || got.KnownSurface || got.Barriers != planner.BarrierBetween {
		t.Fatal(got, err)
	}
}

func TestTerrainClearance(t *testing.T) {
	t.Parallel()
	a := planner.Point{Latitude: 57, Longitude: 11}
	b := planner.Point{Latitude: 57.001, Longitude: 11}
	c := planner.Point{Latitude: 57.002, Longitude: 11}
	site := planner.GroundSite{Load: surveyLoad, ZoneID: 3, Stop: planner.StoppingPosition{At: a, DrivingWayID: 1}, Target: c}
	ab := planner.WalkSpan{WayID: 42, From: a, To: b}
	bc := planner.WalkSpan{WayID: 43, From: b, To: c}
	spans := []planner.WalkSpan{ab, bc}
	path, digest := surveyFile(t, surveyData()+"43\t57.001\t11\t57.002\t11\t0\t1\tfield-28\n")
	survey, err := OpenSurvey(path, digest, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []string{"complete", "unknown barrier", "return blocked", "out separated", "partial", "surface", "wrong way", "stale", "missing return", "duplicate", "unidentified", "other stop", "no grades", "no records", "cancel", "other map", "reordered", "level conflict"} {
		t.Run(tc, func(t *testing.T) {
			f := Direction{Source: "field-A", Connected: true, AreasClear: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Steps: []Step{{ab, "stone"}, {bc, "wood"}}}
			r := Direction{Source: "field-B", Connected: true, AreasClear: true, Structures: planner.StructuresClear, Barriers: planner.BarriersClear, Steps: []Step{{planner.WalkSpan{WayID: 43, From: c, To: b}, "wood"}, {planner.WalkSpan{WayID: 42, From: b, To: a}, "stone"}}}
			records := []Clearance{{Site: site, Drivable: true, Outbound: f, Return: r}}
			rec := &records[0]
			grades := survey
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			invalid := false
			switch tc {
			case "return blocked":
				rec.Return.Barriers = planner.BarrierBetween
				grades = nil
			case "out separated":
				rec.Outbound.Structures = planner.LevelsSeparated
				rec.Return = Direction{}
			case "unknown barrier":
				rec.Return.Barriers = 0
			case "no grades":
				grades = nil
			case "partial":
				p, h := surveyFile(t, surveyData())
				var e error
				grades, e = OpenSurvey(p, h, surveyLoad)
				if e != nil {
					t.Fatal(e)
				}
			case "surface":
				rec.Return.Steps[0].Surface = "sand"
			case "wrong way":
				rec.Return.Steps[0].Span.WayID++
				invalid = true
			case "reordered":
				rec.Return.Steps[0], rec.Return.Steps[1] = rec.Return.Steps[1], rec.Return.Steps[0]
				invalid = true
			case "stale":
				rec.Site.Load.ID++
				invalid = true
			case "missing return":
				rec.Return = Direction{}
			case "duplicate":
				records = append(records, *rec)
				invalid = true
			case "unidentified":
				rec.Outbound.Source = " "
				invalid = true
			case "other stop":
				rec.Site.Stop.DrivingWayID++
				rec.Return.Barriers = planner.BarrierBetween
			case "no records":
				records = nil
			case "cancel":
				cancel()
			case "level conflict":
				rec.Return.Structures = planner.LevelsSeparated
			}
			tr, e := NewTerrain(surveyLoad, grades, records)
			if invalid {
				if e == nil || tr != nil {
					t.Fatal("invalid clearance accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			rec.Outbound.Steps[0].Surface = "modified"
			query := site
			if tc == "other map" {
				query.Load.SHA256 = strings.Repeat("b", 64)
			}
			var check planner.CheckWalkTerrain = tr.CheckWalkTerrain
			if tc == "complete" || tc == "missing return" || tc == "other stop" || tc == "no records" {
				var provider planner.MappedWalkProvider = tr
				links, err := provider.MappedApproaches(ctx, query)
				if err != nil || (len(links) == 1) != (tc == "complete") {
					t.Fatal(links, err)
				}
				if tc == "complete" {
					if links[0].Site != site || links[0].Outbound[0] != ab || links[0].Return[0].From != c {
						t.Fatal(links)
					}
					links[0].Outbound[0].WayID++
					links[0].Return[0].WayID++
				}
			}
			got, e := check(ctx, query, spans)
			if tc == "cancel" || tc == "other map" {
				if e == nil || got.Samples != nil || tc == "cancel" && !errors.Is(e, context.Canceled) {
					t.Fatal(got, e)
				}
				return
			}
			if e != nil || got.Site != query || len(got.Samples) != 2 {
				t.Fatal(got, e)
			}
			if got.CompleteProfile != (tc == "complete") {
				t.Fatalf("profile %+v", got)
			}
			if grades != nil && got.Samples[0].Ground == nil {
				t.Fatal("lost grade")
			}
			if (got.Barriers == planner.BarrierBetween) != (tc == "return blocked") {
				t.Fatal(got)
			}
			if (got.Structures == planner.LevelsSeparated) != (tc == "out separated" || tc == "level conflict") {
				t.Fatal(got)
			}
			if tc == "complete" && (!got.KnownSurface || got.Samples[0].Surface != "stone" || got.Samples[1].Surface != "wood") {
				t.Fatal(got)
			}
		})
	}
}
