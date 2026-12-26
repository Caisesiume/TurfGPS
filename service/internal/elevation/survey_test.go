package elevation

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var surveyLoad = planner.AccessLoad{ID: 8, SHA256: strings.Repeat("a", 64)}

const surveyRow = "42\t57\t11\t57.001\t11\t-3\t0\tfield-27"

func surveyData() string {
	return "ground-grade-v1\t8\t" + surveyLoad.SHA256 + "\tEGM2008\n" + surveyRow + "\n"
}

func surveyFile(t *testing.T, data string) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "survey.tsv")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path, fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

func TestSurveyGrades(t *testing.T) {
	t.Parallel()
	path, digest := surveyFile(t, surveyData())
	s, err := OpenSurvey(path, digest, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	var check planner.CheckWalkTerrain = s.CheckWalkTerrain
	a := planner.Point{Latitude: 57, Longitude: 11}
	b := planner.Point{Latitude: 57.001, Longitude: 11}
	c := planner.Point{Latitude: 57.002, Longitude: 11}
	site := planner.GroundSite{Load: surveyLoad, ZoneID: 3, Stop: planner.StoppingPosition{At: a, DrivingWayID: 1}, Target: c}
	ab := planner.WalkSpan{WayID: 42, From: a, To: b}
	ba := planner.WalkSpan{WayID: 42, From: b, To: a}
	bc := planner.WalkSpan{WayID: 42, From: b, To: c}
	spans := []planner.WalkSpan{ab, ba, ab, bc}
	got, err := check(t.Context(), site, spans)
	if err != nil || got.Site != site || len(got.Samples) != 4 || got.CompleteProfile || got.Connected || got.AreasClear || got.KnownSurface || got.Drivable || got.Structures != 0 || got.Barriers != 0 {
		t.Fatal(got, err)
	}
	for i, sample := range got.Samples {
		if sample.Span != spans[i] || sample.Surface != "" {
			t.Fatal(sample)
		}
		g := sample.Ground
		if i == 1 || i == 3 {
			if g != nil {
				t.Fatal("reverse or missing grade manufactured", g)
			}
			continue
		}
		if g == nil || g.Span != ab || g.Load != surveyLoad || *g.StartMetres != -3 || *g.EndMetres != 0 || !strings.Contains(g.Source, digest) || !strings.Contains(g.Source, "field-27") {
			t.Fatal(g)
		}
	}
	*got.Samples[0].Ground.EndMetres = 999
	site.Target = b
	got, err = check(t.Context(), site, spans[:1])
	if err != nil || got.CompleteProfile || *got.Samples[0].Ground.EndMetres != 0 {
		t.Fatal(got, err)
	}
	for _, span := range []planner.WalkSpan{{WayID: 43, From: a, To: b}, {WayID: 42, From: a, To: planner.Point{Latitude: 57.00100001, Longitude: 11}}} {
		site.Target = span.To
		got, err = check(t.Context(), site, []planner.WalkSpan{span})
		if err != nil || got.Samples[0].Ground != nil {
			t.Fatal(got, err)
		}
	}
	site.Target = c
	if got, err = check(t.Context(), site, []planner.WalkSpan{ab, ab, bc}); err == nil || got.Samples != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err = check(ctx, site, spans); !errors.Is(err, context.Canceled) || got.Samples != nil {
		t.Fatal(got, err)
	}
	site.Load.ID++
	if got, err = check(t.Context(), site, spans); err == nil || got.Samples != nil {
		t.Fatal(got, err)
	}
}

func TestSurveyCoordinateSeams(t *testing.T) {
	t.Parallel()
	const edge = "42\t0\t179.999\t0\t180\t0\t0\tA"
	for _, rows := range []string{
		edge + "\n42\t0\t179.999\t0\t-180\t0\t100\tB",
		edge + "\n42\t0\t179.999\t0\t-180\t0\t0\tB",
		edge + "\n42\t0\t-180\t0\t-179.99\t1\t1\tC",
		"42\t0\t180\t0\t-180\t0\t30\tA",
		"42\t90\t0\t90\t23\t0\t30\tA",
		"42\t-90\t7\t-90\t23\t0\t30\tA",
	} {
		path, digest := surveyFile(t, strings.Replace(surveyData(), surveyRow, rows, 1))
		if _, err := OpenSurvey(path, digest, surveyLoad); err == nil {
			t.Errorf("accepted ambiguous or empty stretch %q", rows)
		}
	}
	path, digest := surveyFile(t, strings.Replace(surveyData(), surveyRow, edge, 1))
	s, err := OpenSurvey(path, digest, surveyLoad)
	if err != nil {
		t.Fatal(err)
	}
	for _, lon := range []float64{180, -180} {
		a, b := planner.Point{Longitude: 179.999}, planner.Point{Longitude: lon}
		site := planner.GroundSite{Load: surveyLoad, ZoneID: 3, Stop: planner.StoppingPosition{At: a, DrivingWayID: 1}, Target: b}
		got, err := s.CheckWalkTerrain(t.Context(), site, []planner.WalkSpan{{WayID: 42, From: a, To: b}})
		if err != nil || (got.Samples[0].Ground != nil) != (lon == 180) {
			t.Fatal(got, err)
		}
	}
}

func TestSurveyRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	data := surveyData()
	path, digest := surveyFile(t, data)
	if _, err := OpenSurvey(path, "", surveyLoad); err == nil {
		t.Fatal("unpinned")
	}
	if err := os.WriteFile(path, []byte(data+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSurvey(path, digest, surveyLoad); err == nil {
		t.Fatal("modified file")
	}
	for _, bad := range []string{
		strings.Replace(data, "v1", "v2", 1), strings.Replace(data, "\t8\t", "\t9\t", 1),
		strings.Replace(data, "aaa", "bbb", 1), strings.Replace(data, "EGM2008", "", 1),
		strings.Replace(data, surveyRow, "", 1), data + surveyRow,
		data + "42\t57.001\t11\t57\t11\t1\t-3\tfield-28",
		strings.Replace(data, "42", "0", 1), strings.Replace(data, "57.001", "57", 1),
		strings.Replace(data, "57.001", "91", 1), strings.Replace(data, "11", "-181", 1),
		strings.Replace(data, "57.001", "57.001000000000000001", 1),
		strings.Replace(data, "-3", "NaN", 1), strings.Replace(data, "-3", "+Inf", 1),
		strings.Replace(data, "field-27", " ", 1), data + "bad row",
	} {
		path, digest := surveyFile(t, bad)
		if s, err := OpenSurvey(path, digest, surveyLoad); err == nil || s != nil {
			t.Fatal("accepted invalid survey", bad)
		}
	}
}
