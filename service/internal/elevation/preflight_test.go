package elevation

import (
	"strings"
	"testing"
)

// Synthetic controls only. None of these rows are field evidence.
func TestCoveragePreflight(t *testing.T) {
	site := "site\t3\t57.001\t11\t9007199254740993\t57\t11\tparking\tn\t9007199254740995\tnone\n"
	plan := "walk\t8\t" + surveyLoad.SHA256 + "\n" + site + "42\t57\t11\t57.001\t11\n"
	vectors := "obstacles-v1\t8\t" + surveyLoad.SHA256 + "\t2\ncoverage\tsynthetic\tPOLYGON ((10 56,12 56,12 58,10 58,10 56))\nbarrier\tpond\tLINESTRING (10 57.0005,12 57.0005)\n"
	pin := func(data string) ReviewPin { p, h := surveyFile(t, data); return ReviewPin{p, h} }
	files := ReviewFiles{Obstacles: pin(vectors)}
	check := func(want ...string) {
		t.Helper()
		report, err := Preflight(t.Context(), surveyLoad, plan, files)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(report.Findings, "|"); got != strings.Join(want, "|") {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	check("clearance: no exact path", "span 1: missing grade", "span 1: obstacle blocked")
	files.Clearance = pin(clearanceData())
	files.Survey = pin(surveyData())
	check("span 1: obstacle contradicts clear review")
	crossing := strings.Replace(vectors, "\t2\n", "\t3\n", 1) + "crossing\tsynthetic-crossing\tpond\t42\t57\t11\t57.001\t11\n"
	files.Obstacles = pin(crossing)
	check()
	files.Obstacles = pin(strings.Replace(crossing, "\t42\t", "\t43\t", 1))
	check("span 1: obstacle contradicts clear review")
	files.Obstacles = pin(strings.ReplaceAll(vectors, "57.0005", "57.5"))
	files.Clearance = pin(strings.Replace(clearanceData(), clearanceBack, "back\tunknown\n", 1))
	check("back: missing direction")
	files.Clearance = pin(clearanceData())
	files.Obstacles.SHA256 = strings.Repeat("b", 64)
	if _, err := Preflight(t.Context(), surveyLoad, plan, files); err == nil {
		t.Fatal("accepted incorrect obstacle pin")
	}
	files.Obstacles = pin(strings.ReplaceAll(vectors, "57.0005", "57.5"))
	check()
	files.Obstacles = ReviewPin{}
	check("span 1: obstacle unavailable")
	files.Survey = pin(strings.Replace(surveyData(), "\t8\t", "\t9\t", 1))
	if _, err := Preflight(t.Context(), surveyLoad, plan, files); err == nil {
		t.Fatal("accepted republished survey")
	}
}

func TestSyntheticDirectPreflight(t *testing.T) {
	plan := "direct\t8\t" + surveyLoad.SHA256 + "\nsite\t3\t57.00001\t11\t42\t57\t11\tservice-road\tw\t42\tnone\n"
	path, h := surveyFile(t, stopData(directStop))
	files := ReviewFiles{Stops: ReviewPin{path, h}}
	for _, tc := range []struct{ kind, want string }{
		{"barrier", "direct: obstacle contradicts clear review"},
		{"unknown", "direct: obstacle unresolved"},
	} {
		v, pin := surveyFile(t, "obstacles-v1\t8\t"+surveyLoad.SHA256+"\t2\ncoverage\tsynthetic\tPOLYGON ((10 56,12 56,12 58,10 58,10 56))\n"+tc.kind+"\tpond\tLINESTRING (10 57.000005,12 57.000005)\n")
		files.Obstacles = ReviewPin{v, pin}
		report, err := Preflight(t.Context(), surveyLoad, plan, files)
		if err != nil || strings.Join(report.Findings, "|") != tc.want {
			t.Fatalf("%v %v", report.Findings, err)
		}
	}
}

func TestSyntheticMultiSpanPreflight(t *testing.T) {
	plan := "walk\t8\t" + surveyLoad.SHA256 + "\nsite\t3\t57.002\t11\t42\t57\t11\tservice-road\tw\t42\tnone\n42\t57\t11\t57.001\t11\n43\t57.001\t11\t57.002\t11\n"
	path, h := surveyFile(t, surveyData()+"43\t57.001\t11\t57.002\t11\t1\t2\tsynthetic\n")
	files := ReviewFiles{Survey: ReviewPin{path, h}}
	report, err := Preflight(t.Context(), surveyLoad, plan, files)
	want := "clearance: no exact path|span 1: obstacle unavailable|span 2: discontinuous grade|span 2: obstacle unavailable"
	if err != nil || strings.Join(report.Findings, "|") != want {
		t.Fatalf("%v %v", report.Findings, err)
	}
	for _, bad := range []string{strings.Replace(plan, "43\t57.001", "43\t57", 1), strings.Replace(plan, "walk", "direct", 1), strings.Replace(plan, "57.002", "57.0020", 1)} {
		if _, err := Preflight(t.Context(), surveyLoad, bad, files); err == nil {
			t.Fatal("accepted invalid plan")
		}
	}
}
