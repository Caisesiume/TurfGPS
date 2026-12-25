package planner

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
)

// FR-021: the guideline sizes the test pair only. No planner input
// supplies a minimum separation.
func TestWalkingNeighboursMeasureBeforeOrdering(t *testing.T) {
	t.Parallel()
	doc, err := os.ReadFile("../../../docs/Architecture.md")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`at least \*\*([0-9.]+) metres between zones\*\*`).FindSubmatch(doc)
	if match == nil {
		t.Fatal("missing placement guideline")
	}
	guideline, err := strconv.ParseFloat(string(match[1]), 64)
	if err != nil || !positiveFinite(guideline) {
		t.Fatal("invalid placement guideline")
	}
	// At the equator longitude alone gives the arc on the planner's sphere.
	step := guideline / 8 / wgs84PolarRadiusOfCurvatureMetres * 180 / math.Pi
	p := Promotion{Zones: []corridor.Zone{
		{ID: 1, Longitude: step}, {ID: 2, Longitude: step * 3},
		{ID: 3, Longitude: step * 2}, {ID: 4, Longitude: step},
		{ID: 5, Latitude: step, Longitude: step},
	}}
	got, err := p.WalkingNeighbours(1)
	if err != nil || len(got) != 4 {
		t.Fatalf("neighbours %+v, err %v", got, err)
	}
	for i, id := range []int32{4, 3, 5, 2} {
		d := got[i].Metres
		want := []float64{0, guideline / 8, guideline / 8, guideline / 4}[i]
		if got[i].ZoneID != id || !(d < guideline) || math.Abs(d-want) > guideline*1e-12 {
			t.Fatalf("neighbour %d = %+v, want zone %d at %g", i, got[i], id, want)
		}
	}
	if p.Zones[1].ID != 2 {
		t.Fatal("mutated promotion")
	}
}

func TestWalkingNeighboursKeepDistinctZonesAtCoordinateSeams(t *testing.T) {
	t.Parallel()
	for _, zones := range [][]corridor.Zone{
		{{ID: 1, Longitude: -180}, {ID: 2, Longitude: 180}},
		{{ID: 1, Latitude: 90}, {ID: 2, Latitude: 90, Longitude: 123}},
	} {
		got, err := (Promotion{Zones: zones}).WalkingNeighbours(1)
		if err != nil || len(got) != 1 || got[0] != (WalkingNeighbour{ZoneID: 2}) {
			t.Fatalf("coincident zones: %+v, %v", got, err)
		}
	}
}

func TestWalkingNeighboursRequireAnUnambiguousPair(t *testing.T) {
	t.Parallel()
	for _, zones := range [][]corridor.Zone{
		{{ID: 2}}, {{ID: 1}, {ID: 1}}, {{ID: 1}, {ID: 2}, {ID: 2}},
		{{ID: 1, Latitude: math.NaN()}}, {{ID: 1}, {ID: 2, Longitude: 181}},
	} {
		if got, err := (Promotion{Zones: zones}).WalkingNeighbours(1); err == nil || got != nil {
			t.Fatalf("accepted %+v", zones)
		}
	}
}
